package widget

import (
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// An action card picks an action on a click of its button, and on its key while the card or a button in it has focus.
func TestActionCard(t *testing.T) {
	var id, allow ui.ID
	picked := -1
	h := newHarness(t, theme.Dark, render.Point{X: 640, Y: 300}, func(c *ui.Ctx) {
		id = c.Next("card")
		res := ActionCard(c, "card", ActionCardOpts{Title: "Codex wants to run a command", Code: "$ go test ./...", Tone: col(c, tCardFg),
			Note: "rule: Bash(go test:*)", Help: "test/card",
			Actions: []CardAction{{Label: "Allow once", Key: "y", Primary: true}, {Label: "Deny", Key: "n"}, {Label: "Deny with note…", Key: "N"}}},
			func(c *ui.Ctx) {})
		allow = ui.Child(ui.Child(id, "foot0"), 0)
		if res.Action >= 0 {
			picked = res.Action
		}
	})
	h.frame()
	for _, s := range []string{"$ go test ./...", "rule: Bash(go test:*)", "Allow once", "y", "⇧n"} {
		if !h.drew(s) {
			t.Errorf("didn't draw %q: %q", s, h.texts())
		}
	}
	h.click(mid(h.rect(allow)))
	if picked != 0 {
		t.Fatalf("a click on Allow once picked %d", picked)
	}
	picked = -1
	h.keys("n")
	h.frame()
	if picked != 1 {
		t.Errorf("n on the focused button picked %d, want Deny", picked)
	}
	picked = -1
	h.u.Focus(id)
	h.frame()
	h.keys("+N")
	if picked != 2 {
		t.Errorf("⇧n on the card picked %d, want Deny with note", picked)
	}
}

// A title or detail longer than the card wraps onto more lines, every word of it drawn, rather than being cut off.
func TestActionCardWrapsLongText(t *testing.T) {
	title := "Is pricing.RoundMinor safe to call for JPY amounts, given that the currency table has no minor unit for it?"
	detail := "from tom, who's changing the rounding in the checkout service and wants to know before merging"
	h := newHarness(t, theme.Dark, render.Point{X: 360, Y: 400}, func(c *ui.Ctx) {
		ActionCard(c, "card", ActionCardOpts{Kicker: "agentbus · question", Title: title, Detail: detail, Tone: col(c, tCardFg),
			Help: "test/card", Actions: []CardAction{{Label: "Later", Key: "l"}}}, func(c *ui.Ctx) {})
	})
	h.frame()
	h.frame()
	for _, whole := range []string{title, detail} {
		var lines []string
		for _, s := range h.texts() {
			if len(s) > 1 && strings.Contains(whole, s) { // not a key cap
				lines = append(lines, s)
			}
		}
		if len(lines) < 2 || strings.Join(lines, " ") != whole {
			t.Errorf("%q drawn as %q", whole, lines)
		}
	}
}

// A dismissable card's ✕, or Escape while it has focus, dismisses it; a countdown shows its ring and the time
// left.
func TestActionCardDismissAndCountdown(t *testing.T) {
	var id ui.ID
	dismissed := 0
	h := newHarness(t, theme.Dark, render.Point{X: 640, Y: 300}, func(c *ui.Ctx) {
		id = c.Next("card")
		res := ActionCard(c, "card", ActionCardOpts{Kicker: "agentbus · question", Title: "tom's agent asks", Tone: col(c, tCardFg), Help: "test/card",
			Dismiss: true, Countdown: 2 * time.Minute, Left: 102 * time.Second, Actions: []CardAction{{Label: "Answer"}}}, nil)
		if res.Dismissed {
			dismissed++
		}
	})
	h.frame()
	if !h.drew("1:42") || !h.drew("✕") {
		t.Fatalf("no ring or ✕: %q", h.texts())
	}
	h.click(mid(h.rect(ui.Child(ui.Child(id, "kicker"), "dismiss"))))
	if dismissed != 1 {
		t.Fatalf("a click on ✕ dismissed %d times", dismissed)
	}
	h.u.Focus(id)
	h.frame()
	h.keys("Esc")
	if dismissed != 2 {
		t.Errorf("Escape on the card dismissed %d times, want once more", dismissed)
	}
}

func TestMeter(t *testing.T) {
	var id ui.ID
	h := newHarness(t, theme.Dark, small, func(c *ui.Ctx) {
		c.Column("col", ui.Style{W: ui.Px(200)}, func(c *ui.Ctx) {
			id = c.Next("m")
			Meter(c, "m", .25, MeterOpts{Tone: col(c, tCardFg), Label: "context"})
		})
	})
	h.frame()
	if n := h.access(id); n == nil || n.Name != "context 25%" {
		t.Errorf("its accessible node: %+v", n)
	}
	if r := h.rect(id); r.Dx() != 200 || r.Dy() != 4 {
		t.Errorf("rect %v", r)
	}
}

// A stacked meter draws its parts one after another, each its share of the width.
func TestMeterParts(t *testing.T) {
	var id ui.ID
	var read, skim color.NRGBA
	h := newHarness(t, theme.Dark, small, func(c *ui.Ctx) {
		c.Column("col", ui.Style{W: ui.Px(200)}, func(c *ui.Ctx) {
			id = c.Next("m")
			read, skim = col(c, tCardFg), col(c, tMeterTrack)
			skim.R ^= 1
			Meter(c, "m", .5, MeterOpts{Tone: read, Height: 6, Label: "read", Then: []MeterPart{{Frac: .25, Tone: skim}}})
		})
	})
	widths := map[color.NRGBA]float32{}
	for _, op := range h.list.Ops {
		if op.Kind == render.OpRect && (op.Style.Fill == read || op.Style.Fill == skim) {
			widths[op.Style.Fill] = op.Rect.Dx()
		}
	}
	if widths[read] != 100 || widths[skim] != 50 {
		t.Errorf("parts drawn %v wide, want 100 and 50", widths)
	}
	if r := h.rect(id); r.Dy() != 6 {
		t.Errorf("rect %v", r)
	}
	if n := h.access(id); n == nil || n.Name != "read 50%" {
		t.Errorf("its accessible node: %+v", n)
	}
}

// A card that takes focus has it the frame it appears, so its keys answer it whatever had focus; a key typed in
// the moment it appears, on its way to what was being typed in, answers nothing.
func TestACardThatTakesFocusAnswersItsKeysOnceUp(t *testing.T) {
	shown := false
	picked := -1
	h := newHarness(t, theme.Dark, render.Point{X: 640, Y: 300}, func(c *ui.Ctx) {
		c.Box("field", ui.Style{W: ui.Px(100), H: ui.Px(20), Focusable: true}, nil)
		if !shown {
			return
		}
		res := ActionCard(c, "card", ActionCardOpts{Title: "Codex wants to run a command", Tone: col(c, tCardFg), Help: "test/card", TakeFocus: true,
			Actions: []CardAction{{Label: "Allow once", Key: "y", Primary: true}, {Label: "Deny", Key: "n"}}}, func(c *ui.Ctx) {})
		if res.Action >= 0 {
			picked = res.Action
		}
	})
	h.click(10, 10)
	shown = true
	h.frame()
	h.keys("y")
	h.frame()
	if picked != -1 {
		t.Fatalf("a key typed as the card appeared picked %d", picked)
	}
	h.clock.Advance(CardKeyGuard)
	h.frame()
	h.keys("y")
	h.frame()
	if picked != 0 {
		t.Errorf("y, once the card was up, picked %d; want Allow once", picked)
	}
}
