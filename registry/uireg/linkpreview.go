package uireg

import (
	"cmp"
	"context"
	"image"
	"slices"
	"strings"

	"github.com/liamg/oriel/registry"
)

// LinkPreviewer says what links lead to, for the card a link in text shows once the pointer rests on it: a pull
// request's title and state, a page's title, description and picture. Match runs on the app's loop as the card shows,
// so it answers at once; Preview runs off it and may fetch. Of those that match a link, by Order then name, the first
// to answer without an error previews it.
type LinkPreviewer struct {
	Name    string
	Order   int
	Match   func(url string) bool
	Preview func(ctx context.Context, url string) (LinkPreview, error)
	Source  string
}

// LinkPreview is what a link leads to, as a previewer says: what or where it is ("github.com", "PR #790 · open"), its
// title, a few lines of what it says, and a picture.
type LinkPreview struct {
	Kicker, Title, Text string
	Image               image.Image
}

func (LinkPreviewer) ContributionKind() string   { return "link.previewer" }
func (p LinkPreviewer) ContributionName() string { return p.Name }

// LinkPreviewersFor are the previewers that match url, by Order then name; one whose Match panics doesn't.
func LinkPreviewersFor(r registry.Contributions, url string) []LinkPreviewer {
	var out []LinkPreviewer
	for _, p := range registry.ContributionsOf[LinkPreviewer](r) {
		if p.Match == nil || p.Preview == nil {
			continue
		}
		ok := false
		registry.IgnorePanic(func() { ok = p.Match(url) })
		if ok {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b LinkPreviewer) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), strings.Compare(a.Name, b.Name))
	})
	return out
}

// PreviewLink asks ps, url's previewers (LinkPreviewersFor), in turn, and answers the first preview that comes without
// an error and says something; ok is false when none does. A previewer that panics answers nothing.
func PreviewLink(ctx context.Context, ps []LinkPreviewer, url string) (p LinkPreview, ok bool) {
	for _, pv := range ps {
		var got LinkPreview
		var err error
		if registry.IgnorePanic(func() { got, err = pv.Preview(ctx, url) }); err == nil && (got.Title != "" || got.Text != "" || got.Image != nil) {
			return got, true
		}
		if ctx.Err() != nil {
			break
		}
	}
	return LinkPreview{}, false
}
