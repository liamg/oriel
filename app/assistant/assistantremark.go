package assistant

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/conversation"
	"github.com/liamg/oriel/internal/clock"
	"github.com/liamg/oriel/registry"
)

// Remarks: at a notable moment, Ori says something by itself, in one short turn that reads what it needs and says why
// the moment matters. Urgent moments go at once; the rest wait for assistant.remarks.gap since the last remark, and
// those that pile up go into one turn. Nothing runs while the window's behind another app, while Ori's own turn is
// running or a card waits, or while it's been asked to be quiet.

const remarkHow = "remark"

// remarks is the queue of moments waiting for a remark, on the loop.
type remarks struct {
	queue  []moment
	last   time.Time   // when the last remark turn started
	timer  clock.Timer // wakes the queue when the gap has passed
	due    time.Time   // when timer fires
	quiet  time.Time   // do not disturb until
	gaps   []string    // the gaps the remark running now is about
	urgent bool        // the remark running now is about an urgent moment
}

func (x *Assistant) remarkOptions() []registry.OptionSpec {
	return []registry.OptionSpec{
		{Name: "assistant.remarks", Type: registry.Bool, Default: true,
			Help: "Let Ori speak up by itself at notable moments: a merge, a session needing you, CI breaking, a plan finishing. Only while assistant.personality is on; its face reacts either way."},
		{Name: "assistant.remarks.gap", Type: registry.Int, Default: 5, Min: 1, Max: 120,
			Help: "The least minutes between two of Ori's remarks; urgent ones (CI broke, a plan window at 95%) don't wait."},
	}
}

// remarking says whether Ori may speak up by itself at all.
func (x *Assistant) remarking() bool {
	return x.bool("assistant.personality") && x.bool("assistant.remarks")
}

// noteworthy queues a notable moment for a remark.
func (x *Assistant) noteworthy(m moment) {
	if !x.remarking() {
		return
	}
	x.remarks.queue = append(x.remarks.queue, m)
	x.remarkSoon()
}

// remarkGap is the least time between remarks.
func (x *Assistant) remarkGap() time.Duration {
	return time.Duration(max(1, x.optInt("assistant.remarks.gap"))) * time.Minute
}

// quietUntil is when do-not-disturb ends; zero when it's off.
func (x *Assistant) quietUntil() time.Time {
	if x.h.Clock().Now().Before(x.remarks.quiet) {
		return x.remarks.quiet
	}
	return time.Time{}
}

// remarkSoon starts a remark turn if one is due and nothing holds it, else wakes when the gap has passed.
func (x *Assistant) remarkSoon() {
	r := &x.remarks
	if !x.remarking() {
		r.queue = nil
		return
	}
	if len(r.queue) == 0 || x.conv.Busy() || len(x.conv.Waiting()) > 0 || !x.buddy.focused || !x.quietUntil().IsZero() {
		return
	}
	now := x.h.Clock().Now()
	urgent := slices.ContainsFunc(r.queue, func(m moment) bool { return m.Urgent })
	if due := r.last.Add(x.remarkGap()); !urgent && now.Before(due) {
		if r.due != due {
			if r.timer != nil {
				r.timer.Stop()
			}
			r.due, r.timer = due, x.h.Clock().AfterFunc(due.Sub(now), func() { x.h.Do(x.remarkSoon) })
		}
		return
	}
	ms := r.queue
	r.queue, r.last = nil, now
	r.gaps, r.urgent = nil, urgent
	for _, m := range ms {
		if m.Kind == momentGap {
			r.gaps = append(r.gaps, m.Key)
		}
	}
	x.topics.prompted = x.topicFor(ms)
	text := remarkPrompt(ms)
	if !urgent && x.asideAllowed(text, false) {
		text += "\n" + asideNote
	}
	x.conv.Prompt(text, remarkHow)
}

// remarkPrompt is what a remark turn is told: the moments, oldest first, and what to do with them.
func remarkPrompt(ms []moment) string {
	var b strings.Builder
	b.WriteString("Something happened across the user's sessions that may be worth a word. Unasked, say why it matters. The moments, oldest first:\n")
	for _, m := range ms {
		fmt.Fprintf(&b, "- %s %s: %s", m.At.Format("15:04"), m.Kind, m.Text)
		var refs []string
		for _, r := range [][2]string{{"session", m.Session}, {"ticket", m.Ticket}, {"url", m.URL}} {
			if r[1] != "" {
				refs = append(refs, r[0]+" "+r[1])
			}
		}
		if len(refs) > 0 {
			b.WriteString(" (" + strings.Join(refs, ", ") + ")")
		}
		b.WriteByte('\n')
		if len(m.Offers) > 0 {
			o, _ := json.Marshal(m.Offers)
			fmt.Fprintf(&b, "  Offer these as items in your reply: %s\n", o)
		}
	}
	b.WriteString("Read what you need first (sessions, conversation, threads, my_prs, the PR's session and its siblings on the same ticket or repo). " +
		"Then reply in one or two sentences: what happened, then what it means for the wider work (the plan or ticket it moves on, what it unblocks, what's left). " +
		"Never just repeat the notification. If you have nothing to add beyond it, reply with skip set and no text.")
	return b.String()
}

// setQuiet turns do-not-disturb on until until, or off with zero; what was held may go once it's off.
func (x *Assistant) setQuiet(until time.Time) {
	x.remarks.quiet = until
	if until.IsZero() {
		x.remarkSoon()
		return
	}
	if d := until.Sub(x.h.Clock().Now()); d > 0 {
		x.h.Clock().AfterFunc(d, func() { x.h.Do(x.remarkSoon) })
	}
	x.h.Redraw()
}

// urgentHeld says an urgent moment is waiting, held by do-not-disturb.
func (x *Assistant) urgentHeld() bool {
	return slices.ContainsFunc(x.remarks.queue, func(m moment) bool { return m.Urgent })
}

// unprompted says whether an entry is something Ori said by itself.
func unprompted(e conversation.Entry) bool { return e.Kind == conversation.KindReply && e.How != "" }

func (x *Assistant) remarkTools() []registry.AgentTool {
	return []registry.AgentTool{
		{Name: "quiet", Params: map[string]string{"until": "string?", "minutes": "number?", "off": "boolean?"}, Run: x.toolQuiet,
			Desc: "Do not disturb: you say nothing by yourself until then (\"quiet till 3\" is until today's 15:00 as RFC 3339, \"quiet for an hour\" is minutes 60). off ends it. Your face still reacts and counts."},
	}
}

func (x *Assistant) toolQuiet(ctx registry.Ctx, p registry.Args) (any, error) {
	now := x.h.Clock().Now()
	var until time.Time
	switch off, _ := p["off"].(bool); {
	case off:
	case p.Int("minutes") > 0:
		until = now.Add(time.Duration(p.Int("minutes")) * time.Minute)
	default:
		t, err := sinceArg(registry.Args{"since": p.Trimmed("until")}, time.Time{})
		if err != nil || t.IsZero() || !t.After(now) {
			return nil, errors.New("until is a time to come, as RFC 3339; or give minutes")
		}
		until = t
	}
	if err := kit.OnLoop(ctx, x.h, func() { x.setQuiet(until) }); err != nil {
		return nil, err
	}
	if until.IsZero() {
		return registry.Acted{Result: "quiet's off", Line: "quiet's off"}, nil
	}
	line := "quiet until " + until.Format("15:04")
	return registry.Acted{Result: line, Line: line, Undo: func(ctx registry.Ctx) error {
		return kit.OnLoop(ctx, x.h, func() { x.setQuiet(time.Time{}) })
	}}, nil
}
