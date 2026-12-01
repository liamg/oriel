package agentui_test

import (
	"slices"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// An address in a comment is a link: a click opens it in the browser, without the full stop after it; so does a
// markdown link's text.
//
// ref:   gfm/spec.md#Autolinks (extension)
// quote: "Trailing punctuation (specifically, `?`, `!`, `.`, `,`, `:`, `*`, `_`, and `~`) will not be considered part of the autolink"
func TestALinkInACommentOpensInTheBrowser(t *testing.T) {
	desk := &apptest.Desktop{}
	r, a, _ := apptest.AgentWindowWith(t, rig.NewHost(t), apptest.WindowOpts{Config: func(c *apptest.Config) { c.Desktop = desk }})
	r.Run("request.comment", registry.Args{"body": "See https://example.com/rounding_rules. Or [the RFC](https://example.com/rfc)."})
	a.WaitSent(t)
	th := threadWith(t, r, "See https://example.com/rounding_rules. Or [the RFC](https://example.com/rfc).")
	r.Run("request.open", registry.Args{"thread": string(th.ID)})
	opened := func(url string) {
		t.Helper()
		r.UntilState(url+" opened", func(core.State) bool {
			var ok bool
			_ = r.Do(func() error { ok = slices.Contains(desk.Opened, url); return nil })
			return ok
		})
	}
	r.ClickAccess("https://example.com/rounding_rules")
	opened("https://example.com/rounding_rules")
	r.ClickAccess("the RFC")
	opened("https://example.com/rfc")
}
