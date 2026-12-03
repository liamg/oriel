package widget

import (
	"cmp"
	"image"
	"strings"
	"time"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

var (
	tLinkCardKicker = theme.Declare("linkcard.kicker", "fg.faint")
	tLinkCardTitle  = theme.Declare("linkcard.title", "fg")
	tLinkCardText   = theme.Declare("linkcard.text", "fg.muted")
	tLinkCardURL    = theme.Declare("linkcard.url", "fg.ghost")
)

// LinkPreview is what a link leads to, as its card shows it.
type LinkPreview struct {
	Pending bool   // still being found out
	Kicker  string // what or where it is: "github.com", "PR #790 · open"
	Title   string
	Text    string      // a few lines: a page's description
	Image   image.Image // a page's picture, or the image linked to
}

// LinkPreviews says what links lead to, for the card a link in text shows once the pointer rests on it; the app
// provides it. ok is false when it has nothing to say of url, and the card shows the address alone.
type LinkPreviews interface {
	LinkPreview(url string) (p LinkPreview, ok bool)
}

// LinkRest is how long the pointer rests on a link before its card opens.
const LinkRest = 500 * time.Millisecond

const linkCardW = 340

type linkRest struct {
	since time.Time
	open  bool
}

// linkCard opens the card of what url leads to by the link anchor, once the pointer has rested on it.
func linkCard(c *ui.Ctx, key any, anchor ui.ID, url string) {
	ps, ok := ui.Service[LinkPreviews](c)
	if !ok || ps == nil {
		return
	}
	st := ui.State[linkRest](c, c.Next(struct{ rest any }{key}))
	if !st.open {
		if !c.PointerOver(anchor) {
			st.since = time.Time{}
			return
		}
		if st.since.IsZero() {
			st.since = c.Now()
		}
		if due := st.since.Add(LinkRest); c.Now().Before(due) {
			c.WakeAt(due)
			return
		}
		st.open = true
	}
	if !HoverCard(c, struct{ card any }{key}, anchor, HoverCardOpts{Label: "Where the link leads", Width: linkCardW, Below: true, Help: linkHelp},
		func(c *ui.Ctx) {
			p, ok := ps.LinkPreview(url)
			if !ok {
				p = LinkPreview{}
			}
			LinkPreviewCard(c, "preview", url, p, linkCardW-24)
		}) {
		st.open, st.since = false, time.Time{}
	}
}

const linkHelp = "shell/links#preview"

// LinkPreviewCard is a link's card, w wide: its picture, what and where it is, its title and a few lines of what it
// says, then its address; while Pending, that it's being looked up.
func LinkPreviewCard(c *ui.Ctx, key any, url string, p LinkPreview, w float32) {
	c.Column(key, ui.Style{W: ui.Px(w), Gap: 6, Role: ui.RoleGroup, Label: cmp.Or(p.Title, url)}, func(c *ui.Ctx) {
		if p.Image != nil {
			if b := p.Image.Bounds(); b.Dx() > 0 && b.Dy() > 0 {
				iw := min(w, float32(b.Dx()))
				if h := iw * float32(b.Dy()) / float32(b.Dx()); h > 180 {
					iw *= 180 / h
				}
				Image(c, "img", p.Image, iw, ImageOpts{Label: cmp.Or(p.Title, "The picture at "+url)})
			}
		}
		if p.Kicker != "" {
			c.Row("kicker", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
				c.Text("t", strings.ToUpper(p.Kicker), KickerFont(col(c, tLinkCardKicker)))
			})
		}
		if p.Title != "" {
			clamped(c, "title", p.Title, w, typeset.FontSpec{Family: typeset.UI, Size: 13, Weight: typeset.SemiBold}, col(c, tLinkCardTitle), 2)
		}
		if p.Text != "" {
			clamped(c, "text", p.Text, w, typeset.FontSpec{Family: typeset.UI, Size: 12}, col(c, tLinkCardText), 3)
		}
		if p.Pending {
			c.Row("pending", ui.Style{Gap: 6, Cross: ui.Center}, func(c *ui.Ctx) {
				Spinner(c, "s", SpinnerOpts{Size: 11, Name: "looking up the link", Help: linkHelp})
				c.Text("t", "Looking it up…", UIFont(11.5, col(c, tLinkCardText)))
			})
		}
		c.Row("url", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("t", url, MonoFont(10, col(c, tLinkCardURL))) })
	})
}

// clamped is s wrapped to w in at most n lines, the last cut with "…" when there's more.
func clamped(c *ui.Ctx, key any, s string, w float32, f typeset.FontSpec, fg render.Color, n int) {
	lines := WrapLines(c.Shaper(), strings.Join(strings.Fields(s), " "), w, f)
	if len(lines) > n {
		lines = lines[:n]
		lines[n-1] += "…"
	}
	c.Column(key, ui.Style{W: ui.Flex(1), Gap: 2}, func(c *ui.Ctx) {
		for i, ln := range lines {
			c.Row(i, ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("t", ln, ui.TextStyle{Font: f, Color: fg}) })
		}
	})
}
