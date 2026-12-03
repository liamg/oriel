package agentui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// A reply waiting on you says, in Home's Needs you, what was asked, who asked and who answered, in which session and
// where, with the answer itself under it. Resolve clears it from the queue where it is; its row opens the request in
// its session.
func TestRepliesWaitingSayWhoWhatAndWhere(t *testing.T) {
	r, a, _ := apptest.AgentWindow(t)
	path := filepath.Join(r.ProjectDir(r.Session), "round.go")
	if err := os.WriteFile(path, []byte("package pricing\n\nfunc RoundMinor() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.Run("request.comment", registry.Args{"body": "Add rate-limit headers to /search"})
	a.WaitSent(t)
	headers := threadWith(t, r, "Add rate-limit headers to /search")
	a.Call(t, "reply", map[string]any{"thread": string(headers.ID), "body": "Done: X-RateLimit-Limit and -Remaining on every response."})
	a.Emit(agent.TurnEnd{})
	r.Run("request.comment", registry.Args{"file": path, "line": 3, "text": "func RoundMinor() {}", "body": "Is half-even right for JPY?"})
	a.WaitSent(t)
	jpy := threadWith(t, r, "Is half-even right for JPY?")
	a.Call(t, "reply", map[string]any{"thread": string(jpy.ID), "body": "Yes: JPY has no minor unit, so it comes back unchanged."})
	a.Emit(agent.TurnEnd{})

	r.TypeKeys("<D-0>")
	r.WaitFrame("each reply with who asked, who answered, where, and the answer", func(s string) bool {
		return apptest.HasAll(s, "Add rate-limit headers to /search", "you asked · Fake answered · w · whole change",
			"Fake: Done: X-RateLimit-Limit and -Remaining on every response.",
			"Is half-even right for JPY?", "you asked · Fake answered · w · pricing/round.go:3",
			"Fake: Yes: JPY has no minor unit, so it comes back unchanged.")
	})

	r.ClickAccessIn("Fake: Done: X-RateLimit-Limit and -Remaining on every response.", "Resolve")
	r.UntilState("the headers request resolved", func(st core.State) bool {
		se, _ := st.Session(r.Session)
		th, _ := se.Snapshot().Thread(headers.ID)
		return th.Status == core.ThreadResolved
	})
	r.WaitFrame("it out of the queue", func(s string) bool {
		return !strings.Contains(s, "Add rate-limit headers to /search") && strings.Contains(s, "Is half-even right for JPY?")
	})

	r.ClickAccessIn("Needs you", "Is half-even right for JPY?")
	r.UntilState("Home put away for the session", func(st core.State) bool { return !st.Home })
	r.WaitFocused("Write to the request")
	r.WaitText("Yes: JPY has no minor unit, so it comes back unchanged.")
}
