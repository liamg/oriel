package uireg_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/liamg/oriel/registry/uireg"
)

// A link is previewed by the first previewer that matches it and answers, by order: one that errs, panics or says
// nothing gives way to the next; a link none matches has no preview.
func TestPreviewLink(t *testing.T) {
	r := uireg.New()
	pull := func(u string) bool { return strings.Contains(u, "/pull/") }
	r.Contribute(uireg.LinkPreviewer{Name: "page", Order: 90, Match: func(string) bool { return true },
		Preview: func(_ context.Context, u string) (uireg.LinkPreview, error) {
			return uireg.LinkPreview{Title: "page " + u}, nil
		}})
	r.Contribute(uireg.LinkPreviewer{Name: "host", Order: 10, Match: pull,
		Preview: func(context.Context, string) (uireg.LinkPreview, error) {
			return uireg.LinkPreview{}, errors.New("not found")
		}})
	r.Contribute(uireg.LinkPreviewer{Name: "boom", Order: 20, Match: pull,
		Preview: func(context.Context, string) (uireg.LinkPreview, error) { panic("boom") }})
	r.Contribute(uireg.LinkPreviewer{Name: "bad-match", Order: 5, Match: func(string) bool { panic("no") },
		Preview: func(context.Context, string) (uireg.LinkPreview, error) {
			return uireg.LinkPreview{Title: "never"}, nil
		}})
	if got := uireg.LinkPreviewersFor(r, "https://github.com/acme/api/pull/7"); len(got) != 3 || got[0].Name != "host" || got[2].Name != "page" {
		t.Errorf("the previewers of a PR link: %+v", got)
	}
	pr := "https://github.com/acme/api/pull/7"
	p, ok := uireg.PreviewLink(context.Background(), uireg.LinkPreviewersFor(r, pr), pr)
	if !ok || p.Title != "page https://github.com/acme/api/pull/7" {
		t.Errorf("a PR link the host errs on, previewed as %+v, %v", p, ok)
	}
	r2 := uireg.New()
	if _, ok := uireg.PreviewLink(context.Background(), uireg.LinkPreviewersFor(r2, "https://example.com"), "https://example.com"); ok {
		t.Error("a link nothing previews has a preview")
	}
}
