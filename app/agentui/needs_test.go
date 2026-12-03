package agentui_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
)

// fakeBus is a needs source as the agentbus plugin is: other people's agents' questions, with a countdown to the
// auto-answer, and review requests, which go once they're acted on.
type fakeBus struct {
	items []uireg.NeedsItem
	ran   []string
	went  []string
}

func (b *fakeBus) drop(id string) {
	b.items = slices.DeleteFunc(b.items, func(c uireg.NeedsItem) bool { return c.ID == id })
}

func (b *fakeBus) source() uireg.NeedsSource {
	return uireg.NeedsSource{Name: "bus", Source: "test", Items: func() []uireg.NeedsItem { return slices.Clone(b.items) }}
}

// busScene is two sessions, search-service in front, and the bus's question (for search-service, 18s old) and review
// request (for flaky-e2e, behind, 2m old).
func busScene(t *testing.T) (*apptest.Scene, *fakeBus) {
	t.Helper()
	s := apptest.New(t, apptest.Options{})
	s.SetNow(apptest.At(14, 30, 0))
	for _, ev := range []core.Event{
		core.SessionSynced{Session: core.SessionState{ID: "flaky-e2e", Name: "flaky-e2e", Kind: core.KindWork, Status: core.StatusQuiet}},
		core.SessionFocused{ID: "flaky-e2e"},
		core.SessionSynced{Session: core.SessionState{ID: "search-service", Name: "search-service", Kind: core.KindWork, Status: core.StatusQuiet}},
		core.SessionFocused{ID: "search-service"},
	} {
		if err := s.Store().Apply(ev); err != nil {
			t.Fatal(err)
		}
	}
	b := &fakeBus{}
	answer := func(id, text string) func() {
		return func() { b.ran = append(b.ran, id+": "+text); b.drop(id) }
	}
	b.items = []uireg.NeedsItem{
		{ID: "q1", Type: "question", Group: uireg.GroupBus, Session: "search-service", Icon: "question", Tone: "status.needs_you",
			Kicker: "agentbus · question", Title: "tom's agent asks about RoundMinor", Sub: "agentbus · search-service",
			Detail: "Is pricing.RoundMinor safe to call for JPY amounts?", Created: s.Now().Add(-18 * time.Second),
			Expires: s.Now().Add(102 * time.Second),
			Actions: []uireg.NeedsAction{{Label: "Safe: precision comes from the currency table", Key: "1", Run: answer("q1", "safe")},
				{Label: "Not yet", Key: "2", Run: answer("q1", "not yet")}}},
		{ID: "r1", Type: "review-request", Group: uireg.GroupBus, Mine: true, Session: "flaky-e2e", Icon: "review", Tone: "violet",
			Kicker: "agentbus · review request", Title: "priya → you: #4418 Add saved searches", Sub: "agentbus · acme/api · +212 -40",
			Created: s.Now().Add(-2 * time.Minute),
			Actions: []uireg.NeedsAction{{Label: "Ignore", Command: "bus.review", Args: registry.Args{"id": "r1", "do": "ignore"}},
				{Label: "Claim", Command: "bus.review", Args: registry.Args{"id": "r1", "do": "claim"}}},
			Go: func() { b.went = append(b.went, "r1") }},
	}
	s.Registry().Command(registry.Command{ID: "bus.review", Run: func(_ registry.Ctx, a registry.Args) error {
		b.ran = append(b.ran, a.String("id")+": "+a.String("do"))
		b.drop(a.String("id"))
		return nil
	}})
	s.Registry().Contribute(b.source())
	s.Frame()
	return s, b
}

// queueRows are the queue's rows, top to bottom, by title.
func queueRows(s *apptest.Scene) []string {
	var out []string
	var walk func(n *render.AccessNode, in bool)
	walk = func(n *render.AccessNode, in bool) {
		if in && n.Role == render.RoleButton && n.Name != "" && !strings.HasPrefix(n.Name, "Snooze ") {
			out = append(out, n.Name)
		}
		in = in || n.Role == render.RoleList && n.Name == "What needs you"
		for _, k := range n.Children {
			walk(k, in)
		}
	}
	walk(s.Access(), false)
	return out
}

// Every source's items are one queue, oldest first, whatever session they're in: the title bar's pill counts them and
// opens them, each session's tab counts its own, and an item opens under its row to be answered there; one answered
// somewhere of its own takes you there. Once answered, it's gone.
func TestTheQueueIsEverySourcesItemsOldestFirst(t *testing.T) {
	s, b := busScene(t)
	s.Node("2 need you")
	s.Node("1 waiting on you") // search-service's tab, in front
	if s.Has("tom's agent asks about RoundMinor") {
		t.Error("an item stacks over the window: only prompts, banners and dialogs come over it")
	}

	s.ClickNode("2 need you")
	s.Until("the queue open", func() bool { return len(queueRows(s)) == 2 })
	if got := queueRows(s); got[0] != "priya → you: #4418 Add saved searches" || got[1] != "tom's agent asks about RoundMinor" {
		t.Fatalf("the queue's rows %q, want the older review request first", got)
	}
	s.ClickNode("tom's agent asks about RoundMinor")
	s.Until("the question open under its row", func() bool { return s.Has("Is pricing.RoundMinor safe to call for JPY amounts?", "1:42") })
	s.ClickTop("Not yet")
	if len(b.ran) != 1 || b.ran[0] != "q1: not yet" {
		t.Fatalf("Not yet ran %v", b.ran)
	}
	s.Until("the answered question gone", func() bool { return s.Find("1 needs you") != nil && len(queueRows(s)) == 1 })

	s.ClickNode("priya → you: #4418 Add saved searches") // it's answered where it goes
	if len(b.went) != 1 {
		t.Fatalf("its row went %v times where it's answered", b.went)
	}
	if s.Has("Claim") {
		t.Error("an item answered somewhere of its own opened under its row too")
	}
}

// What waits in a session you've ended (archived) or deleted doesn't wait on you: its items are out of the queue and
// its count, whichever source gives them, and back with the session if it's brought back.
func TestEndedSessionsAreOutOfTheQueue(t *testing.T) {
	s, _ := busScene(t)
	s.Node("2 need you")
	if err := s.Store().Apply(core.SessionArchived{ID: "flaky-e2e", Archived: true}); err != nil {
		t.Fatal(err)
	}
	s.Until("the archived session's item out of the count", func() bool { return s.Find("1 needs you") != nil })
	s.ClickNode("1 needs you")
	s.Until("the queue open", func() bool { return len(queueRows(s)) == 1 })
	if got := queueRows(s); got[0] != "tom's agent asks about RoundMinor" {
		t.Errorf("the queue's rows %q, want only the live session's question", got)
	}
	if err := s.Store().Apply(core.SessionClosed{ID: "search-service"}); err != nil {
		t.Fatal(err)
	}
	s.Until("the deleted session's item out too", func() bool { return len(queueRows(s)) == 0 && s.Find("2 need you") == nil })
	if err := s.Store().Apply(core.SessionArchived{ID: "flaky-e2e", Archived: false}); err != nil {
		t.Fatal(err)
	}
	s.Until("back with its session", func() bool { return len(queueRows(s)) == 1 })
}

// Snoozing puts an item aside on purpose: until it changes, it's left out of the queue and its counts and folded to
// "1 snoozed" at the queue's foot; once it says something else it's back. Snoozed for a while, it's back after that.
func TestASnoozedItemComesBackOnItsOwn(t *testing.T) {
	s, b := busScene(t)
	if !tabCounts(s, "search-service") || !tabCounts(s, "flaky-e2e") {
		t.Fatal("the session tabs don't both count their item")
	}
	s.Run("needs.snooze.set", registry.Args{"id": "bus/q1"})
	s.Frame()
	s.Node("1 needs you")
	if tabCounts(s, "search-service") || !tabCounts(s, "flaky-e2e") {
		t.Error("search-service's tab still counts its snoozed item, or flaky-e2e's lost its own")
	}
	s.Run("needs.open", nil)
	s.Until("the snoozed item folded at the foot", func() bool { return s.Find("1 snoozed") != nil })
	if slices.Contains(queueRows(s), "tom's agent asks about RoundMinor") {
		t.Error("the snoozed item is still in the queue")
	}

	b.items[0].Detail = "Is pricing.RoundMinor safe for JPY and KRW?"
	s.Frame()
	s.Until("it's back once it changed", func() bool { return s.Find("2 need you") != nil })

	s.Run("needs.snooze.set", registry.Args{"id": "bus/r1", "for": "1h"})
	s.Frame()
	s.Node("1 needs you")
	s.Advance(59 * time.Minute)
	s.Frame()
	s.Node("1 needs you")
	s.Advance(2 * time.Minute)
	s.Frame()
	s.Node("2 need you")
}

// tabCounts says session's tab counts one item waiting on you.
func tabCounts(s *apptest.Scene, session string) bool {
	return tabBadge(s, session) == "1 waiting on you"
}

// tabBadge is the count on the tab named name ("" for none, or no such tab).
func tabBadge(s *apptest.Scene, name string) string {
	var find func(n *render.AccessNode) string
	find = func(n *render.AccessNode) string {
		if strings.HasSuffix(n.Name, " waiting on you") {
			return n.Name
		}
		for _, k := range n.Children {
			if got := find(k); got != "" {
				return got
			}
		}
		return ""
	}
	if tab := s.FindRole(render.RoleTab, name); tab != nil {
		return find(tab)
	}
	return ""
}

// What waits in a session is counted on its own tab, not Home's: Home's tab counts only what no tab shows, items
// with no session and those for a session whose tab is closed. The pill counts everything.
func TestHomesTabCountsWhatNoTabShows(t *testing.T) {
	s, b := busScene(t)
	s.Node("2 need you")
	if !tabCounts(s, "search-service") || !tabCounts(s, "flaky-e2e") {
		t.Fatal("the session tabs don't both count their item")
	}
	if got := tabBadge(s, "Home"); got != "" {
		t.Errorf("Home's tab counts %q, what the sessions' tabs already count", got)
	}

	b.items = append(b.items, uireg.NeedsItem{ID: "c1", Type: "checks", Group: uireg.GroupBus, Mine: true, Icon: "x", Tone: "status.needs_you",
		Kicker: "checks failing", Title: "acme/api#4402 · 2 checks failing", Created: s.Now().Add(-time.Minute)})
	s.Until("the session-less item counted", func() bool { return s.Find("3 need you") != nil })
	if got := tabBadge(s, "Home"); got != "1 waiting on you" {
		t.Errorf("Home's tab counts %q, want the item with no session", got)
	}

	if err := s.Store().Apply(core.TabClosed{ID: "flaky-e2e"}); err != nil {
		t.Fatal(err)
	}
	s.Until("flaky-e2e's tab closed", func() bool { return s.FindRole(render.RoleTab, "flaky-e2e") == nil })
	if got := tabBadge(s, "Home"); got != "2 waiting on you" {
		t.Errorf("Home's tab counts %q, want the item with no session and the one in the session with no tab", got)
	}
	s.Node("3 need you")
}

// ⌘J goes to the oldest thing that needs you, in any session, landing where it's answered. Held, ⌘ walks the queue in
// the switcher, J by J, and letting it go goes to the one picked; Escape stays.
func TestCmdJGoesToWhatNeedsYou(t *testing.T) {
	s, b := busScene(t)
	s.Press("<D-j>")
	s.Frame()
	if len(b.went) != 1 {
		t.Fatalf("⌘J went %v, want to the review request, the oldest", b.went)
	}

	s.UI().Mods(render.ModSuper)
	s.Press("<D-j>")
	s.Frame()
	if s.Find("What needs you") != nil && s.Has("NEEDS YOU · 2") {
		t.Error("the switcher showed at once, before ⌘ was held a moment")
	}
	s.Press("<D-j>")
	s.Frame()
	s.Until("the switcher, on the second", func() bool {
		return s.Has("NEEDS YOU · 2", "Is pricing.RoundMinor safe to call for JPY amounts?")
	})
	s.UI().Mods(0)
	s.Frame()
	s.Frame()
	if s.Has("NEEDS YOU · 2") {
		t.Error("the switcher stayed once ⌘ was let go")
	}
	if len(b.went) != 1 || s.Store().State().Focus != "search-service" {
		t.Errorf("letting go went %v, focus %s; want the question's session, search-service", b.went, s.Store().State().Focus)
	}

	s.UI().Mods(render.ModSuper)
	s.Press("<D-j>")
	s.Press("<D-j>")
	s.Frame()
	s.Until("the switcher up", func() bool { return s.Has("NEEDS YOU · 2") })
	s.Press("<Esc>")
	s.Frame()
	s.UI().Mods(0)
	s.Frame()
	if len(b.went) != 1 || s.Has("NEEDS YOU · 2") {
		t.Errorf("Escape in the switcher went %v", b.went)
	}
}

// Resting the pointer on a tab behind peeks at it: its first item, answerable right there, and Open to go to it. The
// tab in front doesn't.
func TestPeekAtATabBehind(t *testing.T) {
	s, b := busScene(t)
	tab := s.Node("flaky-e2e")
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(tab.Bounds)})
	s.Frame()
	if s.Has("Claim") {
		t.Error("the peek opened at once")
	}
	s.Advance(500 * time.Millisecond)
	s.Frame()
	s.Until("the peek", func() bool {
		return s.Has("priya → you: #4418 Add saved searches", "Claim") && s.Find("Open ⏎") != nil
	})
	s.ClickTop("Claim")
	if len(b.ran) != 1 || b.ran[0] != "r1: claim" {
		t.Fatalf("Claim in the peek ran %v", b.ran)
	}
	if s.Store().State().Focus != "search-service" {
		t.Error("answering in the peek brought its session to the front")
	}
}

// While something needs you in another session, the strip says where ⌘J goes next, and takes you there.
func TestTheStripSaysWhereNextGoes(t *testing.T) {
	s, b := busScene(t)
	s.Until("the strip's next", func() bool { return s.Find("⌘J next: flaky-e2e ›") != nil })
	s.ClickNode("⌘J next: flaky-e2e ›")
	if len(b.went) != 1 {
		t.Fatalf("next went %v", b.went)
	}
	b.drop("r1")
	s.Frame()
	if s.Find("⌘J next: flaky-e2e ›") != nil {
		t.Error("the strip offers next with nothing waiting elsewhere")
	}
}

// Each ask acts where it's drawn and answers through ask.answer: the security key's at the top of the window, the
// sandbox's (network, then gateway) as prompts in the middle one at a time, the question in the queue; the tab counts
// what waits.
func TestAsksActWhereTheyreDrawn(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	s.SetNow(apptest.At(14, 30, 0))
	se := core.SessionState{ID: "flaky-e2e", Name: "flaky-e2e", Kind: core.KindWork, Status: core.StatusPermission,
		Agent: core.AgentState{Provider: "claude", Running: true},
		Asks: []core.Ask{
			{ID: "k1", Kind: core.AskKey, Summary: "git push", Detail: "e2e"},
			{ID: "n1", Kind: core.AskNetwork, Host: "proxy.golang.org:443", Detail: "requested by go mod download"},
			{ID: "g1", Kind: core.AskGateway, Tool: "oriel__push", Summary: "git push origin rethink/rounding"},
			{ID: "q1", Kind: core.AskQuestion, Questions: []core.Question{{Question: "Which colour?", Options: []string{"blue", "green"}}}},
		}}
	for _, ev := range []core.Event{core.SessionSynced{Session: se}, core.SessionFocused{ID: se.ID}} {
		if err := s.Store().Apply(ev); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	s.Registry().Command(registry.Command{ID: "ask.answer", Run: func(_ registry.Ctx, a registry.Args) error {
		ans := a.String("decision")
		if m, ok := a["answers"].(map[string]string); ok {
			ans = m["Which colour?"]
		}
		got = append(got, a.String("ask")+"="+ans+a.String("scope"))
		return s.Store().Apply(core.AskClosed{Session: se.ID, ID: a.String("ask"), Decision: a.String("decision")})
	}})
	s.Frame()
	s.Frame()
	s.Node("4 waiting on you")
	for _, w := range []string{"Touch your security key", "git push · e2e · flaky-e2e", "The agent is trying to connect to proxy.golang.org"} {
		if !strings.Contains(s.FullText(), w) {
			t.Errorf("the frame lacks %q:\n%s", w, s.FullText())
		}
	}
	if strings.Contains(s.FullText(), "git push origin rethink/rounding") {
		t.Errorf("the gateway's prompt is up beside the network's:\n%s", s.FullText())
	}
	s.SetNow(s.Now().Add(time.Second)) // past the moment a prompt ignores input as it comes up
	s.ClickTop("Once")
	s.Until("the gateway's prompt, next", func() bool { return strings.Contains(s.FullText(), "git push origin rethink/rounding") })
	s.SetNow(s.Now().Add(time.Second))
	s.ClickTop("Allow once")
	s.Until("the prompts done", func() bool { return !strings.Contains(s.FullText(), "git push origin rethink/rounding") })
	s.ClickTop("Cancel") // the key's, at the top
	s.Run("needs.open", nil)
	s.Until("the question in the queue", func() bool {
		return slices.ContainsFunc(queueRows(s), func(r string) bool { return strings.Contains(r, "Which colour?") })
	})
	for _, r := range queueRows(s) {
		if strings.Contains(r, "Which colour?") {
			s.ClickNode(r)
		}
	}
	s.Until("the question open", func() bool { return strings.Contains(s.FullText(), "green") })
	s.ClickTop("green")
	want := []string{"n1=allow", "g1=allow", "k1=deny", "q1=green"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("the asks answered %v, want %v", got, want)
	}
}

// A commit whose signing waits shows "Touch your security key" over the window, on its own at the top; its Cancel
// stops the commit and it goes.
func TestSecurityKeyBannerCancelsAWaitingCommit(t *testing.T) {
	r, _, _ := apptest.AgentWindowOn(t, rig.NewHostWith(t, host.Options{KeyWait: 100 * time.Millisecond}))
	st := r.Store.State()
	se, _ := st.Session(apptest.Named(st, "w"))
	p, _ := se.Snapshot().Primary()
	gpg := filepath.Join(t.TempDir(), "gpg")
	if err := os.WriteFile(gpg, []byte("#!/bin/sh\nsleep 5\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, kv := range [][]string{{"commit.gpgsign", "true"}, {"gpg.program", gpg}, {"user.name", "x"}, {"user.email", "x@x"}} {
		if out, err := exec.Command("git", "-C", p.Dir, "config", kv[0], kv[1]).CombinedOutput(); err != nil {
			t.Fatalf("git config: %v: %s", err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(p.Dir, "round.go"), []byte("package pricing\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.Run("ship.commit", registry.Args{"project": p.Name, "message": "two"})
	r.WaitFrame("the key's banner", func(s string) bool { return apptest.HasAll(s, "Touch your security key", "Cancel") })
	r.ClickText("Cancel")
	r.WaitGone("Touch your security key")
	if out, _ := exec.Command("git", "-C", p.Dir, "log", "--format=%s").CombinedOutput(); strings.Contains(string(out), "two") {
		t.Errorf("the cancelled commit was made:\n%s", out)
	}
}

// An item's field of the wrong type is an error naming it, not a quiet zero: mine = "true" isn't false.
func TestLuaNeedsItemFieldsOfTheWrongType(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	for line, want := range map[string]string{
		`L.needs.add({ id = "w1", title = "Hi", mine = "true" })`:                               "mine is a string, not a boolean",
		`L.needs.add({ id = "w2", title = 5 })`:                                                 "title is a number, not a string",
		`L.needs.add({ id = "w3", title = "Hi", expires = "soon" })`:                            "expires is a string, not a number",
		`L.needs.add({ id = "w4", title = "Hi", actions = { { label = "Go", primary = 1 } } })`: "action's primary is a number, not a boolean",
	} {
		if err := s.LuaErr(line); !strings.Contains(err, want) {
			t.Errorf("%s: %q, want %q in it", line, err, want)
		}
	}
	s.Frame()
	if s.Find("1 needs you") != nil {
		t.Error("an item with a wrongly typed field was added")
	}
}

// A Lua plugin adds its own kind of item with oriel.needs.add: it joins the queue, an action runs its command and
// answers it, go lands where it's answered, and oriel.needs.remove takes one away.
func TestLuaNeedsItems(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	var deployed, shown []string
	s.Registry().Command(registry.Command{ID: "deploy.approve", Run: func(_ registry.Ctx, a registry.Args) error {
		deployed = append(deployed, a.String("env"))
		return nil
	}})
	s.Registry().Command(registry.Command{ID: "deploy.show", Run: func(_ registry.Ctx, a registry.Args) error {
		shown = append(shown, a.String("env"))
		return nil
	}})
	s.SetNow(time.Now()) // oriel.needs's expires counts from the real clock
	s.Lua(`L.needs.add({ id = "d1", type = "deploy", group = "github", title = "Deploy api to prod?", kicker = "deploys · approval",
		expires = 90, actions = { { label = "Approve", key = "y", primary = true, command = "deploy.approve", args = { env = "prod" } },
		{ label = "Hold" } } })`)
	s.Lua(`L.needs.add({ id = "d2", type = "deploy", title = "Deploy web to prod?", go = { command = "deploy.show", args = { env = "web" } } })`)
	s.Frame()
	s.Node("2 need you")
	s.Run("needs.open", nil)
	s.Until("both in the queue", func() bool { return len(queueRows(s)) == 2 })
	s.ClickTop("Deploy api to prod?") // the queue's row, over Home's
	s.Frame()
	s.Until("its card open", func() bool { return s.Has("DEPLOYS · APPROVAL", "1:30") })
	s.ClickTop("Approve")
	if len(deployed) != 1 || deployed[0] != "prod" {
		t.Fatalf("Approve ran deploy.approve with %v", deployed)
	}
	s.Until("the approved item gone", func() bool { return s.Find("1 needs you") != nil })
	s.Press("<D-j>")
	s.Frame()
	if len(shown) != 1 || shown[0] != "web" {
		t.Fatalf("⌘J on d2 ran its go with %v", shown)
	}
	s.Lua(`L.needs.remove("d2")`)
	s.Frame()
	s.Node("nothing needs you")
}

// A Lua plugin's item with prompt comes up in the middle of the window, as an agent's permission does, and its action
// answers it.
func TestLuaPromptItems(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	var deployed []string
	s.Registry().Command(registry.Command{ID: "deploy.approve", Run: func(_ registry.Ctx, a registry.Args) error {
		deployed = append(deployed, a.String("env"))
		return nil
	}})
	s.Lua(`L.needs.add({ id = "d1", type = "deploy", title = "Deploy api to prod?", prompt = true,
		actions = { { label = "Approve", key = "y", primary = true, command = "deploy.approve", args = { env = "prod" } } } })`)
	s.Frame()
	s.Frame()
	s.NodeRole(render.RoleDialog, "Deploy api to prod?")
	s.ClickTop("Approve")
	s.Frame()
	if len(deployed) != 1 || deployed[0] != "prod" {
		t.Fatalf("Approve ran deploy.approve with %v", deployed)
	}
	if s.FindRole(render.RoleDialog, "Deploy api to prod?") != nil {
		t.Error("the answered prompt is still up")
	}
}

// A notice that asks something (a question) is in the queue, whoever sent it, until it's answered by its actions. One
// that only tells stays a toast.
func TestNoticesThatAskAreInTheQueue(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	var started []string
	s.Registry().Command(registry.Command{ID: "reviews.background.start", Run: func(_ registry.Ctx, a registry.Args) error {
		started = append(started, a.String("url"))
		return nil
	}})
	s.Host().Notify(core.Notice{ID: "reviews.asked:u1", Severity: core.SevQuestion, Source: "plugin:reviews", Title: "Review requested",
		Text: "mkhan asked you to review api#812", Actions: []core.Action{{Title: "Start review", Command: "reviews.background.start", Args: map[string]any{"url": "u1"}}}})
	s.Host().Notify(core.Notice{ID: "saved", Severity: core.SevInfo, Source: "plugin:x", Text: "Saved the thing"})
	s.Frame()
	s.Frame()
	var titles []string
	for _, c := range uireg.NeedsItems(s.Registry()) {
		titles = append(titles, c.Title)
	}
	if !slices.Contains(titles, "mkhan asked you to review api#812") || slices.Contains(titles, "Saved the thing") {
		t.Fatalf("the queue's items: %q", titles)
	}
	s.Run("needs.open", nil)
	s.Until("the question in the queue", func() bool { return slices.Contains(queueRows(s), "mkhan asked you to review api#812") })
	s.ClickNode("mkhan asked you to review api#812")
	s.Until("its card open", func() bool { return s.Has("REVIEW REQUESTED") })
	s.ClickTop("Start review")
	if len(started) != 1 || started[0] != "u1" {
		t.Fatalf("Start review ran the command with %v", started)
	}
	s.Until("the answered question gone", func() bool { return s.Find("nothing needs you") != nil })
}

// A notice that confirms what you just did is a dialog in the middle of the window, over the rest. Its action answers
// it; Escape cancels it.
func TestConfirmNoticesAreCentredDialogs(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	var discarded int
	s.Registry().Command(registry.Command{ID: "test.discard", Run: func(registry.Ctx, registry.Args) error { discarded++; return nil }})
	ask := func() {
		s.Host().Notify(core.Notice{ID: "test.discard", Severity: core.SevQuestion, Confirm: true, Source: "test", Title: "Discard changes?",
			Text: "Throw away the unstaged changes to a.go?", Actions: []core.Action{{Title: "Discard", Command: "test.discard"},
				{Title: "Keep", Command: "notice.dismiss", Args: map[string]any{"id": "test.discard"}}}})
		s.Frame()
		s.Frame()
	}
	ask()
	d := s.NodeRole(render.RoleDialog, "Discard changes?")
	if !d.Modal {
		t.Error("the dialog doesn't hold focus")
	}
	win, box := apptest.Centre(render.Rect{Max: apptest.MockupSize}), apptest.Centre(d.Bounds)
	if dx, dy := box.X-win.X, box.Y-win.Y; dx < -2 || dx > 2 || dy < -2 || dy > 2 {
		t.Errorf("the dialog's centre is %v, the window's %v", box, win)
	}
	if n := s.Count("Throw away the unstaged changes to a.go?"); n != 1 {
		t.Errorf("the question shows %d times, not once in its dialog", n)
	}

	s.ClickTop("Discard")
	s.Frame()
	if discarded != 1 {
		t.Fatalf("Discard ran %d times", discarded)
	}
	if s.FindRole(render.RoleDialog, "Discard changes?") != nil {
		t.Error("the answered dialog stayed")
	}

	ask()
	s.Type("Esc")
	s.Frame()
	if s.FindRole(render.RoleDialog, "Discard changes?") != nil {
		t.Error("Escape didn't close the dialog")
	}
	if discarded != 1 {
		t.Error("Escape discarded")
	}
	for _, n := range s.Store().State().Notifications {
		if n.ID == "test.discard" && !n.Dismissed {
			t.Error("Escape left the question waiting")
		}
	}
}

// The queue open from the pill over sessions' tabs (one behind with a permission calling for you): a security-key
// touch at the top, a gateway's push, a held connection and a permission, and agentbus's question with its countdown and
// review request, oldest first, the first open under its row.
func TestNeedsSnapshot(t *testing.T) {
	s, _ := busScene(t)
	ago := func(d time.Duration) time.Time { return s.Now().Add(-d) }
	for _, se := range []core.SessionState{
		{ID: "pricing-rounding", Name: "pricing-rounding", Kind: core.KindPlan, Status: core.StatusNeedsYou, Agent: core.AgentState{Provider: "claude", Running: true},
			Asks: []core.Ask{
				{ID: "k1", Kind: core.AskKey, Summary: "git push", Detail: "pricing", Created: ago(10 * time.Second)},
				{ID: "g1", Kind: core.AskGateway, Tool: "oriel__push", Summary: "git push origin rethink/rounding", Detail: "3 commits · +184 -22",
					Rule: "oriel__push", Created: ago(3 * time.Minute)}}},
		{ID: "search-api", Name: "ENG-2231 search api", Kind: core.KindWork, Status: core.StatusPermission, Agent: core.AgentState{Provider: "claude", Running: true},
			Asks: []core.Ask{{ID: "p1", Kind: core.AskPermission, Tool: "Bash", Summary: "make e2e", Created: ago(4 * time.Minute)}}},
	} {
		for _, ev := range []core.Event{core.SessionSynced{Session: se}, core.SessionFocused{ID: se.ID}} {
			if err := s.Store().Apply(ev); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.Store().Apply(core.SessionFocused{ID: "pricing-rounding"}); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	s.Frame()
	s.Run("needs.dismiss", nil) // the gateway's prompt, put off
	s.Run("needs.open", nil)
	s.Run("needs.select.next", nil)
	s.Frame()
	s.Frame()
	s.Lint("the queue")
	s.Golden("needs-queue")
}
