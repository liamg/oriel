package tickets_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/registry/services"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/gitx"
	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/integ/github/ghtest"
	"github.com/liamg/oriel/integ/linear/lineartest"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/script"
)

// jiraManifest and jiraLua are a second tracker, Jira-like, for tests only: its keys are OPS-n, and it answers from
// memory, keeping what it was asked to do in `calls`.
const jiraManifest = `id = "acme/jira"
version = "0.1.0"
description = "A Jira-like tracker"

[permissions]
secrets        = { JIRA_TOKEN = "acme.atlassian.net", why = "Your Jira API token" }
"agent.prompt" = { why = "Your Jira issues, to the agents" }
`

const jiraLua = `
local issues = {
  { key = "OPS-7", title = "Rotate the staging certificates", url = "https://acme.atlassian.net/browse/OPS-7", state = "In Progress",
    stage = "started", project = "Platform", priority = 1, priority_label = "Highest" },
  { key = "OPS-12", title = "Alert on queue depth", url = "https://acme.atlassian.net/browse/OPS-12", state = "To Do",
    project = "Platform", priority = 3, priority_label = "Medium", blocked_by = { "OPS-7" } },
}
calls = {}
oriel.ticket.tracker{ name = "jira", title = "Jira", order = 5, keys = "^OPS-[0-9]+$", secret = "JIRA_TOKEN",
  assigned = function(done) done(issues) end,
  lookup = function(key, done)
    for _, t in ipairs(issues) do
      if t.key == key then
        local d = {}
        for k, v in pairs(t) do d[k] = v end
        d.summary, d.facts = "Page when the jobs queue backs up.", { "acme.atlassian.net/browse/" .. key, "1 comment" }
        d.context = "Jira issue " .. key .. ": " .. t.title .. "\n\n## Comments (1)\n\n> Use the p95, not the max."
        return done(d)
      end
    end
    done(nil, "Issue does not exist: " .. key)
  end,
  start = function(key, done) calls[#calls + 1] = "start " .. key; done({ moved = true, state = "In Progress" }) end,
  review = function(key, done) calls[#calls + 1] = "review " .. key; done({ moved = true, state = "In Review" }) end,
  done = function(key, reply) calls[#calls + 1] = "done " .. key; reply({ moved = true, state = "Done" }) end,
  link = function(key, pr, done) calls[#calls + 1] = "link " .. key .. " #" .. math.floor(pr.number) .. " " .. pr.title; done() end }
`

// loadJira runs the Jira-like tracker as an installed plugin's Lua.
func loadJira(t *testing.T, s *apptest.Scene) *script.VM {
	t.Helper()
	m, err := plugin.ParseManifest([]byte(jiraManifest))
	if err != nil {
		t.Fatal(err)
	}
	g := plugin.NewGrants()
	g.Grant(m.ID, m.Permissions)
	vm := s.PluginVM(plugin.Caller{ID: m.ID, Dir: t.TempDir(), Guard: g})
	if err := vm.Load(script.Chunk{Name: "init.lua", Source: []byte(jiraLua)}); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	return vm
}

func jiraCalls(vm *script.VM) []string {
	var out []string
	list, _ := apptest.LuaGlobal(vm, "calls").([]any)
	for _, c := range list {
		out = append(out, c.(string))
	}
	return out
}

// Tickets are the app's, built on any tracker: the omnibox's `!` lists Linear's and the Jira-like one's in one order
// (crit's: priority, blocked last, started, with a PR, key), asks for the key of a tracker that has none, and the
// assistant's my_tickets reads them all.
func TestTicketTrackersSideBySide(t *testing.T) {
	l := lineartest.New(t)
	change, secrets := linearConfig(t, l)
	if err := secrets.SetSecret("LINEAR_TOKEN", lineartest.Key); err != nil {
		t.Fatal(err)
	}
	s := apptest.New(t, apptest.Options{Config: change})
	loadLinear(t, s)
	loadJira(t, s)

	s.Run("omnibox.open", registry.Args{"query": "!"})
	s.Until("Linear's tickets", func() bool { return strings.Contains(s.Text(), "ENG-2231") })
	if text := s.Text(); !strings.Contains(text, "Set your Jira API key") || strings.Contains(text, "OPS-7") {
		t.Errorf("Jira's tickets before its key:\n%s", text)
	}
	ctx := registry.WithAgent(context.Background(), kit.AssistantAgent)
	tools := registry.AgentToolsFor(s.Registry(), kit.AssistantAgent, true)
	my := tools[slices.IndexFunc(tools, func(t registry.AgentTool) bool { return t.Name == "my_tickets" })]
	out, err := s.CallTool(ctx, apptest.Timeout, my, nil)
	if err != nil || !strings.Contains(out, "ENG-2231") || !strings.Contains(out, "No Jira API key is set yet: :TicketKey jira sets one.") {
		t.Errorf("my_tickets without Jira's key: %s %v", out, err)
	}

	s.Run("omnibox.open", registry.Args{"query": "!"})
	s.Until("the ask for Jira's key", func() bool { return strings.Contains(s.Text(), "Set your Jira API key") })
	s.Type("CR")
	s.Until("the secrets dialog", func() bool { return strings.Contains(s.Text(), "Set JIRA_TOKEN") })
	for _, r := range "jira-t0ken" {
		s.Type(string(r))
	}
	s.Type("CR")
	if v, _ := secrets.Secret("JIRA_TOKEN"); v != "jira-t0ken" {
		t.Fatalf("the Jira key: %q", v)
	}

	s.Run("omnibox.open", registry.Args{"query": "!"})
	s.Quiet()              // Jira's tickets come in after the omnibox has asked for the source's items
	s.Advance(time.Second) // which it asks for again once they're half a second old
	s.Until("both trackers' tickets", func() bool {
		text := s.TextIn("Search everything")
		return strings.Contains(text, "OPS-12") && strings.Contains(text, "ENG-2219")
	})
	text := strings.ReplaceAll(s.TextIn("Search everything"), "\n", "")
	order := []string{"OPS-7 Rotate the staging certificates", "ENG-2231 Search API returns stale results after a reindex",
		"ENG-2219 Round minor units half-even, per currency", "OPS-12 Alert on queue depth"}
	at := -1
	for _, want := range order {
		i := strings.Index(text, want)
		if i < at {
			t.Errorf("%q isn't in order:\n%s", want, text)
		}
		at = i
	}
	for _, want := range []string{"IN PROGRESS", "TO DO", "blocked · medium", "highest"} {
		if !strings.Contains(text, want) {
			t.Errorf("the tickets lack %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "Set your") {
		t.Errorf("a key is still asked for:\n%s", text)
	}

	out, err = s.CallTool(ctx, apptest.Timeout, my, nil)
	if err != nil {
		t.Fatal(err)
	}
	var mine []struct {
		Key, Tracker, URL, Priority string
		Blocked                     bool
	}
	if err := json.Unmarshal([]byte(out), &mine); err != nil {
		t.Fatalf("my_tickets: %v\n%s", err, out)
	}
	var got []string
	for _, m := range mine {
		got = append(got, m.Tracker+" "+m.Key)
	}
	if want := "Jira OPS-7,Linear ENG-2231,Linear ENG-2240,Linear ENG-2219,Jira OPS-12,Linear ENG-2252"; strings.Join(got, ",") != want {
		t.Errorf("my_tickets: %v, want %s", got, want)
	}
	if mine[4].URL != "https://acme.atlassian.net/browse/OPS-12" || !mine[4].Blocked || mine[4].Priority != "Medium" {
		t.Errorf("OPS-12: %+v", mine[4])
	}
}

// A ticket from any tracker starts work. The launcher's card is the Jira-like tracker's
// (its key pattern takes OPS-12, Linear's doesn't get it), the agent gets its context, and as the session starts that
// tracker, not Linear, moves it into progress.
func TestStartWorkFromAnyTracker(t *testing.T) {
	l := lineartest.New(t)
	change, secrets := linearConfig(t, l)
	if err := secrets.SetSecret("LINEAR_TOKEN", lineartest.Key); err != nil {
		t.Fatal(err)
	}
	if err := secrets.SetSecret("JIRA_TOKEN", "jira-t0ken"); err != nil {
		t.Fatal(err)
	}
	lw := rig.NewHost(t)
	if _, err := lw.W.AddRepoPath(context.Background(), lw.Repo); err != nil {
		t.Fatal(err)
	}
	s := apptest.New(t, apptest.Options{Config: func(cfg *apptest.Config) { apptest.Connect(lw.W)(cfg); change(cfg) }})
	s.UntilState("the machine", func(st core.State) bool { return !st.Machine.Sampled.IsZero() })
	loadLinear(t, s)
	jira := loadJira(t, s)
	if err := s.Registry().Options().Set("sandbox.default", registry.LayerUser, registry.At{}, "host"); err != nil {
		t.Fatal(err)
	}

	s.Run("omnibox.open", registry.Args{"query": "!OPS-12"})
	s.Until("the ticket", func() bool { return strings.Contains(s.Text(), "Alert on queue depth") })
	s.Type("CR")
	s.Until("the card", func() bool { return strings.Contains(s.Text(), "Page when the jobs queue backs up.") })
	s.WantFrame("from ticket", "OPS-12", "TO DO", "1 comment", "the ticket, comments and attachments go to the agent as context")
	s.Run("session.launch", nil)
	sent := lw.Fake.WaitStarted(t).WaitSent(t)
	if !strings.Contains(sent.Text, "Jira issue OPS-12: Alert on queue depth") || !strings.Contains(sent.Text, "> Use the p95, not the max.") {
		t.Errorf("the agent wasn't given the issue:\n%s", sent.Text)
	}
	s.Until("the move", func() bool { return slices.Contains(jiraCalls(jira), "start OPS-12") })
	s.Until("the notice", func() bool { return strings.Contains(s.FullText(), "OPS-12 moved to In Progress in Jira") })
	for _, m := range l.Mutations() {
		t.Errorf("Linear was changed: %+v", m)
	}
}

// A session's PR goes to its ticket's tracker, whichever: linked, then the ticket into review while it's open.
func TestPRLinkedToAnyTracker(t *testing.T) {
	s, _, hub, first, _ := apptest.ShipScene(t)
	jira := loadJira(t, s)
	var api string
	for _, p := range first.Projects {
		if p.Name == "search-api" {
			api = p.Repo
		}
	}
	s.Run("session.start", registry.Args{"kind": "work", "prompt": "Queue depth alert", "ticket": "OPS-12", "provider": "fake",
		"repos": []string{api}})
	st := s.UntilState("the OPS-12 session in front", func(st core.State) bool {
		se, ok := st.Session(st.Focus)
		return ok && se.Snapshot().Ticket == "OPS-12" && se.Snapshot().Branch != ""
	})
	se, _ := st.Session(st.Focus)
	pr := hub.AddPR("acme/search-api", gh.PR{Title: "feat: alert on queue depth", Head: se.Snapshot().Branch, Base: "main"})
	s.Run("ship.refresh", nil)
	link := "link OPS-12 #" + strconv.Itoa(pr.Number) + " feat: alert on queue depth"
	s.Until("the PR linked and the issue in review", func() bool {
		c := jiraCalls(jira)
		return slices.Contains(c, link) && slices.Contains(c, "review OPS-12")
	})
	s.Until("the notice", func() bool { return strings.Contains(s.FullText(), "OPS-12 moved to In Review in Jira") })
}

// ticketScene is the app on a session host with the fake agent, Linear (its key set) and the Jira-like tracker loaded.
func ticketScene(t *testing.T) (*apptest.Scene, *rig.Host, *lineartest.Linear, *script.VM) {
	t.Helper()
	l := lineartest.New(t)
	change, secrets := linearConfig(t, l)
	if err := secrets.SetSecret("LINEAR_TOKEN", lineartest.Key); err != nil {
		t.Fatal(err)
	}
	if err := secrets.SetSecret("JIRA_TOKEN", "jira-t0ken"); err != nil {
		t.Fatal(err)
	}
	lw := rig.NewHost(t)
	if _, err := lw.W.AddRepoPath(context.Background(), lw.Repo); err != nil {
		t.Fatal(err)
	}
	s := apptest.New(t, apptest.Options{Config: func(cfg *apptest.Config) { apptest.Connect(lw.W)(cfg); change(cfg) }})
	s.UntilState("the machine", func(st core.State) bool { return !st.Machine.Sampled.IsZero() })
	loadLinear(t, s)
	jira := loadJira(t, s)
	if err := s.Registry().Options().Set("sandbox.default", registry.LayerUser, registry.At{}, "host"); err != nil {
		t.Fatal(err)
	}
	return s, lw, l, jira
}

// startTicketSession starts a session on ticket (none for ""), and gives it once it's in front.
func startTicketSession(t *testing.T, s *apptest.Scene, lw *rig.Host, prompt, ticket string) core.SessionState {
	t.Helper()
	before := s.Store().State().Focus
	s.Run("session.start", registry.Args{"kind": "plan", "prompt": prompt, "ticket": ticket, "provider": "fake"})
	st := s.UntilState(prompt+" in front", func(st core.State) bool { return st.Focus != "" && st.Focus != before })
	lw.Fake.WaitStarted(t)
	se, _ := st.Session(st.Focus)
	return se.Snapshot()
}

// continueTicket checks that Start work on key, from the omnibox's `!` and from the launcher's card, continues se
// rather than starting another session: each shows "Continue · <name>" first, and brings se to the front.
func continueTicket(t *testing.T, s *apptest.Scene, other core.SessionID, se core.SessionState, key, card string) {
	t.Helper()
	sessions := len(s.Store().State().Sessions)
	name := se.Name
	if name == "" {
		name = string(se.ID)
	}
	focus := func() {
		if err := s.Store().Apply(core.SessionFocused{ID: other}); err != nil {
			t.Fatal(err)
		}
	}

	focus()
	s.Run("omnibox.open", registry.Args{"query": "!" + key})
	s.Until("the ticket's session", func() bool { return strings.Contains(s.Text(), "Continue · "+name) })
	if !strings.Contains(s.Text(), "↵ continues it in "+name) {
		t.Errorf("the preview doesn't say it continues:\n%s", s.Text())
	}
	s.Type("CR")
	s.UntilState(key+"'s session in front", func(st core.State) bool { return st.Focus == se.ID })
	if strings.Contains(s.Text(), "NEW SESSION") {
		t.Errorf("the launcher opened:\n%s", s.Text())
	}

	focus()
	s.Run("session.new", registry.Args{"kind": "plan", "ticket": key})
	s.Until("the card", func() bool {
		return strings.Contains(s.Text(), card) && strings.Contains(s.Text(), "Continue · "+name)
	})
	s.Run("session.launch", nil)
	s.UntilState(key+"'s session in front from the launcher", func(st core.State) bool { return st.Focus == se.ID })
	s.Until("the launcher closed", func() bool { return !strings.Contains(s.Text(), "NEW SESSION") })
	if n := len(s.Store().State().Sessions); n != sessions {
		t.Errorf("%d sessions, %d before: a duplicate was started", n, sessions)
	}
}

// If a session already exists for a ticket, it's continued instead of creating a duplicate: Start work on a
// Jira-like ticket with a session brings that session to the front, from the omnibox and from the launcher, and an
// archived one is resumed.
func TestContinueTicketSession(t *testing.T) {
	s, lw, _, jira := ticketScene(t)
	se := startTicketSession(t, s, lw, "Queue depth alert", "OPS-12")
	other := startTicketSession(t, s, lw, "Something else", "")
	continueTicket(t, s, other.ID, se, "OPS-12", "Page when the jobs queue backs up.")

	s.Run("session.archive", registry.Args{"id": string(se.ID)})
	s.UntilState("the session archived", func(st core.State) bool {
		a, _ := st.Session(se.ID)
		return a.Snapshot().Archived
	})
	if err := s.Store().Apply(core.SessionFocused{ID: other.ID}); err != nil {
		t.Fatal(err)
	}
	sessions := len(s.Store().State().Sessions)
	s.Run("omnibox.open", registry.Args{"query": "!OPS-12"})
	s.Until("the archived session offered", func() bool { return strings.Contains(s.Text(), "Continue · ") })
	s.Type("CR")
	s.UntilState("the archived session resumed in front", func(st core.State) bool {
		a, _ := st.Session(se.ID)
		return st.Focus == se.ID && !a.Snapshot().Archived
	})
	if n := len(s.Store().State().Sessions); n != sessions {
		t.Errorf("%d sessions, %d before", n, sessions)
	}
	if c := jiraCalls(jira); calledTimes(c, "start OPS-12") > 1 {
		t.Errorf("the ticket was started again: %v", c)
	}
}

// Continue is the app's, whatever the tracker: a Linear ticket whose session is stopped resumes it, and the launcher's
// card for it continues it too.
func TestLinearContinueTicketSession(t *testing.T) {
	s, lw, _, _ := ticketScene(t)
	se := startTicketSession(t, s, lw, "Stale results", "ENG-2231")
	other := startTicketSession(t, s, lw, "Something else", "")
	s.Run("session.stop", registry.Args{"id": string(se.ID)})
	s.UntilState("the session stopped", func(st core.State) bool {
		a, _ := st.Session(se.ID)
		return !a.Snapshot().Agent.Running
	})
	continueTicket(t, s, other.ID, se, "ENG-2231", "linked PR #4398")
	s.UntilState("the session resumed", func(st core.State) bool {
		a, _ := st.Session(se.ID)
		return a.Snapshot().Agent.Running
	})
}

// shipPRs raises a PR for each of the session's projects named, on its branch, and gives them by project.
func shipPRs(t *testing.T, s *apptest.Scene, hub *ghtest.Server, se core.SessionState, projects ...string) map[string]gh.PR {
	t.Helper()
	out := map[string]gh.PR{}
	for _, name := range projects {
		branch := se.Branch
		for _, p := range se.Projects {
			if p.Name == name && p.Branch != "" {
				branch = p.Branch
			}
		}
		out[name] = hub.AddPR("acme/"+name, gh.PR{Title: "feat: " + name, Head: branch, Base: "main"})
	}
	s.Run("ship.refresh", nil)
	return out
}

// Merging the session's PRs doesn't move its ticket to done by itself: a ticket may need more PRs, or something done
// by hand. Once the last of the session's open PRs is merged, whoever merged it, Oriel asks; Not yet leaves the
// ticket where it is and isn't asked again on the next read, and Mark done moves it, through the tracker's Lua.
func TestTicketDoneAskedOnMerge(t *testing.T) {
	s, _, hub, first, _ := apptest.ShipScene(t)
	jira := loadJira(t, s)
	var repos []string
	for _, p := range first.Projects {
		repos = append(repos, p.Repo)
	}
	s.Run("session.start", registry.Args{"kind": "work", "prompt": "Queue depth alert", "ticket": "OPS-12", "provider": "fake", "repos": repos})
	st := s.UntilState("the OPS-12 session in front", func(st core.State) bool {
		se, ok := st.Session(st.Focus)
		return ok && se.Snapshot().Ticket == "OPS-12" && se.Snapshot().Branch != "" && len(se.Projects()) == 2
	})
	se, _ := st.Session(st.Focus)
	prs := shipPRs(t, s, hub, se.Snapshot(), "search-api", "web-dashboard")
	s.ShipSettle("both PRs in review", func() bool { return slices.Contains(jiraCalls(jira), "review OPS-12") })
	settled := s.Idle

	hub.Merge("acme/search-api", prs["search-api"].Number)
	s.Run("ship.refresh", nil)
	// Read merged, or already moved on from: a project whose PR merged starts its next PR, and has none until then.
	s.ShipSettle("the first PR read merged", func() bool {
		a, _ := s.Store().State().Session(se.ID())
		if slices.ContainsFunc(a.Snapshot().Past, func(p core.PastPR) bool {
			return p.Project == "search-api" && p.Number == prs["search-api"].Number && p.State == core.PRMerged
		}) {
			return true
		}
		ships, _ := services.ShipsOf(s.Registry())
		for _, p := range ships.For(a.Snapshot()) {
			if p.Project == "search-api" {
				return p.PR != nil && p.PR.Merged
			}
		}
		return false
	})
	settled()
	if strings.Contains(s.FullText(), "Mark OPS-12 done") {
		t.Fatal("asked while web-dashboard's PR is open")
	}

	hub.Merge("acme/web-dashboard", prs["web-dashboard"].Number)
	s.Run("ship.refresh", nil)
	asked := func() (core.Notification, bool) {
		for _, n := range s.Store().State().Notifications {
			if n.ID == "tickets.done.set:OPS-12" {
				return n, true
			}
		}
		return core.Notification{}, false
	}
	s.ShipSettle("the question", func() bool { _, ok := asked(); return ok })
	if n, _ := asked(); n.Title != "Mark OPS-12 done in Jira?" || n.Severity != core.SevQuestion || n.Session != se.ID() {
		t.Errorf("the question: %+v", n)
	}
	if slices.Contains(jiraCalls(jira), "done OPS-12") {
		t.Fatalf("moved to done without asking: %v", jiraCalls(jira))
	}
	openQuestion(s, "MARK OPS-12 DONE IN JIRA?")
	s.Until("its card", func() bool { return s.Has("MARK OPS-12 DONE IN JIRA?", "Mark done", "Not yet") })
	s.ClickOn("Not yet")
	settled()
	if n, _ := asked(); !n.Dismissed || slices.Contains(jiraCalls(jira), "done OPS-12") {
		t.Fatalf("Not yet: the question stays (%+v), or the ticket moved: %v", n, jiraCalls(jira))
	}
	s.Run("ship.refresh", nil)
	s.ShipSettle("a second read", func() bool { return true })
	settled()
	if n, _ := asked(); !n.Dismissed || n.Count != 1 {
		t.Errorf("asked again on the next read: %+v", n)
	}

	// Asked again (another merge, say), Mark done moves it, once.
	s.Run("tickets.done.ask", registry.Args{"ticket": "OPS-12", "session": string(se.ID())})
	s.Until("the question again", func() bool { n, _ := asked(); return !n.Dismissed && n.Count == 2 })
	s.Until("its card", func() bool { return strings.Contains(s.FullText(), "Mark done") })
	s.ClickOn("Mark done")
	s.Until("the notice", func() bool { return strings.Contains(s.FullText(), "OPS-12 moved to Done in Jira") })
	if c := jiraCalls(jira); calledTimes(c, "done OPS-12") != 1 {
		t.Errorf("done %d times: %v", calledTimes(c, "done OPS-12"), c)
	}
}

// Work left uncommitted when the session's last PR merges is more for the ticket, so Oriel doesn't ask to mark it
// done; it asks once that work's own PR merges.
func TestTicketDoneNotAskedWithWorkUncommitted(t *testing.T) {
	s, _, hub, first, _ := apptest.ShipScene(t)
	loadJira(t, s)
	var repos []string
	for _, p := range first.Projects {
		repos = append(repos, p.Repo)
	}
	s.Run("session.start", registry.Args{"kind": "work", "prompt": "Queue depth alert", "ticket": "OPS-12", "provider": "fake", "repos": repos})
	st := s.UntilState("the OPS-12 session in front", func(st core.State) bool {
		se, ok := st.Session(st.Focus)
		return ok && se.Snapshot().Ticket == "OPS-12" && se.Snapshot().Branch != "" && len(se.Projects()) == 2
	})
	se, _ := st.Session(st.Focus)
	id := se.ID()
	project := func(name string) core.Project {
		a, _ := s.Store().State().Session(id)
		for _, p := range a.Snapshot().Projects {
			if p.Name == name {
				return p
			}
		}
		t.Fatalf("no project %s", name)
		return core.Project{}
	}
	asked := func() bool {
		for _, n := range s.Store().State().Notifications {
			if n.ID == "tickets.done.set:OPS-12" {
				return true
			}
		}
		return false
	}
	prs := shipPRs(t, s, hub, se.Snapshot(), "search-api", "web-dashboard")
	dash := project("web-dashboard")
	if err := os.WriteFile(filepath.Join(dash.Dir, "LATER.md"), []byte("the rest\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.Run("ship.refresh", nil)
	s.ShipSettle("both PRs open, and the uncommitted file read", func() bool {
		ships, _ := services.ShipsOf(s.Registry())
		a, _ := s.Store().State().Session(id)
		open := 0
		for _, p := range ships.For(a.Snapshot()) {
			if p.PR.Open() {
				open++
			}
		}
		return open == 2 && prui.Uncommitted(ships.For(a.Snapshot())) == 1
	})

	hub.Merge("acme/search-api", prs["search-api"].Number)
	hub.Merge("acme/web-dashboard", prs["web-dashboard"].Number)
	s.Run("ship.refresh", nil)
	s.ShipSettle("both projects moved on to their next PRs", func() bool {
		a, _ := s.Store().State().Session(id)
		ships, _ := services.ShipsOf(s.Registry())
		return len(a.Snapshot().Past) == 2 && len(ships.For(a.Snapshot())) == 2 && !slices.ContainsFunc(ships.For(a.Snapshot()), func(p services.ProjectShip) bool { return p.PR != nil })
	})
	s.Idle()
	if asked() {
		t.Fatal("asked to mark OPS-12 done with LATER.md uncommitted")
	}

	dash = project("web-dashboard")
	git := gitx.Repo{Dir: dash.Dir}
	if _, err := git.Run(context.Background(), "add", "LATER.md"); err != nil {
		t.Fatal(err)
	}
	if _, err := git.Run(context.Background(), "commit", "-q", "-m", "docs: the rest"); err != nil {
		t.Fatal(err)
	}
	a, _ := s.Store().State().Session(id)
	rest := shipPRs(t, s, hub, a.Snapshot(), "web-dashboard")
	s.ShipSettle("the rest's PR read", func() bool {
		ships, _ := services.ShipsOf(s.Registry())
		a, _ := s.Store().State().Session(id)
		for _, p := range ships.For(a.Snapshot()) {
			if p.Project == "web-dashboard" {
				return p.PR != nil && p.PR.Number == rest["web-dashboard"].Number && len(p.Files) == 0
			}
		}
		return false
	})
	hub.Merge("acme/web-dashboard", rest["web-dashboard"].Number)
	s.Run("ship.refresh", nil)
	s.ShipSettle("asked once the rest is merged", asked)
}

// Linear's done on merge is the same question, and Mark done the tracker's move, through its Lua and process: the
// ticket goes to its team's completed state.
func TestLinearDoneOnMerge(t *testing.T) {
	l := lineartest.New(t)
	change, secrets := linearConfig(t, l)
	if err := secrets.SetSecret("LINEAR_TOKEN", lineartest.Key); err != nil {
		t.Fatal(err)
	}
	s, _, hub, se, _ := apptest.ShipSceneWith(t, func(s *apptest.Scene) { loadLinear(t, s) }, change)
	s.Until("the session's start moved", func() bool { return strings.Contains(s.FullText(), "ENG-2231 moved to In Progress in Linear") })
	prs := shipPRs(t, s, hub, se, "search-api")
	s.ShipSettle("the PR in review", func() bool { return strings.Contains(s.FullText(), "ENG-2231 moved to In Review in Linear") })
	hub.Merge("acme/search-api", prs["search-api"].Number)
	s.Run("ship.refresh", nil)
	s.ShipSettle("the question in the queue", func() bool { return s.Find("1 needs you") != nil || s.Find("2 need you") != nil })
	openQuestion(s, "MARK ENG-2231 DONE IN LINEAR?")
	s.ShipSettle("the question", func() bool { return s.Has("MARK ENG-2231 DONE IN LINEAR?", "Mark done") })
	s.ClickOn("Mark done")
	s.ShipSettle("the ticket done", func() bool {
		for _, m := range l.Mutations() {
			in, _ := m.Vars["input"].(map[string]any)
			if m.Op == "issueUpdate" && m.Vars["id"] == "a3f9e2c1-0d44-4b7e-8f61-2c5d9b7e2231" && in["stateId"] == "6c1b3a8e-2d6f-4f0a-9a51-0b3f6f0f1a05" {
				return true
			}
		}
		return false
	})
	s.Until("the notice", func() bool { return strings.Contains(s.FullText(), "ENG-2231 moved to Done in Linear") })
}

func calledTimes(list []string, s string) int {
	n := 0
	for _, x := range list {
		if x == s {
			n++
		}
	}
	return n
}

// The selected ticket: "Plan" opens the launcher with the ticket's card, and Start gives the agent its
// context; a ticket with a session shows "Continue · <name>" in place of Plan, which brings that session to the front.
func TestTicketsPagePlanAndContinue(t *testing.T) {
	s, lw, _, _ := ticketScene(t)
	s.Run("tickets.open", registry.Args{"tracker": "linear"})
	s.Until("the tickets", func() bool { return strings.Contains(s.Text(), "ENG-2231") })
	s.ClickText("Search API returns stale results after a reindex")
	s.Click(apptest.Centre(s.Within("Linear tickets", "Plan").Bounds), 0)
	s.Frame()
	s.Until("the card", func() bool { return strings.Contains(s.Text(), "linked PR #4398") })
	s.WantFrame("NEW SESSION", "from ticket", "ENG-2231", "Start Plan")
	s.Run("session.launch", nil)
	sent := lw.Fake.WaitStarted(t).WaitSent(t)
	if !strings.Contains(sent.Text, "Linear ticket ENG-2231: Search API returns stale results after a reindex") {
		t.Errorf("the agent wasn't given the ticket:\n%s", sent.Text)
	}
	st := s.UntilState("the session in front", func(st core.State) bool {
		se, ok := st.Session(st.Focus)
		return ok && se.Snapshot().Ticket == "ENG-2231"
	})
	se, _ := st.Session(st.Focus)
	other := startTicketSession(t, s, lw, "Something else.", "")

	sessions := len(s.Store().State().Sessions)
	s.Run("tickets.open", registry.Args{"tracker": "linear"})
	label := "Continue · " + se.Name()
	s.Until("Continue", func() bool { return strings.Contains(s.Text(), label) })
	s.ClickText("Search API returns stale results after a reindex")
	s.Click(apptest.Centre(s.Within("Linear tickets", label).Bounds), 0)
	s.Frame()
	s.UntilState("the ticket's session in front", func(st core.State) bool { return st.Focus == se.ID() && st.Focus != other.ID })
	if n := len(s.Store().State().Sessions); n != sessions {
		t.Errorf("%d sessions, %d before", n, sessions)
	}
	if s.Shown("tickets") {
		t.Error("the page stayed open over the session")
	}
}

// Tickets is a section of Home: tickets.open brings Home to the front on it, and it never covers the title bar.
func TestTicketsIsAHomeSection(t *testing.T) {
	s, _, _, _ := ticketScene(t)
	s.Run("tickets.open", nil)
	s.Until("the section", func() bool { return strings.Contains(s.Text(), "OPS-7") })
	if n := s.FindRole(render.RoleTab, "Home"); n == nil || !n.Selected {
		t.Error("Home's tab isn't in front with Tickets showing")
	}
	if n := s.FindRole(render.RoleListItem, "Tickets"); n == nil || !n.Selected {
		t.Error("Tickets isn't the section chosen in Home's column")
	}
	s.Run("home.open", registry.Args{"section": "now"})
	s.Frame()
	if s.Shown("tickets") || s.Find("Tickets section") != nil {
		t.Error("another section left Tickets showing")
	}
}

// Opening the tickets page: with no tracker the page is "Tickets", every tracker's beside each other in one order; with
// one it's that tracker's alone. The filter matches key, title and project.
func TestTicketsPageEveryTracker(t *testing.T) {
	s, _, _, _ := ticketScene(t)
	s.Run("tickets.open", nil)
	s.Until("both trackers' tickets", func() bool {
		text := s.Text()
		return strings.Contains(text, "OPS-12") && strings.Contains(text, "ENG-2219")
	})
	text := strings.ReplaceAll(s.Text(), "\n", " ")
	if !strings.Contains(text, "TICKETS") || strings.Contains(text, "LINEAR TICKETS") || !strings.Contains(text, "6 assigned") {
		t.Errorf("the page's head:\n%s", text)
	}
	order := []string{"OPS-7", "ENG-2231", "ENG-2240", "ENG-2219", "OPS-12", "ENG-2252"}
	at := -1
	for _, want := range order {
		i := strings.Index(text, want)
		if i < at {
			t.Errorf("%q isn't in order:\n%s", want, text)
		}
		at = i
	}
	s.Press("/")
	for _, r := range "platform" {
		s.Type(string(r))
	}
	text = s.Text()
	if !strings.Contains(text, "OPS-7") || !strings.Contains(text, "OPS-12") || strings.Contains(text, "ENG-2231") {
		t.Errorf("filtered by project:\n%s", text)
	}
	s.Type("Esc")
	s.Run("tickets.open", registry.Args{"tracker": "jira"})
	s.Frame()
	text = s.Text()
	if !strings.Contains(text, "JIRA TICKETS") || strings.Contains(text, "ENG-2231") || !strings.Contains(text, "OPS-7") {
		t.Errorf("Jira's alone:\n%s", text)
	}
}

// openQuestion opens the queue and selects its items in turn until the one whose card says kicker is open.
func openQuestion(s *apptest.Scene, kicker string) {
	s.T.Helper()
	s.Run("needs.open", nil)
	s.Frame()
	for range 6 {
		s.Run("needs.select.next", nil)
		s.Frame()
		if s.Has(kicker) {
			return
		}
	}
	s.T.Fatalf("no %q in the queue:\n%s", kicker, s.FullText())
}
