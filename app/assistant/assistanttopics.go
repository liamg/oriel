package assistant

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit/markdown"
	"github.com/liamg/oriel/conversation"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// Topics: what Ori says by itself opens a topic of its own, named by code from the moment ("#4410 · merged"), so the
// rail says where each thing went. Later moments about the same subject that day join it. Replying in a topic is a
// turn about it; Chat is everything else. A topic with no word for a day goes to History, kept topicKeep.

const (
	topicName  = 32 // the longest a topic's name is, clipped in the middle
	topicToday = 24 * time.Hour
	topicKeep  = 30 * 24 * time.Hour
	topicLines = 40 // the lines a topic keeps
	railWidth  = 150
	railFrom   = 440 // the least window width the rail shows at
)

var prNumber = regexp.MustCompile(`/pull/(\d+)`)

type topic struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Kind   string      `json:"kind"`
	Key    string      `json:"key,omitempty"`   // its subject: a session, PR or ticket
	About  string      `json:"about,omitempty"` // the musing it started from
	Opened time.Time   `json:"opened"`
	Last   time.Time   `json:"last"`
	Lines  []topicLine `json:"lines"`
}

// topicLine is a line of a topic's transcript as kept: Seq is its live entry's, 0 once read back from disk.
type topicLine struct {
	At   time.Time `json:"at"`
	Mine bool      `json:"mine,omitempty"`
	Text string    `json:"text"`
	Seq  int       `json:"-"`
}

// topics are on the loop.
type topics struct {
	List      []*topic `json:"topics"` // newest first
	HideRail  bool     `json:"hideRail,omitempty"`
	Side      string   `json:"side,omitempty"` // the panel: "shown", "hidden", or "" to show it when the window is wide enough
	SideWidth float32  `json:"sideWidth,omitempty"`
	open      string   // what the window shows: "" is Chat
	prompted  string   // what the prompted turn running now is about
	turn      string   // what the user's turn running now is about
	sayIn     string   // where the user's next turn goes
	of        map[int]string
	upTo      int
	n         int
}

func (x *Assistant) topicsFile() string {
	if x.StateDir == "" {
		return ""
	}
	return filepath.Join(x.StateDir, "ori", "topics.json")
}

// loadTopics reads the topics kept, at activation.
func (x *Assistant) loadTopics() {
	t := &x.topics
	t.of = map[int]string{}
	if f := x.topicsFile(); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			_ = json.Unmarshal(b, t)
		}
	}
	now := x.h.Clock().Now()
	t.List = slices.DeleteFunc(t.List, func(tp *topic) bool { return now.Sub(tp.Last) > topicKeep })
	x.sideSplit.Size = t.SideWidth
}

func (x *Assistant) saveTopics() {
	if f := x.topicsFile(); f != "" {
		if b, err := json.Marshal(&x.topics); err == nil {
			x.places.Write(f, b)
		}
	}
}

func (x *Assistant) topic(id string) *topic {
	i := slices.IndexFunc(x.topics.List, func(t *topic) bool { return t.ID == id })
	if i < 0 {
		return nil
	}
	return x.topics.List[i]
}

// topicFor is the topic a remark on ms goes to: today's on the same subject, renamed for the latest, else a new one.
func (x *Assistant) topicFor(ms []moment) string {
	m := ms[0]
	for _, o := range ms {
		if o.Urgent && !m.Urgent {
			m = o
		}
	}
	now := x.h.Clock().Now()
	name, kind := topicNaming(m)
	key := cmp.Or(m.URL, m.Ticket, m.Key, m.Session)
	t := &x.topics
	var tp *topic
	if key != "" {
		if i := slices.IndexFunc(t.List, func(o *topic) bool { return o.Key == key && now.Sub(o.Last) < topicToday }); i >= 0 {
			tp = t.List[i]
			t.List = slices.Delete(t.List, i, i+1)
		}
	}
	if tp == nil {
		t.n++
		tp = &topic{ID: fmt.Sprintf("t%d-%d", now.Unix(), t.n), Key: key, Opened: now}
	}
	tp.Name, tp.Kind, tp.Last = name, kind, now
	t.List = append([]*topic{tp}, t.List...)
	return tp.ID
}

// readTopic is a read's topic, named once its reply says what it found.
func (x *Assistant) readTopic() string {
	now := x.h.Clock().Now()
	x.topics.n++
	tp := &topic{ID: fmt.Sprintf("t%d-%d", now.Unix(), x.topics.n), Name: "Read · " + now.Format("Mon 2 Jan"), Kind: "story", Opened: now, Last: now}
	x.topics.List = append([]*topic{tp}, x.topics.List...)
	return tp.ID
}

// topicNaming is a moment's topic's name, subject first, and its kind.
func topicNaming(m moment) (string, string) {
	subject := m.Name
	if n := prNumber.FindStringSubmatch(m.URL); n != nil {
		subject = "#" + n[1]
	} else if m.Ticket != "" && m.Kind == momentGap {
		subject = m.Ticket
	}
	what := map[momentKind]string{momentNeedsYou: "needs your yes", momentMerged: "merged", momentCIFailed: "CI red",
		momentPlanDone: "plan done", momentAgentTold: "told Ori", momentGap: "gap", momentNotified: "notice", momentUsage: "usage high", momentStuck: "stuck", momentClash: "plans clash", momentPrep: "review prep"}[m.Kind]
	if what == "" {
		what = string(m.Kind)
	}
	if m.Kind == momentGap {
		subject, what = "", clipLine(m.Text, topicName)
	}
	if subject == "" {
		return clipMiddle(what, topicName), string(m.Kind)
	}
	return clipMiddle(subject+" · "+what, topicName), string(m.Kind)
}

// clipMiddle cuts s to n runes, keeping both ends.
func clipMiddle(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	head := (n - 1) / 2
	return string(r[:head]) + "…" + string(r[len(r)-(n-1-head):])
}

// fileEntries puts each new entry in its topic: the user's where they said it, a prompted turn's in its topic, the
// rest with the turn they answer.
func (x *Assistant) fileEntries(log []conversation.Entry) {
	t := &x.topics
	changed := false
	for _, e := range log {
		if e.Seq <= t.upTo {
			continue
		}
		t.upTo = e.Seq
		id := t.turn
		switch {
		case e.Kind == conversation.KindDivider:
			id = deletedTopic // a thread is its own conversation: no divider in it
		case e.Kind == conversation.KindUser:
			id, t.turn = t.sayIn, t.sayIn
		case e.How != "" || x.conv.How() != "":
			id = t.prompted
		}
		if id == "" {
			continue
		}
		t.of[e.Seq] = id
		tp := x.topic(id)
		if tp == nil || (e.Kind != conversation.KindUser && e.Kind != conversation.KindReply) || e.Text == "" {
			continue
		}
		if e.How == readHow && strings.HasPrefix(tp.Name, "Read · ") {
			tp.Name = clipMiddle("Read · "+firstSentence(e.Text), topicName)
		}
		tp.Lines = append(tp.Lines, topicLine{At: e.At, Mine: e.Kind == conversation.KindUser, Text: e.Text, Seq: e.Seq})
		if len(tp.Lines) > topicLines {
			tp.Lines = tp.Lines[len(tp.Lines)-topicLines:]
		}
		tp.Last = e.At
		changed = true
	}
	if changed {
		x.saveTopics()
	}
}

func firstSentence(s string) string {
	s = strings.NewReplacer("**", "", "*", "", "`", "").Replace(strings.Join(strings.Fields(s), " "))
	if i := strings.IndexAny(s, ".:!?"); i > 0 {
		s = s[:i]
	}
	return s
}

// topicLog is what the window shows of the open topic: its lines kept from before, then its live entries. A card
// waiting for a yes shows whichever topic is open.
func (x *Assistant) topicLog() ([]conversation.Entry, bool) {
	log, busy := x.conv.Log()
	t := &x.topics
	var out []conversation.Entry
	if tp := x.topic(t.open); tp != nil {
		for i, l := range tp.Lines {
			if l.Seq == 0 {
				kind := conversation.KindReply
				if l.Mine {
					kind = conversation.KindUser
				}
				out = append(out, conversation.Entry{Seq: -1 - i, At: l.At, Kind: kind, Text: l.Text})
			}
		}
	}
	for _, e := range log {
		if t.of[e.Seq] == t.open || e.Kind == conversation.KindConfirm && e.Answer == "" {
			out = append(out, e)
		}
	}
	running := t.turn
	if x.conv.How() != "" {
		running = t.prompted
	}
	return out, busy && running == t.open
}

// openTopic shows a topic in the window; "" is Chat.
func (x *Assistant) openTopic(id string) {
	x.topics.open = id
	x.readBubble(id)
	x.scroll.Follow = true
}

// topicDot is a topic kind's dot.
func topicDot(th *theme.Resolved, kind string) render.Color {
	switch momentKind(kind) {
	case momentNeedsYou, momentAgentTold, momentUsage, momentStuck, momentClash:
		return th.C(theme.Warn)
	case momentMerged, momentPlanDone:
		return th.C(theme.OK)
	case momentCIFailed:
		return th.C(theme.Error)
	}
	if kind == "story" {
		return th.C(theme.FgMuted)
	}
	return th.C(theme.Accent)
}

// hasTopics says there's a topic besides Chat.
func (x *Assistant) hasTopics() bool {
	return len(x.topics.List) > 0
}

// sections are today's topics and History's.
func (x *Assistant) sections(now time.Time) (today, history []*topic) {
	x.expireTopics(now)
	for _, tp := range x.topics.List {
		if now.Sub(tp.Last) < topicToday {
			today = append(today, tp)
		} else {
			history = append(history, tp)
		}
	}
	return today, history
}

// topicPicker is the narrow window's rail: a menu of the topics, and the open one's name.
func (x *Assistant) topicPicker(c *ui.Ctx) {
	today, history := x.sections(c.Now())
	labels, ids := []string{"New chat"}, []string{""}
	seen := map[string]int{}
	for _, tp := range slices.Concat(today, history) {
		l := tp.Name
		if seen[l]++; seen[l] > 1 {
			l += " · " + tp.Opened.Format("Mon 15:04")
		}
		labels, ids = append(labels, l), append(ids, tp.ID)
	}
	cur := labels[max(0, slices.Index(ids, x.topics.open))]
	if v, ok := widget.Select(c, "threads", cur, labels, widget.SelectOpts{Label: "Threads", Width: 280, Help: assistantHelp + "#topics"}); ok {
		x.openTopic(ids[slices.Index(labels, v)])
	}
}

// railShown says the window shows the rail: wide enough, and not hidden.
func (x *Assistant) railShown() bool {
	return x.win.Rect.Dx() >= railFrom && !x.topics.HideRail
}

// hideRail hides the rail, or shows it, for good.
func (x *Assistant) hideRail(hide bool) {
	x.topics.HideRail = hide
	x.saveTopics()
}

// rail is Chat, today's topics, then History.
func (x *Assistant) rail(c *ui.Ctx, now time.Time) {
	th := c.Theme()
	row := func(c *ui.Ctx, key any, id, name, kind, tip string, unread bool) {
		on := x.topics.open == id
		fill := render.Color{}
		if on {
			fill = th.C(tAsstRow)
		}
		target := c.Next(key)
		in := widget.Clickable(c, key, ui.Style{W: ui.Flex(1), Pad: ui.PadXY(8, 5), Gap: 7, Cross: ui.Center, Radius: 6, Fill: fill,
			Label: name, Tooltip: tip, Help: assistantHelp + "#topics"}, func(c *ui.Ctx) {
			c.Box("dot", ui.Style{W: ui.Px(7), H: ui.Px(7), Radius: 4, Fill: topicDot(th, kind)}, nil)
			col := th.C(theme.FgMuted)
			if on || unread {
				col = th.C(theme.Fg)
			}
			c.Text("n", name, widget.UIFont(12, col))
		})
		if in.Clicked {
			x.openTopic(id)
		}
		if x.topic(id) == nil || key != id {
			return // + New chat, and Unread's rows
		}
		if in.Hovered {
			x.railOver = id
		}
		if widget.ContextMenu(c, struct{ menu any }{key}, target, []widget.MenuItem{{Label: "Delete thread", Help: assistantHelp + "#topics"}}).Chosen == 0 {
			x.deleteTopic(id)
		}
	}
	// threadRow is a thread's row, with a 🗑 while it's open or the pointer was last on it.
	threadRow := func(c *ui.Ctx, tp *topic) {
		c.Row(struct{ row string }{tp.ID}, ui.Style{W: ui.Flex(1), Cross: ui.Center}, func(c *ui.Ctx) {
			row(c, tp.ID, tp.ID, tp.Name, tp.Kind, tp.Name+" · opened "+tp.Opened.Format("Mon 15:04"), x.waitingIn(tp.ID))
			hide := x.topics.open != tp.ID && x.railOver != tp.ID
			if widget.IconButton(c, "delete", "🗑", widget.IconButtonOpts{Label: "Delete thread", Size: 18, Hidden: hide, Help: assistantHelp + "#topics"}) {
				x.deleteTopic(tp.ID)
			}
		})
	}
	c.Column("rail", ui.Style{W: ui.Px(railWidth), H: ui.Flex(1), Gap: 2, Clip: true, Role: ui.RoleList, Label: "Topics"}, func(c *ui.Ctx) {
		c.Row("top", ui.Style{W: ui.Flex(1), Gap: 2, Cross: ui.Center}, func(c *ui.Ctx) {
			row(c, "chat", "", "+ New chat", "chat", "Ask Ori something new: it gets a thread of its own", false)
			if widget.IconButton(c, "hide", "«", widget.IconButtonOpts{Label: "Hide the threads", Help: assistantHelp + "#topics"}) {
				x.hideRail(true)
			}
		})
		x.unreadRows(c, row)
		today, history := x.sections(now)
		for _, part := range []struct {
			title string
			list  []*topic
		}{{"TODAY", today}, {"HISTORY", history}} {
			if len(part.list) == 0 {
				continue
			}
			c.Box(part.title+"-gap", ui.Style{H: ui.Px(8)}, nil)
			c.Text(part.title, part.title, widget.KickerFont(th.C(theme.FgFaint)))
			for _, tp := range part.list {
				threadRow(c, tp)
			}
		}
	})
}

// unreadRows are what waits in the queue, in the order it would come, each opening its thread, and Mark all read.
func (x *Assistant) unreadRows(c *ui.Ctx, row func(c *ui.Ctx, key any, id, name, kind, tip string, unread bool)) {
	q := x.bubbles.queue
	if len(q) == 0 {
		return
	}
	th := c.Theme()
	c.Box("unread-gap", ui.Style{H: ui.Px(8)}, nil)
	c.Row("unread-head", ui.Style{W: ui.Flex(1), Cross: ui.Center}, func(c *ui.Ctx) {
		c.Text("t", "UNREAD", widget.KickerFont(th.C(theme.FgFaint)))
		c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
		if widget.Link(c, "read-all", "Mark all read", assistantHelp+"#remarks") {
			x.readAll()
		}
	})
	for _, b := range q {
		if b.musing {
			continue
		}
		kind := "chat"
		if tp := x.topic(b.topic); tp != nil {
			kind = tp.Kind
		}
		text := markdown.PlainText(b.text)
		row(c, fmt.Sprintf("unread-%d", b.seq), b.topic, clipLine(text, topicName), kind, text, true)
	}
}

// chatTopic opens a thread for a question asked outside one, named from it.
func (x *Assistant) chatTopic(text string) string {
	now := x.h.Clock().Now()
	x.topics.n++
	tp := &topic{ID: fmt.Sprintf("t%d-%d", now.Unix(), x.topics.n), Name: clipMiddle(firstSentence(text), topicName), Kind: "chat", Opened: now, Last: now}
	x.topics.List = append([]*topic{tp}, x.topics.List...)
	x.saveTopics()
	return tp.ID
}

// waitingIn says a bubble from topic id waits unread.
func (x *Assistant) waitingIn(id string) bool {
	return slices.ContainsFunc(x.bubbles.queue, func(b bubble) bool { return b.topic == id })
}

// latestTopic is where the latest conversation is: the topic of Ori's last message, or the latest topic while Chat
// has nothing in it.
func (x *Assistant) latestTopic() string {
	log, _ := x.conv.Log()
	chat := false
	for i := len(log) - 1; i >= 0; i-- {
		id := x.topics.of[log[i].Seq]
		if id != "" && x.topic(id) != nil {
			return id
		}
		chat = chat || log[i].Kind == conversation.KindUser || log[i].Kind == conversation.KindReply
		if chat {
			return ""
		}
	}
	var latest *topic
	for _, tp := range x.topics.List {
		if latest == nil || tp.Last.After(latest.Last) {
			latest = tp
		}
	}
	if latest == nil {
		return ""
	}
	return latest.ID
}
