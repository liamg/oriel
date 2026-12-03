package review

import (
	"context"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/internal/clock"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/services"
)

// What the package's outside tests read of its plugins.

func (x *Reviews) Count() int     { return x.count() }
func (x *Reviews) PageOpen() bool { return x.pageOpen() }
func (x *Reviews) ClosePage() {
	_ = x.h.Run(context.Background(), "home.open", registry.Args{"section": "now"})
}

// SetClock has the page judge how old lists and details are by c.
func (x *Reviews) SetClock(c clock.Clock) {
	x.mu.Lock()
	x.clock = c
	x.mu.Unlock()
}

// Fresh asks s for its list now, and gives the ask under way.
func (x *Reviews) Fresh(s registry.HostSite) <-chan struct{} { return x.fresh(s, 0) }

// Titles are the titles of the requests listed from site.
func (x *Reviews) Titles(site string) (out []string) {
	for _, r := range x.rows() {
		if r.req != nil && strings.Contains(r.req.URL, site) {
			out = append(out, r.req.Title)
		}
	}
	return out
}

type ReviewLine = reviewLine

func (x *PRReview) Checkout(ctx context.Context, spec *core.SessionSpec) error {
	return x.prCheckout(ctx, spec)
}
func (x *PRReview) Name(spec *core.SessionSpec) { x.prName(spec) }

var (
	ReviewDraft = reviewDraft
	PRProject   = prProject
	PRSession   = prSession
)

// PRDetail is the pull request at url as the review page last read it: asked for the first time it's wanted.
func (x *PRReview) PRDetail(url string) (state string, done bool) {
	s, _ := kitSites(x).URL(url)
	d := x.detail(s, url)
	x.mu.Lock()
	defer x.mu.Unlock()
	return string(d.d.State), d.done
}

// RefreshPR asks the host for it again.
func (x *PRReview) RefreshPR(url string) { x.refresh(url) }

func kitSites(x *PRReview) services.CodeSites { return kit.Sites(x.h) }
