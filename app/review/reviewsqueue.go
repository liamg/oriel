package review

import (
	"context"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/sessionkit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/services"
	"github.com/liamg/oriel/registry/uireg"
)

// defaultsNote says what Start review starts on: the agent and model a new session gets, whether it's sandboxed, and
// that it opens in front.
func (x *Reviews) defaultsNote() string {
	var last core.SessionState
	for _, se := range x.h.State().Sessions {
		if se.Agent.Provider != "" && se.Created.After(last.Created) {
			last = se
		}
	}
	parts := []string{"your default agent"}
	if last.Agent.Provider != "" {
		parts[0] = strings.ToLower(services.ProviderTitle(x.h, last.Agent.Provider))
		if last.Agent.Model != "" {
			parts[0] += " " + last.Agent.Model
		}
	}
	if sessionkit.DefaultSandbox(x.h.Options()).Container {
		parts = append(parts, "sandbox")
	}
	return strings.Join(append(parts, "opens in front"), " · ")
}

// needsItems are the pull requests waiting on your review that no session has yet: each starts at once from the queue,
// or goes to the Reviews page on it.
func (x *Reviews) needsItems() []uireg.NeedsItem {
	var out []uireg.NeedsItem
	for _, r := range x.rows() {
		if !r.waiting() {
			continue
		}
		q := *r.req
		sub := []string{q.Key()}
		if q.Author != "" {
			sub = append(sub, q.Author)
		}
		sub = append(sub, askedWhom(q))
		out = append(out, uireg.NeedsItem{ID: q.URL, Type: "review-request", Group: uireg.GroupCodeHost, Mine: q.Via == "", Icon: "pullrequest",
			Tone: tRailBadgeReview.Name(), Title: q.Title, Sub: strings.Join(sub, " · "), Created: q.Asked,
			Go: func() { kit.RunOrNotify(x.h, "reviews", "reviews.open", registry.Args{"url": q.URL}) },
			Actions: []uireg.NeedsAction{
				{Label: "Start review", Key: "s", Primary: true, Run: func() {
					if err := x.startNow(registry.Ctx(context.Background()), q.URL, false); err != nil {
						kit.NotifyError(x.h, "reviews", err, true)
					}
				}},
				{Label: "Start in background", Key: "b", Command: "reviews.background.start", Args: registry.Args{"url": q.URL}},
			}})
	}
	return out
}
