package linkpreview

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/internal/words"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
)

// codeHost previews a pull request on a code host Oriel knows: its title, state, author and size.
func (x *LinkPreview) codeHost() uireg.LinkPreviewer {
	return uireg.LinkPreviewer{Name: "code-host", Order: 10,
		Match: func(u string) bool { _, ok := kit.Sites(x.h).URL(u); return ok },
		Preview: func(ctx context.Context, u string) (uireg.LinkPreview, error) {
			s, ok := kit.Sites(x.h).URL(u)
			if !ok {
				return uireg.LinkPreview{}, errors.New("no code host takes it")
			}
			d, err := registry.LookupReview(ctx, s, u)
			if err != nil {
				return uireg.LinkPreview{}, err
			}
			r := d.Request
			if r.Title == "" {
				return uireg.LinkPreview{}, errors.New("its host says nothing of it")
			}
			state := map[core.PRState]string{core.PROpen: "open", core.PRMerged: "merged", core.PRClosed: "closed"}[d.State]
			if r.Draft && d.State == core.PROpen {
				state = "draft"
			}
			kicker := strings.Join(nonEmpty(s.Label(), "PR "+prui.PRLabel(u), state, r.Author), " · ")
			var facts []string
			if r.Adds > 0 || r.Dels > 0 || r.Files > 0 {
				facts = append(facts, fmt.Sprintf("+%d −%d in %s", r.Adds, r.Dels, words.Counted(r.Files, "file")))
			}
			if head, base := cmp.Or(d.Head, r.Head), cmp.Or(d.Base, r.Base); head != "" && base != "" {
				facts = append(facts, kit.HeadIntoBase(head, base))
			}
			return uireg.LinkPreview{Kicker: kicker, Title: r.Title, Text: strings.Join(facts, " · ")}, nil
		}}
}

// web previews a web page by its head (its title, description and picture), or a picture by itself.
func (x *LinkPreview) web() uireg.LinkPreviewer {
	return uireg.LinkPreviewer{Name: "web", Order: 90, Match: web,
		Preview: func(ctx context.Context, u string) (uireg.LinkPreview, error) {
			g, err := x.fetch.get(ctx, u)
			if err != nil {
				return uireg.LinkPreview{}, err
			}
			host := strings.TrimPrefix(g.at.Hostname(), "www.")
			if g.picture != nil {
				return uireg.LinkPreview{Kicker: host + " · picture", Title: path.Base(g.at.Path), Image: g.picture}, nil
			}
			m := g.page
			p := uireg.LinkPreview{Kicker: cmp.Or(m.site, host), Title: m.title, Text: m.description}
			if m.site != "" && !strings.EqualFold(m.site, host) {
				p.Kicker = m.site + " · " + host
			}
			if pic := m.image; pic != "" {
				if ref, err := url.Parse(pic); err == nil {
					if img, err := x.fetch.picture(ctx, g.at.ResolveReference(ref).String()); err == nil {
						p.Image = img
					}
				}
			}
			return p, nil
		}}
}

func nonEmpty(ss ...string) []string {
	var out []string
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
