package agentui

import (
	"cmp"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/internal/words"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// turnWork is what the agent did in the turn that ended in a reply: how long it worked, what it read, searched for
// and edited, and the tests it ran; calls are the turn's tool calls, for its line unfolded.
type turnWork struct {
	took            time.Duration
	reads, searches int
	edits           []core.FileDiff // by file, in the order first edited
	tests           []turnTest
	calls           []core.Item
}

type turnTest struct {
	what string
	ok   bool
}

// workBefore is the turn that ended in the agent's reply cm on t: the transcript from the prompt that started it to
// the reply's own call. ok is false when the transcript doesn't have it, or the turn did nothing but reply.
func workBefore(se core.SessionState, t core.Thread, cm core.Comment) (w turnWork, ok bool) {
	end := -1
	for i, it := range se.Transcript {
		if it.Kind == core.ItemTool && it.Agent == "" && isReply(it, t.ID) && !it.Time.After(cm.Time.Add(2*time.Second)) {
			end = i
		}
	}
	if end < 0 {
		return w, false
	}
	start := 0
	for i := end - 1; i >= 0; i-- {
		if se.Transcript[i].Kind == core.ItemUser {
			start = i
			break
		}
	}
	items := se.Transcript[start:end]
	if len(items) > 0 && !items[0].Time.IsZero() {
		w.took = se.Transcript[end].Time.Sub(items[0].Time)
	}
	files := map[string]int{}
	for _, it := range items {
		if it.Kind != core.ItemTool || isReply(it, "") {
			continue
		}
		w.calls = append(w.calls, it)
		tool := strings.ToLower(it.Tool)
		switch {
		case it.Diff != nil:
			if i, seen := files[it.Diff.Path]; seen {
				w.edits[i].Added += it.Diff.Added
				w.edits[i].Removed += it.Diff.Removed
			} else {
				files[it.Diff.Path] = len(w.edits)
				w.edits = append(w.edits, core.FileDiff{Path: it.Diff.Path, Added: it.Diff.Added, Removed: it.Diff.Removed})
			}
		case strings.HasSuffix(tool, "test_run"):
			w.tests = append(w.tests, turnTest{what: "tests", ok: !it.IsError})
		case tool == "bash" && testCommand(it.Title) != "":
			w.tests = append(w.tests, turnTest{what: testCommand(it.Title), ok: !it.IsError})
		case tool == "read" || strings.HasSuffix(tool, "read_file"):
			w.reads++
		case tool == "grep" || tool == "glob" || strings.Contains(tool, "search"):
			w.searches++
		}
	}
	return w, len(w.calls) > 0
}

// isReply says it is a reply call to thread id, or to any thread for "".
func isReply(it core.Item, id core.ThreadID) bool {
	if !strings.HasSuffix(strings.ToLower(it.Tool), "reply") {
		return false
	}
	return id == "" || strings.Contains(it.Input, string(id))
}

// testCommand is the test runner a shell command runs, in a couple of words: "go test", "npm test"; "" for none.
func testCommand(title string) string {
	f := strings.Fields(strings.TrimPrefix(title, "Bash"))
	for i := 0; i+1 < len(f); i++ {
		if f[i+1] == "test" {
			return f[i] + " test"
		}
	}
	if len(f) > 0 && (f[0] == "pytest" || f[0] == "jest" || f[0] == "vitest") {
		return f[0]
	}
	return ""
}

// line is the turn in a line: ▸ Worked 3m 10s · read 6 files · 2 searches · edited handler.go +3 −1 · go test ✓.
func (w turnWork) line() string {
	parts := []string{"Worked " + kit.Duration(w.took.Truncate(time.Second))}
	if w.reads > 0 {
		parts = append(parts, fmt.Sprintf("read %d %s", w.reads, words.Plural(w.reads, "file", "files")))
	}
	if w.searches > 0 {
		parts = append(parts, fmt.Sprintf("%d %s", w.searches, words.Plural(w.searches, "search", "searches")))
	}
	switch len(w.edits) {
	case 0:
	case 1:
		e := w.edits[0]
		parts = append(parts, fmt.Sprintf("edited %s +%d −%d", filepath.Base(e.Path), e.Added, e.Removed))
	default:
		add, del := 0, 0
		for _, e := range w.edits {
			add, del = add+e.Added, del+e.Removed
		}
		parts = append(parts, fmt.Sprintf("edited %d files +%d −%d", len(w.edits), add, del))
	}
	for _, t := range w.tests {
		mark := "✓"
		if !t.ok {
			mark = "✕"
		}
		parts = append(parts, t.what+" "+mark)
	}
	return strings.Join(parts, " · ")
}

// workMade is a reply's turn's work, read from a transcript as it was.
type workMade struct {
	of kit.TranscriptKey
	w  turnWork
	ok bool
}

// workOf is workBefore, read again only when the transcript has changed: a thread of many replies in view would
// otherwise walk the whole transcript once for each, every frame.
func (x *Requests) workOf(se core.SessionState, t core.Thread, cm core.Comment) (turnWork, bool) {
	of := kit.TranscriptOf(se)
	if m, ok := x.work[cm.ID]; ok && m.of == of {
		return m.w, m.ok
	}
	if x.work == nil || len(x.work) > 512 {
		x.work = map[string]workMade{} // what's kept for transcripts gone by
	}
	w, ok := workBefore(se, t, cm)
	x.work[cm.ID] = workMade{of: of, w: w, ok: ok}
	return w, ok
}

// turnLine is the work behind an agent's reply, folded to a line under it; unfolded, the turn's calls, each with how
// it went.
func (x *Requests) turnLine(c *ui.Ctx, se core.SessionState, t core.Thread, cm core.Comment) {
	w, ok := x.workOf(se, t, cm)
	if !ok {
		return
	}
	th := c.Theme()
	open := x.turns[cm.ID]
	arrow := "▸"
	if open {
		arrow = "▾"
	}
	c.Column("turn", ui.Style{W: ui.Flex(1), Gap: 4}, func(c *ui.Ctx) {
		if widget.Clickable(c, "line", ui.Style{Dir: ui.Row, Gap: 6, Pad: ui.PadXY(8, 4), Radius: 5, Stroke: th.C(tBlockLine), Border: 1, Cross: ui.Center,
			Label: w.line(), Help: "agent/requests#activity", Selected: open}, func(c *ui.Ctx) {
			c.Text("a", arrow, widget.MonoFont(10, th.C(theme.FgFaint)))
			c.Text("t", w.line(), widget.MonoFont(10.5, th.C(theme.FgMuted)))
		}).Clicked {
			x.turns[cm.ID] = !open
		}
		if !open {
			return
		}
		c.Column("calls", ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 14}, Gap: 3}, func(c *ui.Ctx) {
			for i, it := range w.calls {
				mark, tone := "✓", th.C(theme.OK)
				if it.IsError {
					mark, tone = "✕", th.C(theme.Error)
				}
				c.Row(i, ui.Style{W: ui.Flex(1), Gap: 6, Clip: true}, func(c *ui.Ctx) {
					c.Text("m", mark, widget.MonoFont(10, tone))
					c.Text("t", strings.TrimSpace(cmp.Or(it.Title, it.Tool)), widget.MonoFont(10.5, th.C(theme.FgFaint)))
				})
			}
		})
	})
}
