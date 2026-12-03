package widget

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/render/raster"
	"github.com/liamg/oriel/render/snapshot"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// timelineItems are a pull request's story, oldest first, at minutes before the harness's clock.
func timelineItems(now time.Time) []TimelineItem {
	ago := func(m int) time.Time { return now.Add(-time.Duration(m) * time.Minute) }
	return []TimelineItem{
		{Glyph: "○", Tone: TimelineInfo, Who: "liam", What: "opened this", At: ago(300)},
		{Glyph: "↑", Who: "liam", What: "pushed 3 commits", Note: "feat: back off on 429 and retry with jitter, capped at a minute", At: ago(290), Link: true},
		{Glyph: "✗", Tone: TimelineFail, What: "CI failed · 2 checks", At: ago(280), Link: true},
		{Glyph: "✗", Tone: TimelineWarn, Who: "priya", What: "requested changes", At: ago(200), Link: true},
		{Glyph: "↑", Who: "bob", What: "pushed a commit", Note: "fix: jitter", At: ago(120), Link: true},
		{Glyph: "✓", Tone: TimelineOK, What: "CI passed", At: ago(110)},
		{Glyph: "✓", Tone: TimelineOK, Who: "priya", What: "approved", At: ago(60), Link: true},
		{Glyph: "⑂", Tone: TimelineMerged, Who: "liam", What: "merged into main", At: ago(5)},
	}
}

// A Timeline lists its events in order down a rail, each with who did what and how long ago; a click on one that
// takes clicks reports it, and on one that doesn't reports nothing. Text too long for the width is cut with "…".
func TestTimeline(t *testing.T) {
	var items []TimelineItem
	clicked := -1
	size := render.Point{X: 300, Y: 420}
	h := newHarness(t, theme.Dark, size, func(c *ui.Ctx) {
		if items == nil {
			items = timelineItems(c.Now())
		}
		c.Column("page", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Pad: ui.Pad(12), Fill: c.Theme().C(theme.BgBase)}, func(c *ui.Ctx) {
			if i := Timeline(c, "tl", items, TimelineOpts{Label: "Timeline", Help: "test/timeline"}); i >= 0 {
				clicked = i
			}
		})
	})
	h.frame()
	text := frameText(h)
	var at []int
	for _, s := range []string{"opened this", "pushed 3 commits", "CI failed · 2 checks", "requested changes", "pushed a commit", "CI passed", "approved", "merged into main"} {
		i := strings.Index(text, s)
		if i < 0 {
			t.Fatalf("didn't draw %q:\n%s", s, text)
		}
		at = append(at, i)
	}
	if !slices.IsSorted(at) {
		t.Errorf("the events aren't in order:\n%s", text)
	}
	for _, s := range []string{"5h", "5m", "1h"} {
		if !h.drew(s) {
			t.Errorf("no time %q: %q", s, h.texts())
		}
	}
	if h.drew("feat: back off on 429 and retry with jitter, capped at a minute") || !strings.Contains(text, "…") {
		t.Errorf("the long note isn't cut to its width:\n%s", text)
	}
	rows := listItems(h.u.AccessTree())
	if len(rows) != len(items) || !strings.HasPrefix(rows[3].Name, "priya requested changes") {
		t.Fatalf("the rows read as %+v", rows)
	}
	for _, r := range rows {
		if r.Bounds.Max.X > float32(size.X)-12+.5 {
			t.Errorf("%q runs out of its box: %v", r.Name, r.Bounds)
		}
	}
	h.click(mid(rows[3].Bounds))
	if clicked != 3 {
		t.Errorf("a click on the review reported %d", clicked)
	}
	clicked = -1
	h.click(mid(rows[0].Bounds))
	if clicked != -1 {
		t.Errorf("a click on an event that takes none reported %d", clicked)
	}
	snapshot.GoldenPNG(t, "testdata/timeline.png", raster.Render(h.list, size, 1, resolved(t, theme.Dark).C(theme.BgBase)), 0.02, 0.001)
}

// A long timeline shows its first event and its latest, its middle folded into "Show N earlier events" until that's
// clicked.
func TestTimelineFolds(t *testing.T) {
	var items []TimelineItem
	h := newHarness(t, theme.Dark, render.Point{X: 320, Y: 600}, func(c *ui.Ctx) {
		if items == nil {
			for i := range 12 {
				items = append(items, TimelineItem{Who: "bob", What: fmt.Sprintf("event %d", i), At: c.Now().Add(-time.Duration(12-i) * time.Hour)})
			}
		}
		Timeline(c, "tl", items, TimelineOpts{Fold: 5, Help: "test/timeline"})
	})
	h.frame()
	text := frameText(h)
	for _, want := range []string{"event 0", "Show 7 earlier events", "event 8", "event 11"} {
		if !strings.Contains(text, want) {
			t.Fatalf("no %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "event 1\n") || strings.Contains(text, "event 7") {
		t.Fatalf("the middle isn't folded:\n%s", text)
	}
	var fold *render.AccessNode
	for _, n := range flatten(h.u.AccessTree()) {
		if n.Name == "Show 7 earlier events" {
			fold = n
		}
	}
	if fold == nil {
		t.Fatal("the fold isn't a control")
	}
	h.click(mid(fold.Bounds))
	h.frame()
	if text := frameText(h); !strings.Contains(text, "event 4") || strings.Contains(text, "earlier event") {
		t.Errorf("unfolded:\n%s", text)
	}
}

func listItems(n *render.AccessNode) []*render.AccessNode {
	var out []*render.AccessNode
	for _, k := range flatten(n) {
		if k.Role == render.RoleListItem {
			out = append(out, k)
		}
	}
	return out
}

func flatten(n *render.AccessNode) []*render.AccessNode {
	if n == nil {
		return nil
	}
	out := []*render.AccessNode{n}
	for _, k := range n.Children {
		out = append(out, flatten(k)...)
	}
	return out
}
