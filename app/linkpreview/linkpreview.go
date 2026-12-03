// Package linkpreview gives links in text their cards: what each leads to, asked of the link previewers off the app's
// loop, once per link. It brings the built-in previewers: a code host's pull requests, and web pages and pictures.
package linkpreview

import (
	"context"
	"reflect"
	"sync"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/work"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/ui/widget"
)

// optPreview says which links' cards fetch what they lead to: "public", the internet's; "all", this machine's and
// private networks' too; "off", none.
const optPreview = "ui.link_preview"

// keep is how many links' answers are kept; the oldest go first.
const keep = 256

// LinkPreview is the plugin.
type LinkPreview struct {
	kit.Disposer
	h     plugin.Host
	busy  work.Busy
	fetch *fetcher

	mu    sync.Mutex
	cache map[string]*answer
	order []string // the cache's links, oldest first
}

type answer struct {
	done bool
	p    widget.LinkPreview
	ok   bool
}

func (x *LinkPreview) Manifest() plugin.Manifest { return plugin.Manifest{ID: "link-preview"} }

func (x *LinkPreview) Activate(_ context.Context, h plugin.Host) error {
	x.h, x.cache = h, map[string]*answer{}
	x.fetch = newFetcher(func() bool { return x.mode() != "all" })
	x.Add(h.Option(registry.OptionSpec{Name: optPreview, Type: registry.Enum, Values: []string{"public", "all", "off"}, Default: "public",
		Scopes: registry.ScopeUser,
		Help: "Show what a link in text leads to while the pointer rests on it: a pull request's title and state, a page's title, description and picture. " +
			"public fetches pages from the internet, never from this machine or a private network; all fetches those too; off shows only the address."}))
	x.Add(h.Contribute(registry.Busy{Name: "link-preview", Busy: x.busy.Busy}))
	x.Add(h.ProvideUI(reflect.TypeFor[widget.LinkPreviews](), previews{x}))
	x.Add(h.Contribute(x.codeHost()))
	x.Add(h.Contribute(x.web()))
	return nil
}

func (x *LinkPreview) Deactivate(ctx context.Context) error {
	x.busy.Wait()
	return x.Disposer.Deactivate(ctx)
}

func (x *LinkPreview) mode() string {
	m, _ := registry.Option[string](x.h.Options(), optPreview, registry.At{})
	return m
}

// previews is the UI's widget.LinkPreviews.
type previews struct{ x *LinkPreview }

// LinkPreview is what url leads to: kept from the first time it was asked, while it's being found out Pending.
func (p previews) LinkPreview(url string) (widget.LinkPreview, bool) {
	x := p.x
	if x.mode() == "off" {
		return widget.LinkPreview{}, false
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if a, ok := x.cache[url]; ok {
		if !a.done {
			return widget.LinkPreview{Pending: true}, true
		}
		return a.p, a.ok
	}
	ps := uireg.LinkPreviewersFor(x.h, url)
	a := &answer{done: len(ps) == 0}
	x.remember(url, a)
	if a.done {
		return widget.LinkPreview{}, false
	}
	x.busy.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		got, ok := uireg.PreviewLink(ctx, ps, url)
		x.mu.Lock()
		a.p, a.ok, a.done = widget.LinkPreview{Kicker: got.Kicker, Title: got.Title, Text: got.Text, Image: got.Image}, ok, true
		x.mu.Unlock()
		x.h.Redraw()
	})
	return widget.LinkPreview{Pending: true}, true
}

// remember keeps a as url's answer, forgetting the oldest past keep.
func (x *LinkPreview) remember(url string, a *answer) {
	x.cache[url] = a
	x.order = append(x.order, url)
	for len(x.order) > keep {
		delete(x.cache, x.order[0])
		x.order = x.order[1:]
	}
}
