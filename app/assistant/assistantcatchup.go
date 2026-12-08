package assistant

import (
	"fmt"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/internal/clock"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// Catch-up: focusing a session last seen catchAway ago or more, with catchTurns new turns or more since, puts a chip
// on its strip for catchFor. A click asks Ori for a recap, in a topic of its own; nothing is generated before.

const (
	catchAway  = 30 * time.Minute
	catchTurns = 3
	catchFor   = time.Minute
	catchHow   = "catch-up"
)

type catchChip struct {
	session core.SessionID
	turns   int
	since   time.Time
}

type catchup struct {
	seen  map[core.SessionID]time.Time // when each session last had focus
	focus core.SessionID
	chip  *catchChip
	timer clock.Timer
}

// watchFocus notes the session in front changing, and offers a catch-up on the one that comes in front.
func (x *Assistant) watchFocus(st core.State) {
	now := x.h.Clock().Now()
	if x.catch.seen == nil {
		x.catch.seen = map[core.SessionID]time.Time{}
	}
	if st.Focus == x.catch.focus {
		return
	}
	if x.catch.focus != "" {
		x.catch.seen[x.catch.focus] = now
	}
	x.catch.focus = st.Focus
	x.dropCatchChip()
	seen, ok := x.catch.seen[st.Focus]
	se, found := st.Session(st.Focus)
	if !ok || !found || now.Sub(seen) < catchAway || !x.bool("assistant.catchup") {
		return
	}
	n := 0
	for _, it := range se.Snapshot().Transcript {
		if it.Agent == "" && !it.Partial && it.Time.After(seen) && (it.Kind == core.ItemUser || it.Kind == core.ItemAssistant) {
			n++
		}
	}
	if n < catchTurns {
		return
	}
	x.catch.chip = &catchChip{session: st.Focus, turns: n, since: seen}
	x.catch.timer = x.h.Clock().AfterFunc(catchFor, func() { x.h.Do(x.dropCatchChip) })
	x.h.Redraw()
}

func (x *Assistant) dropCatchChip() {
	if x.catch.timer != nil {
		x.catch.timer.Stop()
		x.catch.timer = nil
	}
	if x.catch.chip != nil {
		x.catch.chip = nil
		x.h.Redraw()
	}
}

// catchPart is the chip on the strip.
func (x *Assistant) catchPart() uireg.StripPart {
	return uireg.StripPart{Name: "assistant.catchup", Order: 10, Draw: func(c *ui.Ctx, id core.SessionID) {
		ch := x.catch.chip
		if ch == nil || ch.session != id {
			return
		}
		label := fmt.Sprintf("Catch up · %d turns since %s", ch.turns, ch.since.Format("15:04"))
		if widget.Button(c, "assistant.catchup", label, widget.ButtonOpts{Ghost: true, Help: assistantHelp + "#catch-up"}) {
			x.recap(*ch)
		}
	}}
}

// recap asks Ori what happened in a session since the user last saw it, and shows the answer in its topic.
func (x *Assistant) recap(ch catchChip) {
	x.dropCatchChip()
	se, ok := x.h.State().Session(ch.session)
	if !ok {
		return
	}
	name := kit.Label(se.Snapshot())
	now := x.h.Clock().Now()
	x.topics.n++
	tp := &topic{ID: fmt.Sprintf("t%d-%d", now.Unix(), x.topics.n), Name: name + " · catch up", Kind: catchHow, Key: string(ch.session), Opened: now, Last: now}
	x.topics.List = append([]*topic{tp}, x.topics.List...)
	x.topics.prompted = tp.ID
	x.openTopic(tp.ID)
	x.conv.Prompt(fmt.Sprintf("Catch up: the user is back on %s (session %s), last seen %s; %d turns since. Read its conversation since then, "+
		"and reply in two or three sentences: what the agent did and decided, and what it waits on, naming the files and docs it changed. "+
		"Answer follow-ups here, asking the session with a btw when you need to.", name, ch.session, ch.since.Format("15:04"), ch.turns), catchHow)
	kit.RunOrNotify(x.h, "assistant", "assistant.open", nil)
}
