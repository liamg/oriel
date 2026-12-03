package api

import (
	"fmt"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/plugin"
	"slices"

	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/script"
	"github.com/liamg/oriel/ui"
)

//oriel:api name=navigator cap=ui
type Navigator struct{ a *APIs }

//oriel:api doc="Add a section to a session's navigator, the left column in front of a session, or replace one by its name (a built-in's: requests, repos, docs): { name, title, icon, order (50 by default), kinds, can, lead, count, build, view, grow, replaces }. It's a heading in the navigator's outline, folded or open, and build = fn(ctx) returns the oriel.ui nodes it draws open; ctx is a view's, with its session. view in place of build is a view's id it shows; that view opened docked on the left unfolds it. kinds lists the kinds of session it's in (every kind's, with none), can what their kind must be able to do (owns-changes, ships…), lead the kinds it comes first in; count = fn(session) returns how many there want you, and the theme token of its pill. grow has it share the column's height with the other open sections that grow; replaces names a section it takes the place of in the sessions it's in."
func (n Navigator) Section(spec script.Table, where string) error {
	build, _ := spec["build"].(*script.Fn)
	s := uireg.NavSection{Name: str(spec, "name"), Title: str(spec, "title"), Icon: str(spec, "icon"), Order: 50, View: str(spec, "view"),
		Can: registry.Capability(str(spec, "can")), Source: where}
	if s.Name == "" || s.Title == "" || build == nil && s.View == "" {
		return fmt.Errorf("a navigator section needs a name, a title, and a build function or a view")
	}
	if o, ok := spec["order"].(float64); ok {
		s.Order = int(o)
	}
	s.Grow, _ = spec["grow"].(bool)
	s.Replaces = str(spec, "replaces")
	kind := s.ContributionKind()
	s.When, s.Lead = kindsIn(spec["kinds"], true), kindsIn(spec["lead"], false)
	s.Count = n.a.countFn(kind, s.Name, spec["count"])
	if build != nil {
		s.Build = func(c *ui.Ctx, vc uireg.ViewCtx) {
			out, ok := n.a.contributed(kind, s.Name, build, n.a.viewCtx(vc))
			if ok && len(out) > 0 {
				buildView(c, out[0], n.a)
			}
		}
	}
	n.a.own(n.a.Host.Contribute(s))
	return nil
}

//oriel:api doc="Add a tool to a session's navigator, an icon in its head, or replace one by its name (a built-in's: search, tests, debug, git, pull-requests, workspace, and the hidden pull-request): { name, title, icon, order (50 by default), view, command, args, kinds, can, count, hidden }. Its icon takes the navigator's column over with the view it names, a back arrow leading back to the outline; the view opened docked on the left shows it too. command in place of view is run, with args, when its icon is clicked: a tool that opens elsewhere, as workspace opens its tab; it must be a command the plugin could run itself with oriel.run (registered, its capability held, not one that's yours alone). kinds lists the kinds of session it's a tool of (every kind's, with none), can what their kind must be able to do; count = fn(session) returns a figure on its icon and the theme token of its pill; hidden keeps it out of the head, for a tool opened from elsewhere."
func (n Navigator) Tool(spec script.Table, where string) error {
	t := uireg.NavTool{Name: str(spec, "name"), Title: str(spec, "title"), Icon: str(spec, "icon"), Order: 50, View: str(spec, "view"),
		Command: str(spec, "command"), Can: registry.Capability(str(spec, "can")), Source: where}
	if a, ok := spec["args"].(script.Table); ok {
		t.Args = registry.Args(a)
	}
	if t.Name == "" || t.Title == "" || t.View == "" && t.Command == "" {
		return fmt.Errorf("a navigator tool needs a name, a title, and a view or a command")
	}
	if t.Command != "" {
		if err := n.a.bindable(t.Command, t.Args); err != nil {
			return err
		}
	}
	if o, ok := spec["order"].(float64); ok {
		t.Order = int(o)
	}
	t.Hidden, _ = spec["hidden"].(bool)
	t.When = kindsIn(spec["kinds"], true)
	t.Count = n.a.countFn(t.ContributionKind(), t.Name, spec["count"])
	n.a.own(n.a.Host.Contribute(t))
	return nil
}

// kindsIn says a session is of one of the kinds a Lua list names; with none, all, or none for dflt false.
func kindsIn(v any, dflt bool) func(core.SessionState) bool {
	kinds := plugin.Strings(v)
	if len(kinds) == 0 {
		if dflt {
			return nil
		}
		return func(core.SessionState) bool { return false }
	}
	return func(se core.SessionState) bool { return slices.Contains(kinds, string(se.Kind)) }
}

// countFn is a Lua count = fn(session) as a count of a session's: how many, and the theme token of its pill.
func (a *APIs) countFn(kind, name string, v any) func(core.SessionID) (int, string) {
	fn, ok := v.(*script.Fn)
	if !ok {
		return nil
	}
	return func(id core.SessionID) (int, string) {
		out, ok := a.contributed(kind, name, fn, string(id))
		if !ok || len(out) == 0 {
			return 0, ""
		}
		tone := ""
		if len(out) > 1 && out[1] != nil {
			tone = fmt.Sprint(out[1])
		}
		return int(num(out[0])), tone
	}
}

//oriel:api name=repo cap=ui
type Repo struct{ a *APIs }

//oriel:api doc="Add to each repo's node in the navigator: { name, order (50 by default), parts = fn(project, dir), next = fn(project, dir) }. parts returns a list of { text, style, dot } for its state line, after its branch and changes: style a theme token (the line's own when none), dot a dot before it in that colour, as a CI result has. next returns the repo's next step, { label, command, args, busy }, a button on its node and the first entry in its ⋯ (the first line's by order wins), or nil for none; busy, the work under way on the repo (Pushing), shows the button busy with that label; its command must be one the plugin could run itself with oriel.run. Both run as the navigator draws, so answer from what you have."
func (r Repo) Line(spec script.Table, where string) error {
	fn, _ := spec["parts"].(*script.Fn)
	next, _ := spec["next"].(*script.Fn)
	l := uireg.RepoLine{Name: str(spec, "name"), Order: 50, Source: where}
	if l.Name == "" || fn == nil && next == nil {
		return fmt.Errorf("a repo line needs a name, and a parts or next function")
	}
	if o, ok := spec["order"].(float64); ok {
		l.Order = int(o)
	}
	if next != nil {
		l.Next = func(project, dir string) (uireg.RepoStep, bool) {
			out, ok := r.a.contributed(l.ContributionKind(), l.Name, next, project, dir)
			if !ok || len(out) == 0 {
				return uireg.RepoStep{}, false
			}
			t, ok := out[0].(script.Table)
			if !ok {
				return uireg.RepoStep{}, false
			}
			st := uireg.RepoStep{Label: str(t, "label"), Command: str(t, "command"), Busy: str(t, "busy")}
			if a, ok := t["args"].(script.Table); ok {
				st.Args = registry.Args(a)
			}
			return st, st.Label != "" && st.Command != "" && r.a.bindable(st.Command, st.Args) == nil
		}
	}
	if fn == nil {
		r.a.own(r.a.Host.Contribute(l))
		return nil
	}
	l.Parts = func(project, dir string) []uireg.StatePart {
		out, ok := r.a.contributed(l.ContributionKind(), l.Name, fn, project, dir)
		if !ok || len(out) == 0 {
			return nil
		}
		list, _ := out[0].([]any)
		var parts []uireg.StatePart
		for _, it := range list {
			if t, ok := it.(script.Table); ok && str(t, "text") != "" {
				dot, _ := t["dot"].(bool)
				parts = append(parts, uireg.StatePart{Text: str(t, "text"), Style: str(t, "style"), Dot: dot})
			}
		}
		return parts
	}
	r.a.own(r.a.Host.Contribute(l))
	return nil
}

//oriel:api name=start cap=ui
type Start struct{ a *APIs }

//oriel:api doc="Add an action to the head of Home › Now: { name, icon, title, desc, command, args, order (50 by default), link, note, shown, unlisted }. It's a button with its key, its desc in its tooltip, dimmed while the command isn't available, and listed only while shown = fn() returns true, when there's a shown. link = true lists it after the actions, only while its command is available. note = fn() is its figure, beside its title. unlisted = true draws nothing: only its command's keys work on Home with no directory open, which keeps other keys out."
func (s Start) Add(spec script.Table, where string) error {
	e := uireg.StartEntry{Name: str(spec, "name"), Icon: str(spec, "icon"), Title: str(spec, "title"), Desc: str(spec, "desc"),
		Command: str(spec, "command"), Order: 50, Source: where}
	if e.Name == "" || e.Command == "" {
		return fmt.Errorf("a start entry needs a name and a command")
	}
	if a, ok := spec["args"].(script.Table); ok {
		e.Args = registry.Args(a)
	}
	if o, ok := spec["order"].(float64); ok {
		e.Order = int(o)
	}
	e.Link, _ = spec["link"].(bool)
	e.Unlisted, _ = spec["unlisted"].(bool)
	if fn, ok := spec["shown"].(*script.Fn); ok {
		e.Shown = func() bool { return s.a.truthy(e.ContributionKind(), e.Name, fn) }
	}
	if fn, ok := spec["note"].(*script.Fn); ok {
		e.Note = func() string {
			out, ok := s.a.contributed(e.ContributionKind(), e.Name, fn)
			if !ok || len(out) == 0 || out[0] == nil {
				return ""
			}
			return fmt.Sprint(out[0])
		}
	}
	s.a.own(s.a.Host.Contribute(e))
	return nil
}

//oriel:api name=home cap=ui
type Home struct{ a *APIs }

//oriel:api doc="Add a section to Home, the window's place for what no session owns, or replace one by its name (a built-in's: now, reviews, tickets, jobs, repos, stats, usage, plugins, settings, perf): { name, title, icon, order (50 by default), group, count, note, build, command, key_mode }. It's listed down Home's column, and build = fn(ctx) returns the oriel.ui nodes it draws in Home's main area while it's chosen; ctx is a view's. count = fn() returns how many there want you, and the theme token of its pill; note = fn() is dim text at its right when there's no count. group = 'oriel' lists it below, with Oriel's own (Plugins, Settings). home.open { section = name } brings Home to the front on it, and so does command (a plugin's own, which does that), whose keys then work anywhere on Home. key_mode is its keys while it shows."
func (h Home) Section(spec script.Table, where string) error {
	build, _ := spec["build"].(*script.Fn)
	s := uireg.HomeSection{Name: str(spec, "name"), Title: str(spec, "title"), Icon: str(spec, "icon"), Order: 50, Group: str(spec, "group"),
		Command: str(spec, "command"), KeyMode: str(spec, "key_mode"), Source: where}
	if s.Name == "" || s.Title == "" || build == nil {
		return fmt.Errorf("a Home section needs a name, a title and a build function")
	}
	if s.Group != "" && s.Group != uireg.GroupOriel {
		return fmt.Errorf("a Home section's group is %q or none, not %q", uireg.GroupOriel, s.Group)
	}
	if o, ok := spec["order"].(float64); ok {
		s.Order = int(o)
	}
	kind := s.ContributionKind()
	if fn, ok := spec["count"].(*script.Fn); ok {
		s.Count = func() (int, string) {
			out, ok := h.a.contributed(kind, s.Name, fn)
			if !ok || len(out) == 0 {
				return 0, ""
			}
			tone := ""
			if len(out) > 1 && out[1] != nil {
				tone = fmt.Sprint(out[1])
			}
			return int(num(out[0])), tone
		}
	}
	if fn, ok := spec["note"].(*script.Fn); ok {
		s.Note = func() string {
			out, ok := h.a.contributed(kind, s.Name, fn)
			if !ok || len(out) == 0 || out[0] == nil {
				return ""
			}
			return fmt.Sprint(out[0])
		}
	}
	s.Build = func(c *ui.Ctx, vc uireg.ViewCtx) {
		out, ok := h.a.contributed(kind, s.Name, build, h.a.viewCtx(vc))
		if ok && len(out) > 0 {
			buildView(c, out[0], h.a)
		}
	}
	h.a.own(h.a.Host.Contribute(s))
	return nil
}

//oriel:api name=overview cap=ui
type Overview struct{ a *APIs }

//oriel:api doc="Add a panel to the project overview's cards: { name, title, order (50 by default), repos = true, dirs = true, compute = fn(dir) }. compute returns rows, each { label, value }, and runs on the app's loop, so keep it quick."
func (o Overview) Add(spec script.Table, where string) error {
	fn, _ := spec["compute"].(*script.Fn)
	p := uireg.OverviewPanel{Name: str(spec, "name"), Title: str(spec, "title"), Order: 50, Repos: true, Dirs: true, Source: where}
	if p.Name == "" || fn == nil {
		return fmt.Errorf("an overview panel needs a name and a compute function")
	}
	if o, ok := spec["order"].(float64); ok {
		p.Order = int(o)
	}
	if v, ok := spec["repos"].(bool); ok {
		p.Repos = v
	}
	if v, ok := spec["dirs"].(bool); ok {
		p.Dirs = v
	}
	p.Compute = func(ctx registry.Ctx, dir string) (ui.Node, error) {
		type result struct {
			v   any
			err error
		}
		got := make(chan result, 1)
		o.a.Host.Do(func() {
			out, err := o.a.VM.Call(fn, dir)
			var v any
			if len(out) > 0 {
				v = out[0]
			}
			got <- result{v, err}
		})
		select {
		case r := <-got:
			if r.err != nil {
				return nil, r.err
			}
			return rowsNode(r.v), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	o.a.own(o.a.Host.Contribute(p))
	return nil
}

// rowsNode draws a panel's rows: { { label, value }, … }.
func rowsNode(v any) ui.Node {
	var rows []ui.Node
	list, _ := v.([]any)
	for _, x := range list {
		if r, ok := x.(script.Table); ok {
			rows = append(rows, ui.RowNode(ui.TextNode(fmt.Sprint(r["label"])), ui.TextNode("  "+fmt.Sprint(r["value"]))))
		}
	}
	return ui.ColumnNode(rows...)
}
