package prui

import (
	"cmp"
	"context"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/internal/words"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// timelineFold is the most events a PR's timeline shows before it folds its middle.
const timelineFold = 8

// Timelines are pull requests' timelines as a feature's views show them: one load per PR, read off the loop from its
// code host (registry.PRTimeline) when it's first shown, and again each time the feature reads the PR again.
type Timelines struct {
	h     plugin.Host
	loads map[string]*timeline
}

type timeline struct {
	load  *plugin.Load[[]registry.PREvent]
	read  time.Time // the PR's read the timeline was asked for with
	fixed bool      // a Fix's: never read
}

// NewTimelines are timelines read through h's code hosts.
func NewTimelines(h plugin.Host) *Timelines { return &Timelines{h: h, loads: map[string]*timeline{}} }

// Fix makes url's timeline events, never read from its code host: a fixture's.
func (t *Timelines) Fix(url string, events []registry.PREvent) {
	l := plugin.NewLoad(t.h, func(context.Context, func(string, float64)) ([]registry.PREvent, error) { return events, nil }, plugin.LoadOpts{})
	l.Set(registry.GroupPREvents(events))
	t.loads[url] = &timeline{load: l, fixed: true}
}

// For is url's timeline on hs, read again when read (when the PR was last read) has moved on since it was asked for.
// It's called on the loop.
func (t *Timelines) For(hs registry.HostSite, url string, read time.Time) *plugin.Load[[]registry.PREvent] {
	tl := t.loads[url]
	if tl == nil {
		tl = &timeline{load: plugin.NewLoad(t.h, func(ctx context.Context, _ func(string, float64)) ([]registry.PREvent, error) {
			return registry.PRTimeline(ctx, hs, url)
		}, plugin.LoadOpts{Timeout: time.Minute, Name: "pr timeline"})}
		t.loads[url] = tl
		tl.read = read
		tl.load.Start()
	}
	if !tl.fixed && !read.Equal(tl.read) {
		tl.read = read
		tl.load.Reload()
	}
	return tl.load
}

// TimelineBox is a PR's timeline in a box of its status column: url's on hs, read again when read moves on. A click
// on an event opens it on the host.
func (t *Timelines) TimelineBox(c *ui.Ctx, hs registry.HostSite, url string, read time.Time, help string) {
	if url == "" {
		return
	}
	l := t.For(hs, url, read)
	events, _ := l.Value()
	PRBox(c, "timeline", "TIMELINE", func(c *ui.Ctx) {
		widget.Async(c, "load", l.State(), widget.AsyncOpts{Label: "Reading the timeline", Retry: l.Reload, IsEmpty: len(events) == 0,
			Empty: "Nothing has happened on it yet.", Width: 240, Help: help}, func(c *ui.Ctx) {
			c.Box("pad", ui.Style{W: ui.Flex(1), Pad: ui.Insets{T: 6}}, func(c *ui.Ctx) {
				items := TimelineItems(events)
				if i := widget.Timeline(c, "events", items, widget.TimelineOpts{Fold: timelineFold, Label: "Timeline", Help: help}); i >= 0 && events[i].URL != "" {
					_ = kit.OpenURL(t.h, events[i].URL)
				}
			})
		})
	}, nil)
}

// TimelineItems are a PR's events as a timeline's rows: who did what in plain words, in the colour of what it means.
func TimelineItems(events []registry.PREvent) []widget.TimelineItem {
	out := make([]widget.TimelineItem, len(events))
	for i, e := range events {
		it := timelineItem(e)
		it.Who, it.At, it.Link = e.Who, e.At, e.URL != ""
		if it.Who == "" {
			it.What = capital(it.What)
		}
		out[i] = it
	}
	return out
}

// timelineItem is what an event says, and its glyph and tone.
func timelineItem(e registry.PREvent) widget.TimelineItem {
	note := firstLine(e.Text)
	switch e.Kind {
	case registry.PREventOpened:
		return widget.TimelineItem{Glyph: "○", Tone: widget.TimelineInfo, What: "opened this"}
	case registry.PREventPush:
		what := "pushed a commit"
		if e.Times() > 1 {
			what = "pushed " + words.Counted(e.Times(), "commit")
		}
		return widget.TimelineItem{Glyph: "↑", What: what, Note: kit.JoinParts(kit.ShortSHA(e.Ref), note)}
	case registry.PREventReview:
		return reviewItem(e.State)
	case registry.PREventComment:
		what := "commented"
		if e.Times() > 1 {
			what = "commented " + words.Counted(e.Times(), "time")
		}
		return widget.TimelineItem{Glyph: "●", What: what, Note: note}
	case registry.PREventCI:
		if e.State == string(registry.CheckFailed) {
			what := "CI failed"
			if e.Count > 0 {
				what += " · " + words.Counted(e.Count, "check")
			}
			return widget.TimelineItem{Glyph: "✗", Tone: widget.TimelineFail, What: what, Note: kit.ShortSHA(e.Ref)}
		}
		return widget.TimelineItem{Glyph: "✓", Tone: widget.TimelineOK, What: "CI passed", Note: kit.ShortSHA(e.Ref)}
	case registry.PREventReady:
		return widget.TimelineItem{Glyph: "●", Tone: widget.TimelineInfo, What: "marked this ready for review"}
	case registry.PREventDraft:
		return widget.TimelineItem{Glyph: "○", What: "made this a draft"}
	case registry.PREventRenamed:
		return widget.TimelineItem{Glyph: "✎", What: "retitled this", Note: note}
	case registry.PREventClosed:
		return widget.TimelineItem{Glyph: "✗", Tone: widget.TimelineFail, What: "closed this"}
	case registry.PREventReopened:
		return widget.TimelineItem{Glyph: "○", Tone: widget.TimelineInfo, What: "reopened this"}
	case registry.PREventMerged:
		what := "merged this"
		if e.Text != "" {
			what += " into " + e.Text
		}
		return widget.TimelineItem{Glyph: "◆", Tone: widget.TimelineMerged, What: what}
	}
	return widget.TimelineItem{Glyph: "●", What: cmp.Or(e.Kind, "did something"), Note: note}
}

// reviewItem is a review by its verdict.
func reviewItem(state string) widget.TimelineItem {
	switch state {
	case "approved":
		return widget.TimelineItem{Glyph: "✓", Tone: widget.TimelineOK, What: "approved"}
	case "changes":
		return widget.TimelineItem{Glyph: "✗", Tone: widget.TimelineFail, What: "requested changes"}
	case "dismissed":
		return widget.TimelineItem{Glyph: "–", What: "had a review dismissed"}
	}
	return widget.TimelineItem{Glyph: "●", What: "reviewed"}
}

// firstLine is s's first line.
func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(s)
}

// capital is s with its first letter a capital: an event no one is named for.
func capital(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}
