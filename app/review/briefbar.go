//oriel:kind review

package review

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// BriefBarView is a review's brief, pinned across the top of its PR's diff: what the PR means to do, and who wants it.
// ReadingView is its reading in the diff's header: the files read of all, and a way on to the next.
const (
	BriefBarView = kit.DiffTop + "10-brief"
	ReadingView  = kit.DiffHeader + "10-reading"
)

// briefBar is the bar, over the diff of a review session's PR.
type briefBar struct{ x *PRReview }

func (v briefBar) Build(vc uireg.ViewCtx) ui.Node {
	return &ui.Func{Key: "brief-bar", Fn: func(c *ui.Ctx) { v.x.briefBar(c, vc.Instance, vc.Width) }}
}

func (v briefBar) Shown(root string) bool {
	se, _, ok := kit.SessionAt(v.x.h.State(), root)
	return ok && se.Kind == core.KindReview
}

// reading is the review's reading in its diff's header.
type reading struct{ x *PRReview }

func (v reading) Build(vc uireg.ViewCtx) ui.Node {
	return &ui.Func{Key: "reading", Fn: func(c *ui.Ctx) { v.x.readingHead(c, vc.Instance) }}
}

func (v reading) Shown(root string) bool { return briefBar(v).Shown(root) }

// readingHead is the files read of all, and Mark read & next: R, on the file selected.
func (x *PRReview) readingHead(c *ui.Ctx, root string) {
	se, _, ok := kit.SessionAt(x.h.State(), root)
	if !ok {
		return
	}
	th := c.Theme()
	read, all := readCount(x.readingOrder(se))
	c.Row("reading", ui.Style{Gap: 10, Cross: ui.Center, Pad: ui.Insets{R: 8}, Keep: true}, func(c *ui.Ctx) {
		c.Text("n", fmt.Sprintf("%d of %d read", read, all), widget.MonoFont(10.5, th.C(theme.FgFaint)))
		if widget.Button(c, "next", "Mark read & next", widget.ButtonOpts{Ghost: true, Key: "R", Disabled: !x.h.Available("diff.file.review", nil), Help: readingHelp}) {
			x.run("diff.file.review", registry.Args{"reviewed": true, "next": true})
		}
	})
}

// briefBar is the PR in a line, unfolding to its description in place: a click, or gb.
func (x *PRReview) briefBar(c *ui.Ctx, root string, width float32) {
	se, _, ok := kit.SessionAt(x.h.State(), root)
	if !ok {
		return
	}
	full := registry.ReviewDetail{}
	if s, ok := x.site(se); ok {
		d := x.detail(s, reviewPR(se))
		x.mu.Lock()
		full = d.d
		x.mu.Unlock()
	}
	r := full.Request
	note := r.Author
	if head, base := cmp.Or(full.Head, r.Head), cmp.Or(full.Base, r.Base); head != "" && base != "" {
		note = strings.TrimPrefix(note+" · "+head+" → "+base, " · ")
	}
	open := x.briefOpen[se.ID]
	widget.Pinned(c, "brief", &open, widget.PinnedOpts{Kicker: prui.PRLabel(reviewPR(se)), Line: cmp.Or(r.Title, kit.Label(se)), Note: note, Key: "gb",
		Label: "The pull request's brief", Help: readingHelp}, func(c *ui.Ctx) { prDescription(c, x.h, full, width-60) })
	x.briefOpen[se.ID] = open
}

// briefCommands unfold the brief bar.
func (x *PRReview) briefCommands() []registry.Command {
	return []registry.Command{
		{ID: "review.brief.toggle", Grant: registry.Open, Title: "Unfold the pull request's brief over its diff, or fold it again", Available: x.inReview,
			Args: []registry.Arg{registry.StringArg("id")}, Run: func(_ registry.Ctx, a registry.Args) error {
				se, err := x.session(a)
				if err != nil {
					return err
				}
				x.briefOpen[se.ID] = !x.briefOpen[se.ID]
				return nil
			}},
	}
}
