package api

import (
	"context"
	"errors"
	"fmt"

	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/script"
)

//oriel:api name=link cap=ui
type Link struct{ a *APIs }

//oriel:api doc="Say where links lead, for the card a link in text shows while the pointer rests on it: { name, order (50 by default), match = fn(url), preview = fn(url) }. match returns true for the links it previews, and runs as the card shows, so answer at once; preview returns { kicker, title, text }, or nil for nothing. Of the previewers that match a link, the first by order to answer previews it; the built-ins are code-host (10) and web (90)."
func (l Link) Preview(spec script.Table, where string) error {
	match, _ := spec["match"].(*script.Fn)
	preview, _ := spec["preview"].(*script.Fn)
	p := uireg.LinkPreviewer{Name: str(spec, "name"), Order: 50, Source: where}
	if p.Name == "" || match == nil || preview == nil {
		return fmt.Errorf("a link previewer needs a name, and match and preview functions")
	}
	if o, ok := spec["order"].(float64); ok {
		p.Order = int(o)
	}
	p.Match = func(url string) bool {
		out, ok := l.a.contributed(p.ContributionKind(), p.Name, match, url)
		return ok && len(out) > 0 && out[0] == true
	}
	p.Preview = func(ctx context.Context, url string) (uireg.LinkPreview, error) {
		got := make(chan script.Table, 1)
		l.a.Host.Do(func() {
			out, ok := l.a.contributed(p.ContributionKind(), p.Name, preview, url)
			var t script.Table
			if ok && len(out) > 0 {
				t, _ = out[0].(script.Table)
			}
			got <- t
		})
		select {
		case t := <-got:
			if t == nil {
				return uireg.LinkPreview{}, errors.New("it says nothing of the link")
			}
			return uireg.LinkPreview{Kicker: str(t, "kicker"), Title: str(t, "title"), Text: str(t, "text")}, nil
		case <-ctx.Done():
			return uireg.LinkPreview{}, ctx.Err()
		}
	}
	l.a.own(l.a.Host.Contribute(p))
	return nil
}
