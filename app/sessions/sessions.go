package sessions

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/liamg/oriel/internal/pathx"

	"github.com/liamg/oriel/registry/services"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/sessionkit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host/hostapi"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/ui/layout"
)

// Sessions is the app's side of the session host (docs/architecture.md): it follows the session in front with the
// window, and answers what the host asks of the app: the tools plugins offer agents, and the Permission hooks.
// Commands drive it, so Lua and keys reach it the same way.
type Sessions struct {
	kit.Disposer
	ConfigDir string
	h         plugin.Host
	ctx       context.Context
	cancel    context.CancelFunc
	starts    atomic.Int64 // session.start's runs, naming each one's slow work
	// startingWork are the sessions Start work is under way for, on the loop: their worktrees' move lands on the work.
	startingWork map[core.SessionID]bool
}

// openedKey keeps the directory a session's kind's opening commands last ran on: they run again only on another.
const openedKey = "session.opened"

func (x *Sessions) Manifest() plugin.Manifest { return plugin.Manifest{ID: "sessions"} }

func (x *Sessions) Activate(_ context.Context, h plugin.Host) error {
	x.h, x.startingWork = h, map[core.SessionID]bool{}
	ctx, cancel := context.WithCancel(context.Background())
	x.ctx, x.cancel = ctx, cancel
	x.contributeKinds(h)
	x.connect(h)
	landAtLaunch(h)
	x.Add(keepATabInFront(h))
	x.Add(h.Option(registry.OptionSpec{Name: autoNameOption, Type: registry.Bool, Default: true, Scopes: registry.ScopeUser,
		Help: "Name a session started from a request, and the request, with a small model (Claude's Haiku). Off, the name is the request's first words."}))
	x.Add(h.Option(registry.OptionSpec{Name: restartOption, Type: registry.Bool, Default: true, Scopes: registry.ScopeUser,
		Help: "Start an open session's agent again, on its conversation, when it exits on its own. One that exits 3 times in 2 minutes stays stopped."}))
	x.Add(h.Options().Watch(restartOption, x.sendRestart))
	x.sendRestart()
	x.Add(h.DeclareEvent(registry.EventInfo{Name: "Permission", Fired: true, Payload: registry.PermissionEvent{},
		Doc: "An agent, the egress proxy or the gateway wants something; a Decide hook answers allow or deny before the user is asked."}))
	if _, err := sessionkit.SessionCalls(h); err == nil {
		x.Add(h.Contribute(registry.Explainer{Name: "agent", Order: 10, Explain: x.explain, Label: x.explainer, Byline: x.explainerByline}))
		x.Add(h.Contribute(registry.Forker{Name: "agent", Order: 10, Fork: x.fork, Label: x.forker}))
	}
	x.Add(h.DeclareEvent(registry.EventInfo{Name: "AgentTurnEnd", Fired: true, Payload: kit.AgentTurnEnd{},
		Doc: "A session's agent finished a turn."}))
	x.Add(registry.On(h, registry.Hook{Kind: registry.Rewrite, Label: "files outside the session open read-only"},
		func(_ registry.Ctx, ev *kit.BufRead) (registry.Verdict, error) {
			if why := x.readOnly(ev.File); why != "" {
				ev.ReadOnly = why
				return registry.Verdict{Rewrote: true}, nil
			}
			return registry.Verdict{}, nil
		}))
	x.Add(h.DeclareEvent(registry.EventInfo{Name: "SessionStart", Fired: true, Payload: sessionkit.SessionStart{},
		Doc: "A session just started; the subject is its id. { session, kind, ticket, prompt }"}))
	x.Add(h.DeclareEvent(registry.EventInfo{Name: "CommentSend", Fired: true, Payload: kit.CommentSend{},
		Doc: "A comment about to go to an agent; a rewrite changes it, a veto stops it. { session, thread, file, line, body, urgent, btw }"}))
	working := map[core.SessionID]bool{}
	var signedOut []core.Login
	x.Add(h.Subscribe(core.Filter{}, func(ev core.Event) {
		switch ev := ev.(type) {
		case core.MachineChanged:
			was := signedOut
			signedOut = ev.Machine.SignedOut
			if !slices.EqualFunc(was, signedOut, core.Login.Same) {
				h.Do(func() { x.loginNotices(ev.Machine.SignedOut, was) })
			}
		case core.SessionFocused:
			if ev.ID != "" {
				h.Do(func() { x.follow(ev.ID) })
			}
		case core.HomeFocused:
			if !ev.Home { // back on the session: laid out as its kind lays it out, if it hasn't been
				h.Do(func() {
					if id := x.focused(); id != "" {
						kit.RunCalls(h, []kit.Call{{Command: "session.layout.apply", Args: registry.Args{"id": string(id)}}})
					}
				})
			}
		case core.ProjectsChanged:
			if ev.ID == x.focused() {
				h.Do(func() { x.landOnWork(ev.ID); x.follow(ev.ID) }) // its worktrees moved: Start work
			}
		case core.AgentChanged:
			was := working[ev.ID]
			working[ev.ID] = ev.Agent.Working
			if was && !ev.Agent.Working {
				h.Do(func() {
					h.Fire(context.Background(), "AgentTurnEnd", string(ev.ID), kit.AgentTurnEnd{Session: string(ev.ID)})
				})
			}
		}
	}))
	x.Add(h.Picker(x.addSource(h)))
	for _, c := range x.commands() {
		x.Add(h.Command(c))
	}
	return nil
}

// follow moves the window onto session id, if it's still the one in front: a move asked for before another session
// came to the front, run after that one's, would take the window away from it.
func (x *Sessions) follow(id core.SessionID) {
	if x.focused() == id {
		kit.FollowSession(x.h, id)
	}
}

func (x *Sessions) commands() []registry.Command {
	h := x.h
	has := func(registry.Args) bool { _, err := sessionkit.SessionCalls(x.h); return err == nil }
	focused := func(registry.Args) bool { return has(nil) && x.focused() != "" }
	named := func(a registry.Args) bool { return has(nil) && (a.String("id") != "" || x.focused() != "") } // {id}, or the one in front
	planning := func(registry.Args) bool {
		se, ok := x.h.Session(x.focused())
		return ok && has(nil) && se.Snapshot().Planning()
	}
	return []registry.Command{
		{ID: "session.start", Grant: string(plugin.CapSessionControl), Title: "Start a session: {kind}, {prompt}, {repos}, {provider}, {model}, {effort}, {sandbox}…; {background} opens its tab behind the one in front; {then} is a list of {command, args} run once the window is on it",
			Available: has, Args: sessionkit.StartArgs(registry.BoolArg("background"), registry.ListArg("then")), Run: x.startCommand},
		{ID: "session.layout.apply", Grant: string(plugin.CapSessionControl), Title: "Lay session {id} out as its kind does (SessionKind.LayoutFor) its first time in front, however it got there, when the window shows nothing in its main area",
			Args: []registry.Arg{registry.StringArg("id")}, Run: x.applyLayout},
		{ID: "session.open", Grant: string(plugin.CapSessionControl), Title: "Bring a session to the front: {id}, resuming it if it's stopped or archived; {then} is a list of {command, args} run once the window is on it",
			Available: has, Args: []registry.Arg{registry.StringArg("id"), registry.AnyArg("then")}, Run: func(ctx registry.Ctx, a registry.Args) error {
				then, err := kit.CallsOf(a["then"])
				if err != nil {
					return err
				}
				return x.open(ctx, core.SessionID(a.String("id")), then)
			}},
		{ID: "session.dir.open", Grant: string(plugin.CapSessionControl), Title: "Bring the direct session on {dir} to the front: its own, with no agent, started if it hasn't one", Available: has,
			Args: []registry.Arg{registry.StringArg("dir")}, Run: func(ctx registry.Ctx, a registry.Args) error { return x.openDirect(ctx, a.String("dir")) }},
		{ID: "session.resume", Grant: string(plugin.CapSessionControl), Title: "Resume a session: pick one", Available: has,
			Args: registry.NoArgs, Run: func(ctx registry.Ctx, _ registry.Args) error {
				return h.Run(ctx, "picker.open", registry.Args{"source": "sessions"})
			}},
		{ID: "session.stop", Grant: string(plugin.CapSessionControl), Title: "Stop the agent of {id}, or the session in front", Available: named,
			Args: []registry.Arg{registry.StringArg("id")}, Run: x.slowSession("session.stop", "Stopping", func(ctx context.Context, w hostapi.SessionCalls, id core.SessionID) error { return w.Stop(ctx, id) })},
		{ID: "session.archive", Grant: string(plugin.CapSessionControl), Title: "Archive {id}, or the session in front: its worktrees go, its threads and transcript stay", Available: named,
			Args: []registry.Arg{registry.StringArg("id")}, Run: x.slowSession("session.archive", "Archiving", func(ctx context.Context, w hostapi.SessionCalls, id core.SessionID) error { return w.Archive(ctx, id) })},
		{ID: "session.work.start", Grant: string(plugin.CapSessionControl), Title: "Start work on this plan: worktrees, then the agent implements it; {clear}, {fresh}, {branches}, {sandbox}, {network}, {model}, {effort}",
			Available: planning,
			Args:      []registry.Arg{registry.AnyArg("branches"), registry.AnyArg("clear"), registry.StringArg("effort"), registry.AnyArg("fresh"), registry.StringArg("id"), registry.StringArg("model"), registry.StringArg("network"), registry.AnyArg("sandbox")},
			Run: func(ctx registry.Ctx, a registry.Args) error {
				return x.slowSession("session.work.start", "Starting work on", func(ctx context.Context, w hostapi.SessionCalls, id core.SessionID) error {
					h.Do(func() { x.startingWork[id] = true })
					err := w.StartWork(ctx, startWorkReq(id, a))
					if err != nil {
						h.Do(func() { delete(x.startingWork, id) })
					}
					return err
				})(ctx, a)
			}},
		{ID: "session.model.set", Grant: string(plugin.CapSessionControl), Title: "Switch the agent of {id}, or the session in front, to {model} at {effort}, its conversation kept; only while it's idle",
			Available: named,
			Args:      []registry.Arg{registry.StringArg("effort"), registry.StringArg("id"), registry.StringArg("model")},
			Run: func(ctx registry.Ctx, a registry.Args) error {
				return x.slowSession("session.model.set", "Switching the agent of", func(ctx context.Context, w hostapi.SessionCalls, id core.SessionID) error {
					return w.Configure(ctx, hostapi.ConfigureReq{Session: id, Model: a.String("model"), Effort: a.String("effort")})
				})(ctx, a)
			}},
		{ID: "session.interrupt", Grant: string(plugin.CapSessionControl), Title: "Interrupt the agent's turn: {id}'s, or the session in front's", Available: named,
			Args: []registry.Arg{registry.StringArg("id")}, Run: x.onSession(func(_ context.Context, w hostapi.SessionCalls, id core.SessionID) error { return w.Interrupt(id) })},
		{ID: "session.rename", Grant: string(plugin.CapSessionControl), Title: "Rename {id}, or the session in front: {name}", Available: named,
			Args: []registry.Arg{registry.StringArg("id"), registry.StringArg("name")}, Run: func(ctx registry.Ctx, a registry.Args) error {
				return x.onSession(func(_ context.Context, w hostapi.SessionCalls, id core.SessionID) error {
					return w.Rename(hostapi.SessionRenameReq{Session: id, Name: a.String("name")})
				})(ctx, a)
			}},
		{ID: "session.repo.add", Grant: string(plugin.CapSessionControl), Title: "Add a repo to the session in front: {repo}, by name or path", Available: focused,
			Args: []registry.Arg{registry.StringArg("id"), registry.StringArg("repo")}, Run: func(ctx registry.Ctx, a registry.Args) error {
				return x.slowSession("session.repo.add", "Adding "+a.String("repo")+" to", func(ctx context.Context, w hostapi.SessionCalls, id core.SessionID) error {
					return w.AddRepo(ctx, hostapi.AddRepoReq{Session: id, Repo: core.RepoID(a.String("repo"))})
				})(ctx, a)
			}},
		{ID: "project.add", Grant: string(plugin.CapSessionControl), Title: "Add a project to the session in front: pick a registered repo, or type a checkout's path",
			When: core.AddProjects, Available: focused,
			Args: registry.NoArgs, Run: func(ctx registry.Ctx, _ registry.Args) error {
				return h.Run(ctx, "picker.open", registry.Args{"source": "projects.add"})
			}},
	}
}

func (x *Sessions) Deactivate(ctx context.Context) error {
	if x.cancel != nil {
		x.cancel()
	}
	return x.Disposer.Deactivate(ctx)
}

// loginNotices tell of logins that have stopped working, and the fix, and take back the notices of those that
// work again.
func (x *Sessions) loginNotices(signedOut, was []core.Login) {
	const source = "login"
	if len(signedOut) == 0 {
		for _, n := range x.h.State().Notifications {
			if n.ID == "agent.login.start" && strings.HasPrefix(n.Source, source) && !n.Dismissed {
				_ = x.h.Apply(core.Dismissal(n))
			}
		}
		return
	}
	for _, l := range signedOut {
		if slices.ContainsFunc(was, l.Same) {
			continue
		}
		n := core.Notice{ID: "agent.login.start", Severity: core.SevError, Source: source + ":" + l.Provider, Title: "Signed out",
			Text: services.ProviderTitle(x.h, l.Provider) + " needs you to log in: " + l.Detail + "."}
		switch {
		case l.Browser:
			n.Text += " Log in opens its sign-in in your browser."
			n.Actions = []core.Action{{Title: "Log in", Command: "agent.login.start", Args: map[string]any{"provider": l.Provider}}}
		case l.Terminal != "":
			n.Text += " Log in opens its terminal with " + l.Terminal + " typed."
			n.Actions = []core.Action{{Title: "Log in", Command: "agent.login.start", Args: map[string]any{"provider": l.Provider}}}
		case len(l.HostCommand) > 0:
			n.Text += " Log in runs " + strings.Join(l.HostCommand, " ") + " on this machine; the sandboxes use its sign-in."
			n.Actions = []core.Action{{Title: "Log in on this machine", Command: "agent.login.start", Args: map[string]any{"provider": l.Provider}}}
		case l.Shell != "":
			n.Text += " Run " + l.Shell + " in a terminal."
		}
		x.h.Notify(n)
	}
}

// host is the session host, or why there's none.
func (x *Sessions) host() (hostapi.SessionCalls, error) {
	w, err := sessionkit.SessionCalls(x.h)
	if err != nil {
		return nil, errors.New("there are no sessions in this window")
	}
	return w, nil
}

func (x *Sessions) focused() core.SessionID { return x.h.State().Focus }

// onSession runs fn on the session {id}, or the one in front.
func (x *Sessions) onSession(fn func(context.Context, hostapi.SessionCalls, core.SessionID) error) func(registry.Ctx, registry.Args) error {
	return func(ctx registry.Ctx, a registry.Args) error {
		id := core.SessionID(a.String("id"))
		if id == "" {
			id = x.focused()
		}
		if id == "" {
			return errors.New("no session is in front")
		}
		w, err := x.host()
		if err != nil {
			return err
		}
		return fn(ctx, w, id)
	}
}

// slowSession is onSession for host work that runs off the loop (plugin.RunSlow): doing, then the session, says what
// it is.
func (x *Sessions) slowSession(command, doing string, fn func(context.Context, hostapi.SessionCalls, core.SessionID) error) func(registry.Ctx, registry.Args) error {
	return x.onSession(func(ctx context.Context, w hostapi.SessionCalls, id core.SessionID) error {
		return plugin.RunSlow(ctx, x.h, plugin.Slow{ID: command + "." + string(id), Doing: doing + " " + x.label(id)},
			func(ctx context.Context) (struct{}, error) { return struct{}{}, fn(ctx, w, id) }, nil)
	})
}

// landOnWork opens, once the window is on session id's worktrees, what Start work hands over: the Requests panel and
// the plan's request, which the agent was just told to build it in. Only a move Start work made lands there.
func (x *Sessions) landOnWork(id core.SessionID) {
	if !x.startingWork[id] {
		return
	}
	delete(x.startingWork, id)
	calls := []kit.Call{{Command: "view.open", Args: kit.SidebarArgs("view.open",
		registry.Args{"id": kit.RequestsView, "place": "dock", "edge": "left", "title": "Requests"})}}
	if se, ok := x.h.Session(id); ok {
		if t := se.Snapshot().PlanThread(); t != "" {
			calls = append(calls, kit.Call{Command: "request.open", Args: registry.Args{"thread": string(t)}})
		}
	}
	kit.After(x.h, id, calls)
}

// label is how session id is named to the user.
func (x *Sessions) label(id core.SessionID) string {
	if se, ok := x.h.Session(id); ok {
		return kit.Label(se.Snapshot())
	}
	return string(id)
}

// addNewRepo is the sidebar picker's last item: the Add repo dialog, the repo it adds then added to the session.
const addNewRepo = "\x00repos.new"

// addSource is the picker + in the sidebar opens: the registered repos the session hasn't got, and the
// path typed. Choosing one adds it with session.repo.add, then opens it.
func (x *Sessions) addSource(h plugin.Host) uireg.PickerSource {
	return uireg.PickerSource{ID: "projects.add", Title: "Add a project", PickerOnly: true, Unlisted: true, Live: true, Source: "builtin:sessions",
		Items: func(_ registry.Ctx, query string) []uireg.PickerItem {
			se, ok := x.h.Session(x.focused())
			if !ok {
				return nil
			}
			var out []uireg.PickerItem
			if q := strings.TrimSpace(query); q != "" && (strings.ContainsRune(q, filepath.Separator) || strings.HasPrefix(q, "~")) {
				out = append(out, uireg.PickerItem{ID: q, Label: "Add " + q, Detail: "a checkout's path", Icon: "+"})
			}
			has := func(r core.Repo) bool {
				return slices.ContainsFunc(se.Projects(), func(p core.Project) bool {
					return p.Repo == r.Path || p.Dir == r.Path || p.Name == string(r.ID)
				})
			}
			for _, r := range x.h.State().Repos {
				if has(r) || !strings.Contains(strings.ToLower(string(r.ID)+" "+r.Path), strings.ToLower(strings.TrimSpace(query))) {
					continue
				}
				out = append(out, uireg.PickerItem{ID: string(r.ID), Label: string(r.ID), Detail: kit.TildePath(r.Path)})
			}
			return append(out, uireg.PickerItem{ID: addNewRepo, Label: "Add a new repo…", Detail: "a checkout, or a clone", Icon: "+"})
		},
		Run: func(ctx registry.Ctx, it uireg.PickerItem) error {
			id := x.focused()
			se, ok := x.h.Session(id)
			if !ok {
				return errors.New("no session is in front")
			}
			if it.ID == addNewRepo {
				return h.Run(ctx, "repos.new", registry.Args{"then": kit.Then(kit.Call{Command: "session.repo.add"})})
			}
			before := se.Projects()
			repo := it.ID
			if strings.HasPrefix(repo, "~") {
				if home, err := os.UserHomeDir(); err == nil {
					repo = filepath.Join(home, repo[1:])
				}
			}
			x.addProject(id, repo, before)
			return nil
		}}
}

// addProject adds repo to session id off the loop, a notice up while it works, and opens the project once the host's
// events bring it.
func (x *Sessions) addProject(id core.SessionID, repo string, before []core.Project) {
	h := x.h
	const notice = "projects.add"
	h.Notify(core.Notice{ID: notice, Severity: core.SevInfo, Source: "sessions", Title: "Add a project", Text: "Adding " + repo + " to the session"})
	added := func() (string, bool) {
		se, ok := x.h.Session(id)
		if !ok {
			return "", false
		}
		for _, p := range se.Projects() {
			if !slices.ContainsFunc(before, func(b core.Project) bool { return b.Name == p.Name }) {
				return p.Name, true
			}
		}
		return "", false
	}
	plugin.Go(h, "sessions: add "+repo, func() {
		arrived := make(chan struct{}, 1)
		stop := h.Subscribe(core.Filter{Session: id}, func(core.Event) {
			select {
			case arrived <- struct{}{}:
			default:
			}
		})
		defer stop.Dispose()
		err := plugin.Await(x.ctx, func(ctx registry.Ctx) error {
			return h.Run(ctx, "session.repo.add", registry.Args{"id": string(id), "repo": repo})
		})
		name, ok := added()
		timeout := make(chan struct{})
		wait := h.Clock().AfterFunc(30*time.Second, func() { close(timeout) })
		defer wait.Stop()
		for ; err == nil && !ok; name, ok = added() {
			select {
			case <-arrived:
			case <-timeout:
				err = fmt.Errorf("%s was added, but its project never arrived", repo)
			}
		}
		h.Do(func() {
			h.Dismiss(notice)
			if err == nil {
				err = h.Run(context.Background(), "project.open", registry.Args{"project": name})
			}
			if err != nil {
				kit.NotifyError(h, notice, err, false)
			}
		})
		h.Redraw()
	})
}

// autoNameOption has a small model name the sessions started from a request.
const autoNameOption = "sessions.auto_name"

// restartOption starts an agent that exits on its own again.
const restartOption = "sessions.restart_on_exit"

func (x *Sessions) sendRestart() {
	w, err := sessionkit.SessionCalls(x.h)
	if err != nil {
		return
	}
	on, set := registry.Option[bool](x.h.Options(), restartOption, registry.At{})
	w.SetRestartOnExit(on || !set) // on unless it's set false
}

// start starts a session and brings it to the front, unless {background}.
func (x *Sessions) start(ctx context.Context, a registry.Args) (core.SessionID, error) {
	then, err := kit.CallsOf(a["then"])
	if err != nil {
		return "", err
	}
	id, err := x.launch(ctx, a)
	if err != nil {
		return "", err
	}
	return id, x.front(id, a.Bool("background"), then)
}

// startCommand is session.start: the kind's Prepare and the host's start (a PR's lookup and checkout, worktrees)
// off the loop, then the session to the front.
// applyLayout lays session {id} out as its kind does, its first time in front with nothing in the main area.
func (x *Sessions) applyLayout(ctx registry.Ctx, a registry.Args) error {
	se, ok := x.h.Session(core.SessionID(a.String("id")))
	if !ok || len(x.h.Layout().Shown()) > 0 || services.HomeShowing(x.h) != "" {
		return nil // Home is what the window shows: it waits until the session is
	}
	dir := kit.SessionDir(se.Snapshot())
	if w, ok := kit.WindowOf(x.h); ok {
		dir = w.Dir()
	}
	if dir == "" {
		return nil // no directory to lay out yet: the window isn't on the session's workspace
	}
	var last string
	if b, opened := x.h.Kept(se.ID(), openedKey); opened && json.Unmarshal(b, &last) == nil && last == dir {
		return nil
	}
	if err := x.h.Keep(se.ID(), openedKey, dir); err != nil {
		return err
	}
	k, ok := registry.KindOf(x.h, se.Snapshot().Kind)
	if !ok {
		return nil
	}
	// What lands in the main area takes the focus, whatever opened after it, unless you'd put it on a view of
	// your own already.
	var l core.KindLayout
	registry.IgnorePanic(func() { l = k.LayoutFor(se.Snapshot()) })
	root := x.h.Layout()
	yours := root.Focus
	var errs []error
	var landing *layout.ViewRef
	for i, o := range l.Calls() {
		if i == len(l.Main) {
			landing = root.Focus
		}
		if o.Command == "view.open" && x.opened(fmt.Sprint(o.Args["id"])) {
			continue // opened already, by you: it stays as you have it
		}
		errs = append(errs, x.h.Run(ctx, o.Command, o.Args))
	}
	for _, v := range []*layout.ViewRef{yours, landing} {
		if v != nil && root.Find(*v) != nil {
			f := *v
			root.Focus = &f
			break
		}
	}
	return errors.Join(errs...)
}

// opened says view id is in the window's layout already.
func (x *Sessions) opened(id string) bool {
	return slices.ContainsFunc(x.h.Layout().All(), func(v layout.ViewRef) bool { return v.ID == id })
}

func (x *Sessions) startCommand(ctx registry.Ctx, a registry.Args) error {
	then, err := kit.CallsOf(a["then"])
	if err != nil {
		return err
	}
	if _, err := x.host(); err != nil {
		return err
	}
	n := x.starts.Add(1)
	return plugin.RunSlow(ctx, x.h, plugin.Slow{ID: fmt.Sprintf("session.start.%d", n), Doing: "Starting " + startName(a)},
		func(ctx context.Context) (core.SessionID, error) { return x.launch(ctx, a) },
		func(_ registry.Ctx, id core.SessionID) error { return x.front(id, a.Bool("background"), then) })
}

// startName is how session.start's a names the session to the user, before it has an id.
func startName(a registry.Args) string {
	if d := a.String("dir"); d != "" && a.String("name") == "" {
		return kit.TildePath(d)
	}
	return cmp.Or(a.String("name"), "a session")
}

// launch prepares and starts a session from a, and fires SessionStart on the loop.
func (x *Sessions) launch(ctx context.Context, a registry.Args) (core.SessionID, error) {
	spec := sessionkit.SpecFrom(a)
	if on, _ := registry.Option[bool](x.h.Options(), autoNameOption, registry.At{}); on && spec.Name == "" {
		spec.AutoName = true
	}
	w, err := x.host()
	if err != nil {
		return "", err
	}
	if k, ok := registry.KindOf(x.h, spec.Kind); ok {
		if err := registry.RecoverAsError(func() error { return k.Prepare(ctx, &spec) }); err != nil {
			return "", err
		}
	}
	id, err := w.Start(ctx, spec)
	if err != nil {
		return "", err
	}
	if spec.Provider != "" {
		_ = x.h.Apply(core.AgentPicked{LastAgent: core.LastAgent{Provider: spec.Provider, Model: spec.Model}})
	}
	ev := sessionkit.SessionStart{Session: string(id), Kind: string(spec.Kind), Ticket: spec.Ticket, Prompt: spec.Prompt}
	x.h.Do(func() { x.h.Fire(context.Background(), "SessionStart", string(id), &ev) })
	return id, nil
}

// front brings a started session to the front, or in the background opens its tab behind the one in front, and
// runs then once the window is on it.
func (x *Sessions) front(id core.SessionID, background bool, then []kit.Call) error {
	if background {
		return x.h.Apply(core.TabOpened{ID: id})
	}
	return kit.FrontSession(x.h, id, then)
}

// open brings a session to the front, resuming it if it's stopped, and runs then once the window is on it: after it
// opens again on the session's directory, if it does.
func (x *Sessions) open(ctx context.Context, id core.SessionID, then []kit.Call) error {
	se, ok := x.h.Session(id)
	if !ok {
		return core.NoSession(id)
	}
	front := func() error { return kit.FrontSession(x.h, id, then) }
	if st := se.Snapshot(); st.Archived || (st.Agent.Provider != "" && !st.Agent.Running) {
		w, err := x.host()
		if err != nil {
			return err
		}
		return plugin.RunSlow(ctx, x.h, plugin.Slow{ID: "session.open." + string(id), Doing: "Resuming " + kit.Label(st)},
			func(ctx context.Context) (struct{}, error) { return struct{}{}, w.Resume(ctx, id) },
			func(registry.Ctx, struct{}) error { return front() })
	}
	return front()
}

// openDirect brings dir's direct session with no agent to the front, starting one if it hasn't one.
func (x *Sessions) openDirect(ctx registry.Ctx, dir string) error {
	for _, se := range x.h.State().Sessions {
		if se.InPlace() && se.Agent.Provider == "" && filepath.Clean(se.Dir) == filepath.Clean(dir) {
			return x.open(ctx, se.ID, nil)
		}
	}
	return x.startCommand(ctx, registry.Args{"kind": string(core.KindDirect), "dir": dir})
}

// readOnly says why a file opens read-only in the session the window is on: it's outside the session's
// projects and directory, or in a project the session only reads.
func (x *Sessions) readOnly(path string) string {
	se, ok := x.h.Session(x.focused())
	if !ok || path == "" {
		return ""
	}
	st := se.Snapshot()
	work := ""
	if w, ok := kit.WindowOf(x.h); ok {
		work = w.Dir()
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(work, path)
	}
	type root struct {
		dir      string
		readOnly bool
	}
	roots := []root{{dir: st.Dir}}
	for _, p := range st.Projects {
		roots = append(roots, root{p.Dir, p.ReadOnly})
	}
	if !slices.ContainsFunc(roots, func(r root) bool { return pathx.InsideResolved(work, r.dir) }) {
		return "" // the window isn't on this session
	}
	best := -1
	for i, r := range roots {
		if pathx.InsideResolved(path, r.dir) && (best < 0 || len(r.dir) > len(roots[best].dir)) {
			best = i
		}
	}
	switch {
	case best < 0:
		return "outside the session"
	case roots[best].readOnly:
		return "the session only reads it"
	}
	return ""
}
