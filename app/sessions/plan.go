package sessions

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/liamg/oriel/internal/words"
	"github.com/liamg/oriel/registry/services"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/icons"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host/hostapi"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/text"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// Plan mode's views: a plan doc rendered, with its threads in the margin, and the docs beside it with the
// plan's source, projects and readiness.
const (
	PlanView = "plan"
)

var tPlanMark = theme.Declare("plan.mark", "amber")

// Plan is a plan session's docs, read as documents, with threads anchored to their lines, readiness, and
// Start work. It drives the requests and sessions through their commands.
type Plan struct {
	kit.Disposer
	h    plugin.Host
	life context.Context // ends when it's deactivated
	by   map[core.SessionID]*planState

	dialog   *startWork // the Start work dialog, while it's open
	startGen int        // which opening of it the host's answers are for
}

// planState is one session's plan views: the doc in front, and each doc's presentation.
type planState struct {
	doc     string // the doc in front, by its name at the workspace root
	picked  bool   // doc was chosen, not the first there by default
	docSel  int
	focus   bool // give the doc focus next frame
	present map[string]kit.PresentState

	docs []planDoc

	edits  map[string]int    // the agent's edits to each doc, by path
	editIn kit.TranscriptKey // in this transcript
}

// planDoc is a markdown file at the workspace root, as it was when last changed.
type planDoc struct {
	name, path string
	data       []byte       // as read
	buf        *text.Buffer // its text, as the presenter reads it
	title      string       // its first level-1 heading
}

func (x *Plan) Manifest() plugin.Manifest { return plugin.Manifest{ID: "plan"} }

func (x *Plan) Activate(_ context.Context, h plugin.Host) error {
	x.h, x.life = h, x.Lifetime()
	x.by = map[core.SessionID]*planState{}
	x.Add(h.Contribute(registry.KindEntry{SessionKind: registry.Kind{KindSpec: hostapi.PlanKind,
		LabelFunc: func(se core.SessionState) string {
			if se.Started {
				return "plan → work"
			}
			return "plan"
		},
		ChipsFunc:   planChips,
		ActionsFunc: x.actions,
		StepsFunc:   planSteps}}))
	for _, c := range x.commands() {
		x.Add(h.Command(c))
	}
	x.Add(h.Keymap(registry.Keymap{Mode: StartWorkKeyMode, Keys: "<D-CR>", Command: "plan.work.confirm", Desc: "Start work"}))
	for id, v := range x.views() {
		x.Add(h.View(id, v))
	}
	planning := func(se core.SessionState) bool { return se.Planning() }
	// While planning, Docs takes Requests' place: a doc's threads are in its margin, and Docs has those on the whole plan.
	x.Add(h.Contribute(uireg.NavSection{Name: "docs", Title: "Docs", Icon: "doc", Order: 5, View: kit.PlanDocsView, When: planning,
		Lead: planning, Replaces: "requests"}))
	x.Add(h.Contribute(uireg.AnchorPlace{Name: "plan", Label: "Open in plan", Shows: x.showsDoc, Open: x.openDoc, Threads: x.planning}))
	return nil
}

func (x *Plan) commands() []registry.Command {
	hasPlan := func(registry.Args) bool {
		se, ok := x.front()
		return ok && se.StartWork
	}
	return []registry.Command{
		{ID: "plan.open", Grant: registry.Open, Title: "Open the plan of the session in front: its docs ({doc}, PLAN.md first), threads and readiness", Available: hasPlan,
			Args: []registry.Arg{registry.StringArg("doc")}, Run: func(ctx registry.Ctx, a registry.Args) error { return x.open(ctx, a.String("doc")) }},
		{ID: "plan.work.start", Grant: registry.Open, Title: "Start work on the plan in front: a dialog of how, which runs session.work.start",
			Available: func(registry.Args) bool { se, ok := x.front(); return ok && se.Planning() },
			Args:      registry.NoArgs,
			Run:       func(registry.Ctx, registry.Args) error { return x.openStartWork() }},
		{ID: "plan.work.confirm", Grant: string(plugin.CapSessionControl), Title: "Start work as the Start work dialog says", Available: func(registry.Args) bool { return x.dialog != nil },
			Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error { return x.runStartWork() }},
	}
}

func (x *Plan) views() map[string]uireg.View {
	return map[string]uireg.View{
		kit.OverlayPrefix + "start-work": uireg.ViewFunc(func(uireg.ViewCtx) ui.Node {
			return &ui.Func{Key: "startwork", Fn: x.startWorkView}
		}),
		PlanView:         planView{x},
		kit.PlanDocsView: planDocsView{x},
	}
}

func (x *Plan) front() (core.SessionState, bool) {
	st := x.h.State()
	if se, ok := st.Session(st.Focus); ok {
		return se.Snapshot(), true
	}
	return core.SessionState{}, false
}

func (x *Plan) state(id core.SessionID) *planState {
	st := x.by[id]
	if st == nil {
		st = &planState{present: map[string]kit.PresentState{}}
		x.by[id] = st
	}
	return st
}

// open shows the plan's views: the doc in the main area, the docs docked at the left.
func (x *Plan) open(ctx context.Context, doc string) error {
	se, ok := x.front()
	if !ok {
		return fmt.Errorf("no session is in front")
	}
	st := x.state(se.ID)
	if doc != "" {
		st.doc, st.picked = doc, true
	}
	shown := map[string]bool{}
	for _, v := range x.h.Layout().Visible() {
		shown[v.ID] = true
	}
	if !shown[kit.PlanDocsView] {
		if err := x.h.Run(ctx, "view.open", planDocsArgs()); err != nil {
			return err
		}
	}
	st.focus = true
	if shown[PlanView] {
		return nil
	}
	return x.h.Run(ctx, "view.open", registry.Args{"id": PlanView, "place": "tab"})
}

// docs are the markdown files at the session's workspace root, PLAN.md first, read through the window's reads; loading
// while the folder's first read is under way.
func (x *Plan) docs(se core.SessionState, st *planState) (docs []planDoc, loading bool) {
	rd, ok := kit.ReadsOf(x.h)
	if se.Dir == "" || !ok {
		return nil, false
	}
	entries, dst := rd.Dir(se.Dir)
	was := map[string]planDoc{}
	for _, d := range st.docs {
		was[d.path] = d
	}
	st.docs = []planDoc{}
	var providers []agent.Provider
	for _, p := range services.AgentProviders(x.h) {
		providers = append(providers, p.Provider)
	}
	notes := agent.NotesFiles(providers)
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".md") || slices.Contains(notes, e.Name()) {
			continue
		}
		path := filepath.Join(se.Dir, e.Name())
		f, _ := rd.File(path)
		d, ok := was[path]
		switch {
		case f.Data == nil && ok, ok && kit.SameBytes(d.data, f.Data):
			st.docs = append(st.docs, d)
			continue
		case f.Data == nil:
			continue
		}
		title, _ := markdownTitle(x.h, string(f.Data))
		st.docs = append(st.docs, planDoc{name: e.Name(), path: path, data: f.Data, buf: text.New(bytes.Clone(f.Data), text.Author{}), title: title})
	}
	rank := func(d planDoc) int {
		if strings.EqualFold(d.name, "PLAN.md") {
			return 0
		}
		return 1
	}
	slices.SortFunc(st.docs, func(a, b planDoc) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(strings.ToLower(a.name), strings.ToLower(b.name)))
	})
	return st.docs, dst.Loading()
}

// current is the doc in front: the one chosen, else the first.
func (x *Plan) current(st *planState, docs []planDoc) (planDoc, bool) {
	for i, d := range docs {
		if st.picked && d.name == st.doc {
			st.docSel = i
			return d, true
		}
	}
	if len(docs) == 0 {
		return planDoc{}, false
	}
	// None picked, or the one picked isn't there yet: the first, PLAN.md once it's read, not whichever came in first.
	// A pick stays, for when its doc comes in.
	if !st.picked {
		st.doc = docs[0].name
	}
	st.docSel = 0
	return docs[0], true
}

// onDoc reports whether an anchor is on the doc.
func onDoc(a *core.Anchor, d planDoc) bool {
	return a != nil && a.Project == core.DocsProject && filepath.ToSlash(a.File) == d.name
}

// docThreads are the threads on a doc.
func docThreads(se core.SessionState, d planDoc) []core.Thread {
	var out []core.Thread
	for _, t := range se.Threads {
		if onDoc(t.Anchor, d) && !t.Btw {
			out = append(out, t)
		}
	}
	return out
}

// revs is how many times the agent has edited a doc, counted again when the transcript changes.
func (st *planState) revs(se core.SessionState, path string) int {
	if of := kit.TranscriptOf(se); st.edits == nil || st.editIn != of {
		st.edits, st.editIn = map[string]int{}, of
	}
	n, ok := st.edits[path]
	if !ok {
		for _, it := range se.Transcript {
			if it.Diff != nil && kit.SameFile(se, it.Diff.Path, path) {
				n++
			}
		}
		st.edits[path] = n
	}
	return max(n, 1)
}

// editing is the doc the agent's turn is editing now, if it's one of the plan's.
func editing(se core.SessionState) string {
	if !se.Agent.Working {
		return ""
	}
	for i := len(se.Transcript) - 1; i >= 0; i-- {
		it := se.Transcript[i]
		if it.Kind == core.ItemUser {
			return ""
		}
		if it.Diff == nil {
			continue
		}
		path := it.Diff.Path
		if filepath.IsAbs(path) && filepath.Dir(filepath.Clean(path)) == filepath.Clean(se.Dir) && strings.EqualFold(filepath.Ext(path), ".md") {
			return filepath.Base(path)
		}
		return ""
	}
	return ""
}

func (x *Plan) run(id string, a registry.Args) {
	kit.RunOrNotify(x.h, "plan", id, a)
}

type planView struct{ x *Plan }

func (v planView) Title(string) string {
	if se, ok := v.x.front(); ok {
		if st := v.x.state(se.ID); st.doc != "" {
			return st.doc
		}
	}
	return "Plan"
}
func (v planView) EdgeToEdge() {}
func (v planView) ModeLabel(string) (string, string) {
	return "PLAN", tPlanMark.Name()
}
func (v planView) Build(vc uireg.ViewCtx) ui.Node {
	return &ui.Func{Key: "plan", Fn: func(c *ui.Ctx) { v.x.view(c, vc) }}
}

type planDocsView struct{ x *Plan }

func (v planDocsView) Title(string) string { return "Plan docs" }
func (v planDocsView) EdgeToEdge()         {}
func (v planDocsView) Build(vc uireg.ViewCtx) ui.Node {
	return &ui.Func{Key: "plandocs", Fn: func(c *ui.Ctx) { v.x.docsView(c, vc.Bare) }}
}

// planChips say how far a plan is from Start work, and which doc its agent is editing.
func planChips(se core.SessionState) []registry.Chip {
	var out []registry.Chip
	if se.Planning() {
		open, _ := readiness(se)
		settled := 0
		plan := se.PlanThread()
		for _, t := range se.Threads {
			if !t.Open() && !t.Btw && t.ID != plan {
				settled++
			}
		}
		if open+settled > 0 {
			out = append(out, registry.Chip{Text: fmt.Sprintf("%d of %s settled", settled, words.Counted(open+settled, "thread")), Help: "agent/plan#readiness"})
		}
	}
	if doc := editing(se); doc != "" {
		out = append(out, registry.Chip{Text: "editing " + doc, Help: "agent/plan#header"})
	}
	return out
}

// actions are a plan's strip: Start work while it's being planned, off until every thread is resolved or deferred.
func (x *Plan) actions(se core.SessionState) []registry.SessionAction {
	if !se.Planning() {
		return nil
	}
	start := registry.SessionAction{Label: "Start work", Command: "plan.work.start", Primary: true, Help: "agent/plan#start-work"}
	if open, _ := readiness(se); open > 0 {
		start.Off = fmt.Sprintf("%s open: Start work unlocks when every thread is resolved or deferred", words.Counted(open, "thread"))
		start.Note, start.NoteTone = fmt.Sprintf("%d open", open), tPlanMark.Name()
	}
	return []registry.SessionAction{start}
}

// readiness is what holds up Start work, and how far the plan is from it.
func readiness(se core.SessionState) (open int, frac float64) {
	open = len(se.Holding())
	done := 0
	plan := se.PlanThread()
	for _, t := range se.Threads {
		if !t.Open() && !t.Btw && t.ID != plan {
			done++
		}
	}
	if open+done == 0 {
		return 0, 1
	}
	return open, float64(done) / float64(open+done)
}

// docsView is the left side: the plan's docs with their threads, its source, its projects, and readiness.
// docsView is the plan's docs and where it came from; on its own, also its repos and readiness, which a navigator's
// Repos and the strip show beside it bare.
func (x *Plan) docsView(c *ui.Ctx, bare bool) {
	th := c.Theme()
	se, ok := x.front()
	h := ui.Flex(1)
	if bare {
		h = ui.Size{}
	}
	c.Column("plandocs", ui.Style{W: ui.Flex(1), H: h, Fill: th.C(theme.BgSurface), Role: ui.RoleRegion, Label: "Plan docs",
		Help: "agent/plan#docs"}, func(c *ui.Ctx) {
		if !ok {
			kit.NoSessionNote(c, "its plan shows here.")
			return
		}
		st := x.state(se.ID)
		docs, loading := x.docs(se, st)
		x.current(st, docs)
		if !bare { // a navigator's Docs heading says it
			c.Row("head", ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 16, R: 16, T: 12, B: 10}, Cross: ui.Center}, func(c *ui.Ctx) {
				c.Text("k", "PLAN DOCS", widget.KickerFont(th.C(theme.FgFaint)))
				c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
				c.Text("n", fmt.Sprintf("%d %s", len(docs), words.Plural(len(docs), "file", "files")), widget.MonoFont(10, th.C(theme.FgFaint)))
			})
			widget.Rule(c, "rule")
		}
		if len(docs) == 0 && !loading {
			c.Box("none", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(16, 12)}, func(c *ui.Ctx) {
				widget.Wrap(c, "t", "No docs yet: the agent writes PLAN.md here.", 220, widget.UIFont(12, th.C(theme.FgFaint)))
			})
		} else {
			res := widget.List(c, "docs", len(docs), &st.docSel, widget.ListOpts{RowHeight: 36, Height: ui.Px(float32(36 * len(docs))), Label: "Plan docs",
				Help: "agent/plan#docs"}, func(c *ui.Ctx, i int, sel bool) {
				x.docRow(c, se, docs[i], sel)
			})
			if res.Changed || res.Activated >= 0 {
				st.doc, st.picked = docs[st.docSel].name, true
				st.focus = st.focus || res.Activated >= 0
				// The doc picked is to be read now: the plan comes to the front, from behind whatever tab was there.
				x.run("plan.open", registry.Args{"doc": docs[st.docSel].name})
			}
		}
		widget.Rule(c, "rule2")
		c.Column("source", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(16, 14), Gap: 9, Role: ui.RoleGroup, Label: "Source"}, func(c *ui.Ctx) {
			c.Text("k", "SOURCE", widget.KickerFont(th.C(theme.FgFaint)))
			if se.Ticket != "" {
				// The ticket opens in a tab of its own: the prompt it started with is its text, too long for this column.
				if widget.Clickable(c, "ticket", ui.Style{Dir: ui.Row, W: ui.Flex(1), Pad: ui.PadXY(8, 6), Gap: 8, Cross: ui.Center, Radius: 4,
					Label: "Ticket " + se.Ticket, Help: "agent/plan#docs"}, func(c *ui.Ctx) {
					icons.Icon(c, x.h, "i", "doc", 12, th.C(theme.Accent))
					c.Text("k", "Ticket", widget.UIFont(12.5, th.C(theme.FgMuted)))
					c.Text("key", se.Ticket, widget.MonoFont(12, th.C(theme.Accent)))
				}).Clicked {
					x.run("ticket.open", registry.Args{"ticket": se.Ticket})
				}
				return
			}
			prompt := se.Prompt
			if t, ok := se.Thread(se.PlanThread()); ok && prompt == "" {
				if len(t.Comments) > 0 {
					prompt = t.Comments[0].Body
				}
			}
			if prompt = strings.TrimSpace(core.PlainMarkdown(prompt)); prompt != "" {
				widget.Wrap(c, "p", strings.Join(strings.Fields(prompt), " "), 220, widget.UIFont(12, th.C(theme.FgFaint)))
			}
		})
		x.wholePlan(c, se)
		if bare {
			return
		}
		if len(se.Projects) > 0 {
			c.Column("projects", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(16, 4), Gap: 8, Role: ui.RoleGroup, Label: "Projects"}, func(c *ui.Ctx) {
				c.Text("k", "PROJECTS", widget.KickerFont(th.C(theme.FgFaint)))
				for i, p := range se.Projects {
					c.Row(i, ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
						tone := th.C(theme.StatusQuiet)
						if p.ReadOnly {
							tone = th.C(theme.FgFaint)
						}
						c.Box("dot", ui.Style{W: ui.Px(6), H: ui.Px(6), Radius: 3, Fill: tone}, nil)
						c.Text("n", p.Name, widget.MonoFont(11.5, th.C(theme.Fg)))
						c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
						c.Text("b", p.Branch, widget.MonoFont(10.5, th.C(theme.FgFaint)))
					})
				}
			})
		}
		c.Box("gap", ui.Style{H: ui.Flex(1)}, nil)
		widget.Rule(c, "rule3")
		open, frac := readiness(se)
		c.Column("ready", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(16, 14), Gap: 9, Role: ui.RoleGroup, Label: "Readiness", Help: "agent/plan#readiness"},
			func(c *ui.Ctx) {
				c.Row("head", ui.Style{W: ui.Flex(1), Cross: ui.Center}, func(c *ui.Ctx) {
					c.Text("k", "READINESS", widget.KickerFont(th.C(theme.FgFaint)))
					c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
					c.Text("n", fmt.Sprintf("%d open", open), widget.MonoFont(10.5, th.C(theme.FgMuted)))
				})
				tone := th.C(tPlanMark)
				if open == 0 {
					tone = th.C(theme.StatusQuiet)
				}
				widget.Meter(c, "bar", frac, widget.MeterOpts{Tone: tone, Label: "Readiness"})
				note := "Start work unlocks when every thread is resolved or deferred."
				switch {
				case se.Started:
					note = "Work started: the agent is implementing the plan."
				case open == 0:
					note = "Ready: every thread is resolved or deferred."
				}
				widget.Wrap(c, "note", note, 220, widget.UIFont(11.5, th.C(theme.FgFaint)))
			})
	})
}

// docRow is a doc in the list: its name, and its threads that need you, or are being worked on, or are open.
// wholePlan is the requests that aren't in a doc's margin: those on the whole plan, the plan's own first (where the
// agent asks what it needs), then those still open on lines of code. A click opens one; New request starts another.
func (x *Plan) wholePlan(c *ui.Ctx, se core.SessionState) {
	th := c.Theme()
	plan := se.PlanThread()
	var whole, code []core.Thread
	for _, t := range se.Threads {
		switch {
		case t.Btw:
		case t.Anchor == nil && (t.ID == plan || t.Open()):
			whole = append(whole, t)
		case t.Anchor != nil && t.Anchor.Project != core.DocsProject && t.Open():
			code = append(code, t)
		}
	}
	slices.SortStableFunc(whole, func(a, b core.Thread) int {
		switch {
		case a.ID == plan:
			return -1
		case b.ID == plan:
			return 1
		}
		return 0
	})
	widget.Rule(c, "whole-rule")
	c.Column("whole", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(16, 12), Gap: 6, Role: ui.RoleGroup, Label: "On the whole plan", Help: "agent/plan#threads"},
		func(c *ui.Ctx) {
			c.Text("k", "ON THE WHOLE PLAN", widget.KickerFont(th.C(theme.FgFaint)))
			for _, t := range whole {
				x.planThread(c, t, "")
			}
			if len(code) > 0 {
				c.Box("code-gap", ui.Style{H: ui.Px(6)}, nil)
				c.Text("code", "ON THE CODE", widget.KickerFont(th.C(theme.FgFaint)))
			}
			for _, t := range code {
				x.planThread(c, t, fmt.Sprintf("%s:%d", filepath.Base(t.Anchor.File), t.Anchor.Line))
			}
			if widget.Button(c, "new", "New request", widget.ButtonOpts{Ghost: true, Help: "agent/plan#threads"}) {
				x.run("request.new", nil)
			}
		})
}

// planThread is a request's row in Docs: its state's dot, its heading, the line it's on (at) if any, and whether it
// needs you. A click opens it.
func (x *Plan) planThread(c *ui.Ctx, t core.Thread, at string) {
	th := c.Theme()
	if widget.Clickable(c, t.ID, ui.Style{Dir: ui.Row, W: ui.Flex(1), Pad: ui.PadXY(8, 5), Gap: 8, Cross: ui.Center, Radius: 4,
		Label: t.Heading(), Help: "agent/plan#threads"}, func(c *ui.Ctx) {
		g := kit.GroupOf(t)
		c.Box("dot", ui.Style{W: ui.Px(7), H: ui.Px(7), Radius: 3.5, Fill: threadTone(th, g)}, nil)
		c.Row("t", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("t", t.Heading(), widget.UIFont(12.5, th.C(theme.Fg))) })
		if at != "" {
			c.Text("at", at, widget.MonoFont(10.5, th.C(theme.FgFaint)))
		}
		if g == kit.GroupNeedsYou {
			widget.Chip(c, "needs", "needs you", th.C(theme.StatusNeedsYou), "agent/plan#threads")
		}
	}).Clicked {
		x.run("request.open", registry.Args{"thread": string(t.ID)})
	}
}

// threadTone is a thread group's colour, as the Requests list marks it.
func threadTone(th *theme.Resolved, g kit.ThreadGroup) render.Color {
	switch g {
	case kit.GroupNeedsYou:
		return th.C(theme.StatusNeedsYou)
	case kit.GroupWorking:
		return th.C(theme.StatusWorking)
	case kit.GroupResolved:
		return th.C(theme.StatusQuiet)
	}
	return th.C(theme.FgFaint)
}

func (x *Plan) docRow(c *ui.Ctx, se core.SessionState, d planDoc, sel bool) {
	th := c.Theme()
	needs, working, open := 0, 0, 0
	for _, t := range docThreads(se, d) {
		switch kit.GroupOf(t) {
		case kit.GroupNeedsYou:
			needs++
		case kit.GroupWorking:
			working++
		case kit.GroupOpen:
			open++
		}
	}
	name := th.C(theme.FgMuted)
	if sel {
		name = th.C(theme.Fg)
	}
	c.Row("row", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Pad: ui.PadXY(14, 0), Gap: 10, Cross: ui.Center}, func(c *ui.Ctx) {
		c.Box("sq", ui.Style{W: ui.Px(8), H: ui.Px(8), Radius: 2, Fill: th.C(tPlanMark)}, nil)
		c.Text("n", d.name, widget.UIFont(13, name))
		c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
		switch {
		case needs > 0:
			widget.Chip(c, "n", fmt.Sprint(needs), th.C(theme.StatusNeedsYou), "agent/plan#docs")
		case working > 0:
			widget.Chip(c, "n", fmt.Sprint(working), th.C(theme.StatusWorking), "agent/plan#docs")
		case open > 0:
			widget.Chip(c, "n", fmt.Sprint(open), th.C(theme.FgFaint), "agent/plan#docs")
		default:
			c.Text("n", "–", widget.MonoFont(11, th.C(theme.FgGhost)))
		}
	})
}

// view is the main area: the doc in front rendered, its threads in the margin.
func (x *Plan) view(c *ui.Ctx, vc uireg.ViewCtx) {
	th := c.Theme()
	se, ok := x.front()
	root := c.Next("plan")
	c.Column("plan", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Fill: th.C(theme.BgBase), Role: ui.RoleRegion, Label: "Plan", Help: "agent/plan"}, func(c *ui.Ctx) {
		if !ok {
			kit.NoSessionNote(c, "its plan shows here.")
			return
		}
		st := x.state(se.ID)
		docs, loading := x.docs(se, st)
		d, has := x.current(st, docs)
		if !has && loading {
			return
		}
		if !has {
			c.Column("none", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Main: ui.Center, Cross: ui.Center, Gap: 8}, func(c *ui.Ctx) {
				c.Text("k", "NO PLAN DOCS YET", widget.KickerFont(th.C(tPlanMark)))
				c.Text("t", "The agent drafts PLAN.md at the workspace root; it shows here as it writes.", widget.UIFont(13, th.C(theme.FgFaint)))
			})
			return
		}
		x.document(c, vc, se, st, d, root)
	})
}

// document is the doc as a page, drawn by the markdown presenter, with its threads in the margin.
func (x *Plan) document(c *ui.Ctx, vc uireg.ViewCtx, se core.SessionState, st *planState, d planDoc, root ui.ID) {
	pr, ok := uireg.PresenterNamed(x.h, "markdown")
	present, has := kit.PresenterOf(x.h)
	if !ok || !has {
		c.Text("none", "No markdown presenter is registered.", widget.UIFont(13, c.Theme().C(theme.FgFaint)))
		return
	}
	ps := st.present[d.name]
	if ps == nil {
		ps = present.NewPresent()
		st.present[d.name] = ps
	}
	if st.focus {
		ps.Focus()
		st.focus = false
	}
	kicker := fmt.Sprintf("%s · rev %d", d.name, st.revs(se, d.path))
	present.Present(c, x.h, ps, kit.Presentation{Presenter: pr, Path: d.path, Name: d.name, Buf: d.buf, Window: PlanView, Kicker: kicker,
		Root: root, Source: func(line int) {
			x.run("editor.open", registry.Args{"path": d.path, "line": line + 1})
		}}, vc.Width)
}

// showsDoc says path is one of session's plan docs: a markdown file at its workspace root, of a session with a plan.
func (x *Plan) showsDoc(session, path string) bool {
	ref, ok := x.h.Session(core.SessionID(session))
	if !ok {
		return false
	}
	se := ref.Snapshot()
	return se.StartWork && se.Dir != "" && filepath.Clean(filepath.Dir(path)) == filepath.Clean(se.Dir) &&
		strings.EqualFold(filepath.Ext(path), ".md")
}

// planning says session is planning still: its docs' threads are found in their margins, as the plan leads.
func (x *Plan) planning(session string) bool {
	ref, ok := x.h.Session(core.SessionID(session))
	return ok && ref.Snapshot().Planning()
}

// openDoc shows the plan at doc path, its 1-based line at the top.
func (x *Plan) openDoc(ctx registry.Ctx, session, path string, line int) error {
	if x.h.State().Focus != core.SessionID(session) {
		return fmt.Errorf("session %s isn't in front", session)
	}
	if err := x.open(ctx, filepath.Base(path)); err != nil {
		return err
	}
	if present, ok := kit.PresenterOf(x.h); ok && line > 0 {
		st := x.state(core.SessionID(session))
		name := filepath.Base(path)
		if st.present[name] == nil {
			st.present[name] = present.NewPresent()
		}
		st.present[name].ScrollTo(line - 1)
	}
	return nil
}

// planDocsArgs are view.open's args for the Plan docs panel: in the sidebar, alone and fixed.
func planDocsArgs() registry.Args {
	return kit.SidebarArgs("view.open", registry.Args{"id": kit.PlanDocsView, "place": "dock", "edge": "left", "size": 260, "title": "Plan docs"})
}

// markdownTitle is src's first level-1 heading as the window's markdown service reads it.
func markdownTitle(r registry.Registry, src string) (string, bool) {
	if md, ok := registry.ServiceOf[kit.Markdown](r, kit.MarkdownService); ok {
		return md.Title(src)
	}
	return "", false
}

// planSteps are a plan's lifecycle: Draft its docs, then Start work.
func planSteps(se core.SessionState) []registry.Step {
	draft := registry.Step{Label: "Draft", Command: "plan.open", State: registry.StepCurrent, Help: stripStepsHelp}
	start := registry.Step{Label: "Start work", Command: "plan.work.start", State: registry.StepAhead, Help: stripStepsHelp}
	if se.Started {
		draft.State, start.State = registry.StepDone, registry.StepDone
		start.Command = "diff.open"
	}
	return []registry.Step{draft, start}
}
