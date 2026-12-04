package plugintest_test

import (
	"strings"
	"testing"

	"github.com/liamg/oriel/app/plugintest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

func nodesApp(t *testing.T) *plugintest.App {
	t.Helper()
	a := plugintest.New(t, plugintest.Options{Size: render.Point{X: 1200, Y: 800}})
	a.Load(plugintest.Install(t, "testdata/nodes/plugin"), nil)
	return a
}

// y is where the run of text reading s is drawn, failing the test when it isn't.
func y(t *testing.T, a *plugintest.App, s string) float32 {
	t.Helper()
	p, ok := a.TextAt(s)
	if !ok {
		t.Fatalf("no %q in the frame:\n%s", s, a.Text())
	}
	return p.Y
}

// oriel.ui.scroll with follow stays at its end as lines are added, stays where it's left once scrolled up, and
// follows again once scrolled back down; a view opened with place = float floats.
func TestScrollFollowsItsEnd(t *testing.T) {
	a := nodesApp(t)
	a.Run("view.open", registry.Args{"id": "nodes-log", "place": "float", "title": "Log"})
	a.UntilText("line 40", "More")
	end := y(t, a, "line 40")

	a.ClickText("More")
	a.UntilText("line 41")
	if got := y(t, a, "line 41"); got != end {
		t.Errorf("the new line is at %v, not at the end, %v", got, end)
	}

	a.Wheel("line 41", -200)
	at := y(t, a, "line 25")
	a.ClickText("More")
	a.UntilText("line 42")
	if got := y(t, a, "line 25"); got != at {
		t.Errorf("scrolled up, a line moved from %v to %v as one was added", at, got)
	}

	a.Wheel("line 25", 5000)
	a.ClickText("More")
	a.UntilText("line 43")
	if got := y(t, a, "line 43"); got != end {
		t.Errorf("back at the end, the new line is at %v, not %v", got, end)
	}
}

// oriel.ui.text with wrap breaks a long line to the width it's given, losing none of it; without, it's one line as it
// was.
func TestTextWraps(t *testing.T) {
	a := nodesApp(t)
	a.Run("view.open", registry.Args{"id": "nodes-text", "place": "float", "title": "Text"})
	a.UntilText("one line of text")
	var lines []string
	for _, ln := range strings.Split(a.Text(), "\n") {
		if len(ln) > 10 && strings.Contains(long, ln) {
			lines = append(lines, ln)
		}
	}
	if len(lines) < 2 || strings.Join(lines, " ") != long {
		t.Fatalf("the wrapped text's lines: %q", lines)
	}
	if y(t, a, lines[1]) <= y(t, a, lines[0]) {
		t.Error("the second line isn't below the first")
	}
}

// oriel.ui.input with grow fills the width it's given; without, it's its fixed width.
func TestInputGrows(t *testing.T) {
	a := nodesApp(t)
	a.Run("view.open", registry.Args{"id": "nodes-text", "place": "float", "title": "Text"})
	a.UntilText("one line of text")
	narrow, wide := a.Find("Narrow"), a.Find("Wide")
	if narrow == nil || wide == nil {
		t.Fatalf("the fields in the accessibility tree: %+v %+v", narrow, wide)
	}
	if nw, ww := narrow.Bounds.Max.X-narrow.Bounds.Min.X, wide.Bounds.Max.X-wide.Bounds.Min.X; ww <= nw*1.5 {
		t.Errorf("the grown field is %v wide, the other %v", ww, nw)
	}
}

const long = "alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron pi rho sigma tau" +
	" upsilon phi chi psi omega alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu"

// oriel.ui.markdown draws markdown, its newlines breaks with breaks = true and spaces without, and a mermaid fence as
// its code.
func TestMarkdownRenders(t *testing.T) {
	a := nodesApp(t)
	a.Run("view.open", registry.Args{"id": "nodes-text", "place": "float", "title": "Text"})
	a.UntilText("Notes", "bold")
	if a.Has("# Notes", "**bold**") {
		t.Errorf("the markdown's marks are drawn:\n%s", a.Text())
	}
	if y(t, a, "and a break") <= y(t, a, "bold") {
		t.Error("with breaks, a newline isn't a line break")
	}
	if _, ok := a.TextAt("joined with a space"); !ok {
		t.Errorf("without breaks, a newline isn't a space:\n%s", a.Text())
	}
	if !a.Has("graph TD", "A-->B") {
		t.Errorf("a mermaid fence isn't its code:\n%s", a.Text())
	}
}

// A tooltip shows over a node that names one, through oriel.ui.text's options or any node's tooltip field.
func TestTooltipsShowOnHover(t *testing.T) {
	a := nodesApp(t)
	a.Run("view.open", registry.Args{"id": "nodes-text", "place": "float", "title": "Text"})
	a.UntilText("bob", "priya")
	a.Hover("bob")
	a.UntilText("bob@x.io")
	a.Hover("priya")
	a.UntilText("priya@x.io")
}

// oriel.ui.icon_button in the title bar shows its count, none at 0, and a click calls on_click, which lights it.
func TestIconButtonBadgeAndClick(t *testing.T) {
	a := nodesApp(t)
	a.Apply(core.SessionSynced{Session: core.SessionState{ID: "pricing", Name: "pricing", Kind: core.KindWork, Status: core.StatusQuiet}},
		core.SessionFocused{ID: "pricing"}) // a plugin's title-bar views show in a session
	b := a.Find("Chat")
	if b == nil || b.Role != "button" || b.Selected {
		t.Fatalf("the button in the accessibility tree: %+v", b)
	}
	if !badged(a, "3") {
		t.Errorf("no count of 3 on the button:\n%s", a.Text())
	}
	a.Click(centre(b.Bounds), 0)
	a.Until("the button lit", func() bool { b := a.Find("Chat"); return b != nil && b.Selected })
	if badged(a, "3") || badged(a, "0") {
		t.Error("a count on the button at 0")
	}
	a.Run("nodes.message", nil)
	a.Until("a count of 1", func() bool { return badged(a, "1") })
	a.Hover("1")
	a.UntilText("Chat with the team")
}

// badged says the Chat button shows n.
func badged(a *plugintest.App, n string) bool {
	b := a.Find("Chat")
	p, ok := a.TextAt(n)
	if b == nil {
		return false
	}
	r := b.Bounds
	return b != nil && ok && p.X >= r.Min.X && p.X <= r.Max.X && p.Y >= r.Min.Y && p.Y <= r.Max.Y
}

func centre(r render.Rect) render.Point {
	return render.Point{X: (r.Min.X + r.Max.X) / 2, Y: (r.Min.Y + r.Max.Y) / 2}
}

// oriel.view.shown is true while a view of the id is open, floating here, and false once it's closed.
func TestViewShown(t *testing.T) {
	a := nodesApp(t)
	a.Apply(core.SessionSynced{Session: core.SessionState{ID: "pricing", Name: "pricing", Kind: core.KindWork, Status: core.StatusQuiet}},
		core.SessionFocused{ID: "pricing"})
	a.UntilText("log closed")
	a.Run("view.open", registry.Args{"id": "nodes-log", "place": "float", "title": "Log"})
	a.UntilText("log open", "line 40")
	a.Run("view.close", registry.Args{"id": "nodes-log"})
	a.UntilText("log closed")
	if a.Has("line 40") {
		t.Error("the log is still drawn once closed")
	}
}
