package widget

import (
	"slices"
	"testing"

	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

var people = []Suggestion{
	{Value: "jkowalski", Detail: "Jan Kowalski"},
	{Value: "akim", Detail: "Ana Kim"},
	{Value: "@acme/platform", Detail: "team"},
	{Value: "kara"},
}

// What's typed matches the start of a value first, then anywhere in it or its detail; nothing is offered for nothing.
func TestSuggestionsMatch(t *testing.T) {
	var got []string
	for _, s := range Matches(people, "K", 8) {
		got = append(got, s.Value)
	}
	if want := []string{"kara", "jkowalski", "akim"}; !slices.Equal(got, want) {
		t.Errorf("k matches %q, want %q", got, want)
	}
	if m := Matches(people, "ana", 8); len(m) != 1 || m[0].Value != "akim" {
		t.Errorf("ana, a name, matches %v", m)
	}
	if m := Matches(people, "a", 2); len(m) != 2 {
		t.Errorf("a limit of 2 gives %d", len(m))
	}
	if m := Matches(people, " ", 8); m != nil {
		t.Errorf("nothing typed matches %v", m)
	}
}

// Typing offers what matches under the field; Down and ⏎ pick one, which empties the field and keeps it focused for
// the next; a click picks too; Escape puts the list away; ⏎ with no match submits what's typed.
func TestSuggestPicks(t *testing.T) {
	text := ""
	var id ui.ID
	var res SuggestResult
	var picked []string
	var submitted string
	h := newHarness(t, theme.Dark, small, func(c *ui.Ctx) {
		c.Column("col", ui.Style{Pad: ui.Pad(10), W: ui.Px(300)}, func(c *ui.Ctx) {
			id = c.Next("who")
			res = Suggest(c, "who", &text, people, SuggestOpts{InputOpts: InputOpts{Label: "Add a reviewer", Help: "test/suggest"}})
			if res.Picked != "" {
				picked = append(picked, res.Picked)
			}
			if res.Submitted {
				submitted = text
			}
		})
	})
	h.click(mid(h.rect(id)))
	if h.find("jkowalski") != nil {
		t.Fatal("suggestions show before anything's typed")
	}
	h.keys("k")
	row := h.find("kara")
	if row == nil || h.find("jkowalski") == nil || !slices.Contains(h.texts(), "Jan Kowalski") {
		t.Fatalf("typing k doesn't offer kara and jkowalski: %q", h.texts())
	}
	if f := h.rect(id); row.Bounds.Min.Y < f.Max.Y {
		t.Errorf("the list at %v isn't under the field %v", row.Bounds, f)
	}
	h.keys("Down", "CR")
	if !slices.Equal(picked, []string{"jkowalski"}) || text != "" || submitted != "" {
		t.Fatalf("Down, ⏎: picked %q, text %q, submitted %q; want jkowalski picked and the field empty", picked, text, submitted)
	}
	h.frame()
	if h.find("kara") != nil {
		t.Error("the list stays up after a pick")
	}
	h.keys("a", "k")
	h.click(mid(h.find("akim").Bounds))
	if !slices.Equal(picked, []string{"jkowalski", "akim"}) {
		t.Fatalf("clicking akim: picked %q", picked)
	}
	h.keys("p", "l")
	if h.find("@acme/platform") == nil {
		t.Fatalf("a click didn't leave the field focused for the next: typing pl offers %q", h.texts())
	}
	h.keys("Esc")
	if h.find("@acme/platform") != nil {
		t.Error("Escape didn't put the list away")
	}
	h.keys("CR")
	if submitted != "pl" || len(picked) != 2 {
		t.Errorf("⏎ with the list away: submitted %q, picked %q; want pl submitted", submitted, picked)
	}
}
