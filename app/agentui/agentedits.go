package agentui

import (
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/text"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui/widget"
)

var (
	tAgentEdited     = theme.DeclareOn("agent.edited.bg", "alpha(green, 7%)", "bg.base")
	tAgentEditedEdge = theme.Declare("agent.edited.edge", "green")
)

// agentEditShown is how long the agent's latest edit to a file shows.
const agentEditShown = 10 * time.Minute

// An edit the agent has just made glows in the brand colour over agentEditGlow as its lines first show, if they show
// within agentEditFresh of it.
const (
	agentEditGlow  = 1500 * time.Millisecond
	agentEditFresh = 5 * time.Second
)

// agentEditFlash is the glow of an edit's lines in one file.
type agentEditFlash struct {
	path string
	at   time.Time
}

// agentEdit is the agent's latest edit to a file, found in a transcript, and its lines a buffer's version still reads
// as it left them.
type agentEdit struct {
	of      kit.TranscriptKey
	item    *core.Item // nil for none
	buf     *text.Buffer
	version uint64
	lit     []uireg.Decoration // by line; nil until they're found
	first   int
}

// agentEdits decorate the lines the agent's latest edit to the file wrote, where they still read as it left them:
// each lit, with what it replaced (a one-line change), and "agent edited 4s ago" after the first.
func (x *Requests) agentEdits(ctx uireg.DecorationCtx) []uireg.Decoration {
	se, ok := x.front()
	if !ok || ctx.Snap.Len() == 0 {
		return nil
	}
	if x.edits == nil {
		x.edits = map[string]*agentEdit{}
	}
	e := x.edits[ctx.Path]
	if of := kit.TranscriptOf(se); e == nil || e.of != of {
		e = &agentEdit{of: of, item: latestEdit(se, ctx.Path)}
		x.edits[ctx.Path] = e
	}
	it := e.item
	if it == nil || ctx.Now.Sub(it.Time) > agentEditShown {
		return nil
	}
	if e.lit == nil || e.buf != ctx.Buffer || e.version != ctx.Snap.Version() {
		e.buf, e.version = ctx.Buffer, ctx.Snap.Version()
		e.lit, e.first = editedLines(it.Diff, ctx.Snap)
	}
	lo := sort.Search(len(e.lit), func(i int) bool { return e.lit[i].Line >= ctx.Top })
	hi := sort.Search(len(e.lit), func(i int) bool { return e.lit[i].Line >= ctx.Bottom })
	out := slices.Clone(e.lit[lo:max(lo, hi)])
	if ctx.Now.Sub(it.Time) < agentEditFresh {
		for _, d := range e.lit[lo:max(lo, hi)] {
			out = append(out, uireg.Decoration{Kind: uireg.LineBg, Line: d.Line, Style: "brand", Priority: 6,
				Flash: agentEditFlash{ctx.Path, it.Time}, FlashFor: agentEditGlow})
		}
	}
	if e.first >= 0 {
		out = append(out, uireg.Decoration{Kind: uireg.VirtualText, Line: e.first, Text: "agent edited " + editedAgo(ctx.Now, it.Time),
			Style: tAgentEditedEdge.Name(), Priority: 5})
	}
	next := time.Minute
	if ctx.Now.Sub(it.Time) < time.Minute {
		next = time.Second
	}
	ctx.RefreshAt(ctx.Now.Add(next))
	ctx.RefreshAt(it.Time.Add(agentEditShown))
	return out
}

// latestEdit is the transcript's latest edit to path.
func latestEdit(se core.SessionState, path string) *core.Item {
	for i := len(se.Transcript) - 1; i >= 0; i-- {
		if it := &se.Transcript[i]; it.Diff != nil && kit.SameFile(se, it.Diff.Path, path) {
			return it
		}
	}
	return nil
}

// editedLines are the lines of snap the diff wrote that still read as it left them, lit, and the first of them (-1
// for none).
func editedLines(d *core.FileDiff, snap text.Snapshot) ([]uireg.Decoration, int) {
	n := snap.Lines()
	if snap.LineStart(n-1) == snap.Len() {
		n-- // the empty line after the last newline
	}
	out := []uireg.Decoration{}
	first, removed := -1, ""
	for _, l := range d.Lines {
		switch l.Op {
		case "-":
			if removed == "" {
				removed = l.Text
			}
			continue
		case "+":
			if l.New > 0 && l.New <= n && string(snap.Line(l.New-1)) == l.Text {
				out = append(out, uireg.Decoration{Kind: uireg.LineBg, Line: l.New - 1, Style: tAgentEdited.Name(), Edge: tAgentEditedEdge.Name(),
					Was: removed, Priority: 5})
				if first < 0 || l.New-1 < first {
					first = l.New - 1
				}
			}
		}
		removed = ""
	}
	slices.SortStableFunc(out, func(a, b uireg.Decoration) int { return a.Line - b.Line })
	return out, first
}

// editedAgo is how long ago an edit was, to the second while it's fresh.
func editedAgo(now, t time.Time) string {
	if d := now.Sub(t); d < time.Minute {
		return fmt.Sprintf("%ds ago", max(int(d.Seconds()), 0))
	}
	return widget.AgoLabel(now, t) + " ago"
}
