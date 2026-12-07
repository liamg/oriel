package sessions

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/services"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// stripStepsHelp is the help of a strip's lifecycle steps.
const stripStepsHelp = "shell/strip#steps"

const stripHelp = "shell/strip"

// Strip is the session strip: one row under the title bar for the session in front, across the window. It says what
// the session is (its kind, name and facts, its agent's state and tasks) and offers what can be done with it, its
// next step big at the right; ⌘⏎ takes that step wherever focus isn't in a text field.
type Strip struct {
	kit.Disposer
	h plugin.Host
}

func (x *Strip) Manifest() plugin.Manifest { return plugin.Manifest{ID: "session-strip"} }

func (x *Strip) Activate(_ context.Context, h plugin.Host) error {
	x.h = h
	x.Add(h.Command(registry.Command{ID: "session.primary.run", Grant: string(plugin.CapSessionControl),
		Title: "Take the next step of {id}, or of the session in front: its strip's primary action (Start work, Send review…)",
		Available: func(a registry.Args) bool {
			_, ok := x.primary(core.SessionID(a.String("id")))
			return ok
		},
		Args: []registry.Arg{registry.StringArg("id")},
		Run: func(ctx registry.Ctx, a registry.Args) error {
			act, ok := x.primary(core.SessionID(a.String("id")))
			switch {
			case !ok:
				return errors.New("this session has no next step")
			case act.Off != "":
				return fmt.Errorf("%s: %s", act.Label, act.Off)
			}
			return h.Run(ctx, act.Command, act.Args)
		}}))
	x.Add(h.Keymap(registry.Keymap{Mode: registry.ControlKeyMode, Keys: "<D-CR>", Command: "session.primary.run", Desc: "The session's next step"}))
	x.Add(h.View(kit.StripView, uireg.ViewFunc(func(vc uireg.ViewCtx) ui.Node {
		return &ui.Func{Key: "strip", Fn: func(c *ui.Ctx) { x.build(c, vc) }}
	})))
	return nil
}

// session is id, or the session in front for "".
func (x *Strip) session(id core.SessionID) (core.SessionState, bool) {
	if id == "" {
		id = x.h.State().Focus
	}
	s, ok := x.h.Session(id)
	if !ok {
		return core.SessionState{}, false
	}
	return s.Snapshot(), true
}

// primary is the session's primary action, if it has one.
func (x *Strip) primary(id core.SessionID) (registry.SessionAction, bool) {
	se, ok := x.session(id)
	if !ok {
		return registry.SessionAction{}, false
	}
	acts := registry.Actions(x.h, se)
	if n := len(acts); n > 0 && acts[n-1].Primary {
		return acts[n-1], true
	}
	return registry.SessionAction{}, false
}

func (x *Strip) build(c *ui.Ctx, vc uireg.ViewCtx) {
	if vc.Session == nil {
		return
	}
	se, ok := x.session(vc.Session.ID)
	if !ok {
		return
	}
	th := c.Theme()
	k, _ := registry.KindOf(x.h, se.Kind)
	tone := th.C(theme.Accent)
	if k != nil {
		tone = kit.TokenColour(th, k.Spec().Tone, tone)
	}
	facts, runs := x.facts(c, se)
	acts := registry.Actions(x.h, se)
	bar := make([]widget.BarAction, len(acts))
	for i, a := range acts {
		bar[i] = widget.BarAction{Label: a.Label, Primary: a.Primary, Off: a.Off, Note: a.Note}
		if a.NoteTone != "" {
			bar[i].NoteTone = kit.TokenColour(th, a.NoteTone, th.C(theme.FgMuted))
		}
		if a.Primary {
			bar[i].Key = kit.BoundKey(x.h, "session.primary.run", nil)
		}
	}
	menu := []stripItem{
		{widget.MenuItem{Label: "Agent console", Help: stripHelp}, "agent.console.toggle", nil},
		{widget.MenuItem{Label: "Workspace", Help: stripHelp}, "workspace.open", nil},
		{widget.MenuItem{Label: "Rename…", Help: stripHelp}, "session.tab.rename", registry.Args{"id": string(se.ID)}},
		{widget.MenuItem{Label: "End session…", Help: stripHelp}, "session.end", registry.Args{"id": string(se.ID)}},
	}
	items := make([]widget.MenuItem, 0, len(menu))
	for i := range menu {
		menu[i].item.Disabled = !x.h.Available(menu[i].command, menu[i].args)
		items = append(items, menu[i].item)
	}
	res := widget.ActionBar(c, "strip", widget.ActionBarOpts{Badge: registry.Label(x.h, se), BadgeTone: tone, Title: kit.Label(se), Facts: facts,
		Trail: func(c *ui.Ctx) { x.steps(c, se); x.parts(c, se); x.nextNeed(c, se) }, Actions: bar, Menu: items, Help: stripHelp, Label: "Session"})
	switch {
	case res.Renamed:
		kit.RunOrNotify(x.h, "strip", "session.tab.rename", registry.Args{"id": string(se.ID)})
	case res.Fact >= 0 && runs[res.Fact].Command != "":
		kit.RunOrNotify(x.h, "strip", runs[res.Fact].Command, runs[res.Fact].Args)
	case res.Action >= 0:
		kit.RunOrNotify(x.h, "strip", acts[res.Action].Command, acts[res.Action].Args)
	case res.Menu >= 0:
		kit.RunOrNotify(x.h, "strip", menu[res.Menu].command, menu[res.Menu].args)
	}
}

// parts are what plugins add to the strip (uireg.StripPart), by Order.
func (x *Strip) parts(c *ui.Ctx, se core.SessionState) {
	parts := registry.ContributionsOf[uireg.StripPart](x.h)
	slices.SortStableFunc(parts, func(a, b uireg.StripPart) int { return cmp.Compare(a.Order, b.Order) })
	for _, p := range parts {
		p.Draw(c, se.ID)
	}
}

// steps are the session's lifecycle as its kind tells it (registry.Steps); a click goes to the step.
func (x *Strip) steps(c *ui.Ctx, se core.SessionState) {
	steps := registry.Steps(x.h, se)
	if len(steps) == 0 {
		return
	}
	track := make([]widget.Step, len(steps))
	for i, s := range steps {
		st := widget.StepAhead
		switch s.State {
		case registry.StepDone:
			st = widget.StepDone
		case registry.StepCurrent:
			st = widget.StepCurrent
		}
		track[i] = widget.Step{Label: s.Label, Count: s.Count, State: st, Off: s.Off != "" || !x.h.Available(s.Command, s.Args), Tooltip: s.Off}
	}
	if i := widget.StepTrack(c, "steps", track, widget.StepTrackOpts{Label: "Steps", Help: stripStepsHelp}); i >= 0 {
		kit.RunOrNotify(x.h, "strip", steps[i].Command, steps[i].Args)
	}
}

// nextNeed is ⌘J next: <session> ›, while something needs you in another session: where ⌘J goes from here.
func (x *Strip) nextNeed(c *ui.Ctx, se core.SessionState) {
	needs, ok := services.NeedsOf(x.h)
	if !ok {
		return
	}
	id, title, ok := needs.Next(string(se.ID))
	if !ok {
		return
	}
	where := title
	if s, ok := x.h.Session(core.SessionID(id)); ok {
		where = s.Name()
	}
	label := "next: " + where + " ›"
	if k := kit.BoundKey(x.h, "needs.next", nil); k != "" {
		label = k + " " + label
	}
	if widget.Button(c, "next", label, widget.ButtonOpts{Ghost: true, Help: stripHelp}) {
		kit.RunOrNotify(x.h, "strip", "needs.next", registry.Args{"except": string(se.ID)})
	}
}

type stripItem struct {
	item    widget.MenuItem
	command string
	args    registry.Args
}

// facts are what the strip says of the session after its name: its branch, ticket and kind's chips, its tasks, and
// its agent's state; each with what a click on it runs, if anything.
func (x *Strip) facts(c *ui.Ctx, se core.SessionState) ([]widget.BarFact, []kit.Call) {
	th := c.Theme()
	var facts []widget.BarFact
	var runs []kit.Call
	add := func(f widget.BarFact, run kit.Call) {
		f.Link = run.Command != ""
		facts, runs = append(facts, f), append(runs, run)
	}
	if b := branchFact(x.h, se); b != "" {
		add(widget.BarFact{Key: "branch", Text: b}, kit.Call{})
	}
	if n := len(se.Projects); n > 1 {
		add(widget.BarFact{Key: "repos", Text: fmt.Sprintf("%d repos", n)}, kit.Call{})
	}
	if se.Ticket != "" {
		add(widget.BarFact{Key: "ticket", Text: se.Ticket, Tone: th.C(theme.Accent), Tooltip: "Open the ticket"},
			kit.Call{Command: "ticket.open", Args: map[string]any{"ticket": se.Ticket}})
	}
	for i, ch := range registry.Chips(x.h, se) {
		run := kit.Call{}
		switch {
		case ch.Command != "":
			run = kit.Call{Command: ch.Command, Args: ch.Args}
		case ch.Link != "":
			run = kit.Call{Command: "system.open", Args: map[string]any{"url": ch.Link}}
		}
		add(widget.BarFact{Key: fmt.Sprint("chip", i), Text: ch.Text, Tooltip: ch.Link}, run)
	}
	if done, all := tasksDone(se.Tasks); all > 0 {
		add(widget.BarFact{Key: "tasks", Text: fmt.Sprintf("tasks %s %d/%d", taskGlyph(done, all), done, all)}, kit.Call{})
	}
	if word, tok := agentWord(x.h, se); word != "" {
		add(widget.BarFact{Key: "agent", Text: word, Chip: true, Tone: th.C(tok)}, kit.Call{})
	}
	return facts, runs
}

// branchFact is the branch the session works on and how far it's ahead, for one with a single project: "rethink/rounding ↑3".
func branchFact(h plugin.Host, se core.SessionState) string {
	p, ok := se.Primary()
	if !ok || len(se.Projects) > 1 {
		return ""
	}
	branch := p.Branch
	st := kit.Git(h).Tree(p.Dir).State()
	if st != nil {
		branch = cmp.Or(st.Branch, branch)
	}
	if branch == "" {
		return ""
	}
	if st != nil && st.Ahead > 0 {
		branch += fmt.Sprintf(" ↑%d", st.Ahead)
	}
	return branch
}

func tasksDone(ts []core.Task) (done, all int) {
	for _, t := range ts {
		if t.Status == core.TaskCompleted {
			done++
		}
	}
	return done, len(ts)
}

// taskGlyph is a quarter-filled circle for how far the tasks are along.
func taskGlyph(done, all int) string {
	switch f := float64(done) / float64(all); {
	case f >= 1:
		return "●"
	case f >= .5:
		return "◐"
	case f > 0:
		return "◔"
	}
	return "○"
}

// agentWord is the agent's state in a word or two, in its colour: "claude · working", "needs you".
func agentWord(r registry.Contributions, se core.SessionState) (string, theme.TokenID) {
	if se.Agent.Provider == "" {
		return "", theme.FgFaint
	}
	name := strings.ToLower(services.ProviderTitle(r, se.Agent.Provider))
	switch se.Status {
	case core.StatusNeedsYou:
		return "needs you", theme.StatusNeedsYou
	case core.StatusPermission:
		return "permission", theme.StatusPermission
	case core.StatusOff:
		return name + " · off", theme.StatusOff
	}
	if se.Agent.Working {
		return name + " · working", theme.StatusWorking
	}
	return name + " · idle", theme.StatusQuiet
}
