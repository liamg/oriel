package widget

import (
	"cmp"
	"fmt"
	"strings"
	"time"

	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

var (
	tTimelineRail   = theme.Declare("timeline.rail", "line.strong")
	tTimelineWho    = theme.Declare("timeline.who", "fg")
	tTimelineWhat   = theme.Declare("timeline.what", "fg.muted")
	tTimelineNote   = theme.Declare("timeline.note", "fg.faint")
	tTimelineFold   = theme.Declare("timeline.fold", "accent")
	tTimelineMuted  = theme.Declare("timeline.muted", "fg.faint")
	tTimelineInfo   = theme.Declare("timeline.info", "status.ci")
	tTimelineOK     = theme.Declare("timeline.ok", "ok")
	tTimelineFail   = theme.Declare("timeline.fail", "error")
	tTimelineWarn   = theme.Declare("timeline.warn", "warn")
	tTimelineMerged = theme.Declare("timeline.merged", "violet")
)

// TimelineTone is what colours an event's dot: muted for the everyday (a push, a comment), info for a beginning,
// ok and fail for a verdict, warn for one to look at, merged for the end.
type TimelineTone uint8

const (
	TimelineMuted TimelineTone = iota
	TimelineInfo
	TimelineOK
	TimelineFail
	TimelineWarn
	TimelineMerged
)

func (t TimelineTone) token() theme.TokenID {
	return [...]theme.TokenID{tTimelineMuted, tTimelineInfo, tTimelineOK, tTimelineFail, tTimelineWarn, tTimelineMerged}[min(int(t), 5)]
}

// TimelineItem is one event on a Timeline: who did what, a note under it, and when.
type TimelineItem struct {
	Glyph   string // in its dot: "✓", "↑"
	Tone    TimelineTone
	Who     string // first, in bold: "Bob"
	What    string // after it: "pushed 3 commits"
	Note    string // under it, faint: a commit's subject
	At      time.Time
	Link    bool // it takes a click
	Tooltip string
}

type TimelineOpts struct {
	Label string // the list's accessible name: "Timeline" when ""
	// Fold is the most events shown before the middle folds into "Show N earlier events": the first, and the latest
	// Fold-1, unless that would fold just one. 0 never folds.
	Fold int
	Help string
}

type timelineState struct{ unfolded bool }

// Timeline is events in order down a rail, each a dot in its tone (its glyph in it), who did what and how long ago,
// a note under it; a long one folds its middle until asked. It answers the item clicked, or -1.
func Timeline(c *ui.Ctx, key any, items []TimelineItem, o TimelineOpts) int {
	clicked := -1
	id := c.Next(key)
	st := ui.State[timelineState](c, id)
	shown := make([]int, 0, len(items))
	folded := 0
	if o.Fold > 1 && len(items) > o.Fold+1 && !st.unfolded { // never a fold of one: it would take its row
		folded = len(items) - o.Fold
		shown = append(shown, 0)
		for i := folded + 1; i < len(items); i++ {
			shown = append(shown, i)
		}
	} else {
		for i := range items {
			shown = append(shown, i)
		}
	}
	c.Column(key, ui.Style{W: ui.Flex(1), Role: ui.RoleList, Label: cmp.Or(o.Label, "Timeline"), Help: o.Help}, func(c *ui.Ctx) {
		for n, i := range shown {
			if folded > 0 && n == 1 {
				if timelineFold(c, folded, o.Help) {
					st.unfolded = true
				}
			}
			if timelineRow(c, i, items[i], n == 0, n == len(shown)-1, o.Help) {
				clicked = i
			}
		}
	})
	return clicked
}

// timelineRail is a row's stretch of the rail: a line in to its dot unless it's first, and on out unless it's last.
func timelineRail(c *ui.Ctx, first, last bool, dot func(c *ui.Ctx)) {
	rail := col(c, tTimelineRail)
	line := func(c *ui.Ctx, key string, h ui.Size, on bool) {
		st := ui.Style{W: ui.Px(2), H: h}
		if on {
			st.Fill = rail
		}
		c.Box(key, st, nil)
	}
	c.Column("rail", ui.Style{W: ui.Px(18), H: ui.Flex(1), Cross: ui.Center}, func(c *ui.Ctx) {
		line(c, "in", ui.Px(3), !first)
		dot(c)
		line(c, "out", ui.Flex(1), !last)
	})
}

// timelineRow is one event; it reports a click on one that takes it.
func timelineRow(c *ui.Ctx, key int, it TimelineItem, first, last bool, help string) bool {
	tone := col(c, it.Tone.token())
	label := strings.TrimSpace(it.Who + " " + it.What)
	if it.Note != "" {
		label += ". " + it.Note
	}
	if !it.At.IsZero() {
		label += ", " + AgoLong(c.Now(), it.At)
	}
	st := ui.Style{Dir: ui.Row, W: ui.Flex(1), Gap: 8, Role: ui.RoleListItem, Label: label, Tooltip: it.Tooltip, Help: help, Radius: 4}
	body := func(c *ui.Ctx) {
		timelineRail(c, first, last, func(c *ui.Ctx) {
			c.Box("dot", ui.Style{W: ui.Px(18), H: ui.Px(18), Radius: 9, Fill: alpha(tone, .16), Stroke: alpha(tone, .9), Border: 1, Main: ui.Center,
				Cross: ui.Center}, func(c *ui.Ctx) {
				c.Text("g", cmp.Or(it.Glyph, "•"), uiText(c, 10, typeset.SemiBold, tone))
			})
		})
		c.Column("body", ui.Style{W: ui.Flex(1), Pad: ui.Insets{T: 3, B: 10, R: 4}, Gap: 2}, func(c *ui.Ctx) {
			c.Row("line", ui.Style{W: ui.Flex(1), Gap: 6, Cross: ui.Center}, func(c *ui.Ctx) {
				c.Row("what", ui.Style{W: ui.Flex(1), Gap: 4, Cross: ui.Center, Clip: true}, func(c *ui.Ctx) {
					if it.Who != "" {
						c.Text("who", it.Who, uiText(c, 12, typeset.SemiBold, col(c, tTimelineWho)))
					}
					c.Text("t", it.What, uiText(c, 12, typeset.Normal, col(c, tTimelineWhat)))
				})
				Ago(c, "at", it.At, AgoOpts{Text: MonoFont(10, col(c, tTimelineNote))})
			})
			if it.Note != "" {
				c.Row("note", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
					c.Text("n", it.Note, uiText(c, 11, typeset.Normal, col(c, tTimelineNote)))
				})
			}
		})
	}
	if !it.Link {
		c.Box(key, st, body)
		return false
	}
	return Clickable(c, key, st, body).Clicked
}

// timelineFold is the folded middle, on the rail: a click unfolds it.
func timelineFold(c *ui.Ctx, n int, help string) bool {
	text := fmt.Sprintf("Show %d earlier event", n)
	if n != 1 {
		text += "s"
	}
	fg := col(c, tTimelineFold)
	return Clickable(c, "fold", ui.Style{Dir: ui.Row, W: ui.Flex(1), Gap: 8, Label: text, Help: help, Radius: 4}, func(c *ui.Ctx) {
		timelineRail(c, false, false, func(c *ui.Ctx) {
			c.Box("dot", ui.Style{W: ui.Px(18), H: ui.Px(14), Main: ui.Center, Cross: ui.Center}, func(c *ui.Ctx) {
				c.Text("g", "⋮", uiText(c, 11, typeset.SemiBold, col(c, tTimelineRail)))
			})
		})
		c.Row("t", ui.Style{W: ui.Flex(1), Pad: ui.Insets{T: 1, B: 8}, Clip: true}, func(c *ui.Ctx) {
			c.Text("t", text, uiText(c, 11.5, typeset.Medium, fg))
		})
	}).Clicked
}
