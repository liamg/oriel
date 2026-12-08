package assistant_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// A bubble offers what you'd do next: a row for a session you're not in goes there; one for the session in front is
// that session's next step instead. Each bubble has Discuss, which opens its thread in Ori's window, and ✕.
func TestABubbleOffersWhatYoudDoNext(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	for name, kind := range map[string]string{"docs": "work", "rate-limit": "plan"} {
		s.Run("session.start", registry.Args{"kind": kind, "name": name, "provider": "fake", "repos": []string{lw.Repo}})
		lw.Fake.WaitStarted(t)
	}
	st := s.Store().State()
	here, there := apptest.Named(st, "rate-limit"), apptest.Named(st, "docs")
	s.Run("session.open", registry.Args{"id": string(here)})
	s.Until("rate-limit in front", func() bool { s.Frame(); return s.Store().State().Focus == here })
	if err := s.Registry().Options().Set("assistant.remarks", registry.LayerUser, registry.At{}, true); err != nil {
		t.Fatal(err)
	}
	var next string
	for _, se := range s.Store().State().Sessions {
		if se.ID == here {
			for _, a := range registry.Actions(s.Registry(), se) {
				if a.Primary && a.Off == "" {
					next = a.Label
				}
			}
		}
	}

	if next != "Start work" {
		t.Fatalf("the plan's next step is %q", next)
	}
	merged := func(n int, text string) {
		url := "https://github.com/acme/api/pull/" + string(rune('0'+n))
		s.Registry().Fire(context.Background(), "PrMerged", url, &prui.PrMerged{Session: string(here), Project: "api", Number: n, URL: url, Title: text})
	}
	merged(1, "Rate-limit the search endpoint")
	ua := lw.Fake.WaitStarted(t)
	ua.WaitSent(t)
	ua.Emit(agent.TurnStart{})
	if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"text": "The rate-limit plan is done.", "items": []map[string]any{
		{"title": "Go to rate-limit", "session": string(here)}, {"title": "Go to docs", "session": string(there)}}})); err != nil {
		t.Fatal(err)
	}
	ua.Emit(agent.TurnEnd{})
	s.Until("the bubble", func() bool { s.Frame(); return s.Has("The rate-limit plan is done.") })
	if s.Has("Go to rate-limit") {
		t.Error("the bubble offers to go to the session you're in")
	}
	if !s.Has("Go to docs") || !s.Has("Discuss") || s.Find("Dismiss") == nil {
		t.Error("the bubble lacks Go to docs, Discuss or ✕")
	}
	if !s.Has(next) {
		t.Errorf("the bubble doesn't offer the session's next step, %q", next)
	}

	hover := func(text string) { // the pointer on a bubble keeps it up, as it reaches for a button
		s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(s.Node(text).Bounds)})
		s.Frame()
	}
	hover("The rate-limit plan is done.")
	s.ClickNode("Dismiss")
	s.Until("dismissed", func() bool { s.Frame(); return !s.Has("The rate-limit plan is done.") })
	if q := assistantOf(s).Queued(); len(q) != 0 {
		t.Errorf("dismissed, still queued: %q", q)
	}

	s.Advance(time.Hour)                                                                             // past the gap between remarks
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: render.Point{X: 400, Y: 400}}) // you're back
	merged(2, "Cache the price lookups")
	ua.WaitSent(t)
	ua.Emit(agent.TurnStart{})
	if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"text": "Prices are cached now."})); err != nil {
		t.Fatal(err)
	}
	ua.Emit(agent.TurnEnd{})
	s.Until("the second bubble", func() bool { s.Frame(); return s.Has("Prices are cached now.") })
	hover("Prices are cached now.")
	s.ClickText("Discuss")
	s.Until("its thread in Ori's window", func() bool {
		s.Frame()
		return assistantOf(s).Open() && s.Has("Prices are cached now.") && s.Has("+ New chat")
	})
}

// A bubble draws its remark's markdown as blocks, its paragraphs and list items each on lines of their own, with ✕
// in its top right corner, clear of the text.
func TestABubbleDrawsItsMarkdownAsBlocks(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	s.Run("session.start", registry.Args{"kind": "work", "name": "api", "provider": "fake", "repos": []string{lw.Repo}})
	lw.Fake.WaitStarted(t)
	id := apptest.Named(s.Store().State(), "api")
	if err := s.Registry().Options().Set("assistant.remarks", registry.LayerUser, registry.At{}, true); err != nil {
		t.Fatal(err)
	}
	url := "https://github.com/acme/api/pull/1"
	s.Registry().Fire(context.Background(), "PrMerged", url, &prui.PrMerged{Session: string(id), Project: "api", Number: 1, URL: url, Title: "x"})
	ua := lw.Fake.WaitStarted(t)
	ua.WaitSent(t)
	ua.Emit(agent.TurnStart{})
	text := "Two things while you were away:\n\n- Merged in api\n- CI broke on docs\n\nThat's all."
	if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"text": text})); err != nil {
		t.Fatal(err)
	}
	ua.Emit(agent.TurnEnd{})
	s.Until("the bubble", func() bool { s.Frame(); return s.Has("CI broke on docs") })
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(s.Node("CI broke on docs").Bounds)}) // it stays up while read
	s.WantFrame("CI broke on docs")
	lead, merged, broke, end := s.Node("Two things while you were away:"), s.Node("Merged in api"), s.Node("CI broke on docs"), s.Node("That's all.")
	if !(lead.Bounds.Max.Y <= merged.Bounds.Min.Y && merged.Bounds.Max.Y <= broke.Bounds.Min.Y && broke.Bounds.Max.Y <= end.Bounds.Min.Y) {
		t.Errorf("the blocks run together: %v %v %v %v", lead.Bounds, merged.Bounds, broke.Bounds, end.Bounds)
	}
	if strings.Contains(s.Text(), "- CI broke") {
		t.Error("a list item's marker shows as text")
	}
	bub, x := named(s, "Ori says").Bounds, s.Find("Dismiss").Bounds
	if bub.Max.X-x.Max.X > 12 || x.Min.Y-bub.Min.Y > 12 {
		t.Errorf("✕ %v isn't in the bubble's %v top right corner", x, bub)
	}
	if lead.Bounds.Max.X > x.Min.X {
		t.Errorf("the text %v runs under ✕ %v", lead.Bounds, x)
	}
	// Under the pointer, its text gets no wash: nothing's drawn round the text but the bubble itself.
	for range 30 {
		s.Frame() // the wash would ease in
	}
	for _, op := range s.List().Ops {
		if r := op.Rect; op.Kind == render.OpRect && r != bub && r.Min.X <= lead.Bounds.Min.X && r.Min.Y <= lead.Bounds.Min.Y &&
			r.Max.X >= end.Bounds.Max.X && r.Max.Y >= end.Bounds.Max.Y && bub.Min.X <= r.Min.X && r.Max.X <= bub.Max.X && bub.Min.Y <= r.Min.Y && r.Max.Y <= bub.Max.Y {
			t.Errorf("a wash %v over the bubble's text, under the pointer", r)
		}
	}
}
