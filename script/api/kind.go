package api

import (
	"cmp"
	"encoding/json"
	"fmt"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/script"
)

// luaKind is oriel.session.kind's spec as a SessionKind, its functions run in the VM.
func luaKind(a *APIs, name string, spec script.Table) (registry.Kind, error) {
	if name == "" {
		return registry.Kind{}, fmt.Errorf("a session kind needs a name")
	}
	k := registry.Kind{KindSpec: core.KindSpec{Kind: core.Kind(name), Title: cmp.Or(str(spec, "title"), name), Desc: str(spec, "desc"),
		About: str(spec, "about"), From: core.From(str(spec, "from")), Pack: cmp.Or(str(spec, "pack"), name),
		Worktrees:  core.Worktrees(cmp.Or(str(spec, "worktrees"), string(core.WorktreesNow))),
		PromptFile: str(spec, "prompt_file"), AgentGate: str(spec, "agent_gate"), Order: 100, Tone: str(spec, "tone")}, GateNames: plugin.Strings(spec["gates"])}
	k.NeedsRepo, _ = spec["needs_repo"].(bool)
	k.Launcher, _ = spec["launcher"].(bool)
	if o, ok := spec["order"].(float64); ok {
		k.Order = int(o)
	}
	for _, c := range plugin.Strings(spec["can"]) {
		k.Caps = append(k.Caps, core.Capability(c))
	}
	if l, ok := spec["layout"].(script.Table); ok {
		k.Layout = layoutOf(l)
	}
	if fn, ok := spec["layout"].(*script.Fn); ok {
		k.LayoutFunc = func(se core.SessionState) core.KindLayout {
			out, err := a.VM.Call(fn, sessionTable(se))
			a.Host.Report(registry.KindView, "session.kind."+name, err)
			if err != nil || len(out) == 0 {
				return core.KindLayout{}
			}
			l, _ := out[0].(script.Table)
			return layoutOf(l)
		}
	}
	if fn, ok := spec["label"].(*script.Fn); ok {
		k.LabelFunc = func(se core.SessionState) string {
			out, err := a.VM.Call(fn, sessionTable(se))
			a.Host.Report(registry.KindView, "session.kind."+name, err)
			if err != nil || len(out) == 0 {
				return name
			}
			s, _ := out[0].(string)
			return cmp.Or(s, name)
		}
	}
	if fn, ok := spec["chips"].(*script.Fn); ok {
		k.ChipsFunc = func(se core.SessionState) []registry.Chip {
			out, err := a.VM.Call(fn, sessionTable(se))
			a.Host.Report(registry.KindView, "session.kind."+name, err)
			if err != nil || len(out) == 0 {
				return nil
			}
			return a.chipsOf(out[0])
		}
	}
	if fn, ok := spec["actions"].(*script.Fn); ok {
		k.ActionsFunc = func(se core.SessionState) []registry.SessionAction {
			out, err := a.VM.Call(fn, sessionTable(se))
			a.Host.Report(registry.KindView, "session.kind."+name, err)
			if err != nil || len(out) == 0 {
				return nil
			}
			return actionsOf(out[0])
		}
	}
	if fn, ok := spec["steps"].(*script.Fn); ok {
		k.StepsFunc = func(se core.SessionState) []registry.Step {
			out, err := a.VM.Call(fn, sessionTable(se))
			a.Host.Report(registry.KindView, "session.kind."+name, err)
			if err != nil || len(out) == 0 {
				return nil
			}
			return stepsOf(out[0])
		}
	}
	if fn, ok := spec["prepare"].(*script.Fn); ok {
		k.PrepareFunc = func(ctx registry.Ctx, sp *core.SessionSpec) error {
			out, err := a.callOnLoop(ctx, fn, script.Table{"kind": string(sp.Kind), "name": sp.Name, "title": sp.Title, "prompt": sp.Prompt,
				"ticket": sp.Ticket, "context": sp.Context, "branch": sp.Branch, "base": sp.Base, "pr": sp.PR})
			if err != nil || len(out) == 0 {
				return err
			}
			t, _ := out[0].(script.Table)
			for f, dst := range map[string]*string{"name": &sp.Name, "title": &sp.Title, "prompt": &sp.Prompt, "context": &sp.Context,
				"branch": &sp.Branch, "base": &sp.Base} {
				if v, ok := t[f].(string); ok {
					*dst = v
				}
			}
			return nil
		}
	}
	return k, nil
}

// layoutOf is a Lua { main, companion, drawer = { { command, args } }, drawer_open } as a kind's layout.
func layoutOf(l script.Table) core.KindLayout {
	calls := func(v any) []core.KindCall {
		var out []core.KindCall
		list, _ := v.([]any)
		for _, o := range list {
			if t, ok := o.(script.Table); ok && str(t, "command") != "" {
				out = append(out, core.KindCall{Command: str(t, "command"), Args: tableOf(t["args"])})
			}
		}
		return out
	}
	out := core.KindLayout{Main: calls(l["main"]), Companion: calls(l["companion"]), Drawer: calls(l["drawer"])}
	out.DrawerOpen, _ = l["drawer_open"].(bool)
	return out
}

// chipsOf are a Lua list of texts or { text, help, link, command, args } as chips; a command the plugin couldn't run
// itself is left off its chip.
func (a *APIs) chipsOf(v any) []registry.Chip {
	list, _ := v.([]any)
	var chips []registry.Chip
	for _, c := range list {
		switch c := c.(type) {
		case string:
			chips = append(chips, registry.Chip{Text: c})
		case script.Table:
			ch := registry.Chip{Text: str(c, "text"), Help: str(c, "help"), Link: str(c, "link")}
			if id, args := str(c, "command"), tableOf(c["args"]); id != "" && a.bindable(id, args) == nil {
				ch.Command, ch.Args = id, args
			}
			chips = append(chips, ch)
		}
	}
	return chips
}

// actionsOf are a Lua list of { label, command, args, primary, off, note, note_tone } as strip actions.
func actionsOf(v any) []registry.SessionAction {
	list, _ := v.([]any)
	var out []registry.SessionAction
	for _, it := range list {
		t, ok := it.(script.Table)
		if !ok || str(t, "label") == "" {
			continue
		}
		act := registry.SessionAction{Label: str(t, "label"), Command: str(t, "command"), Args: tableOf(t["args"]), Off: str(t, "off"),
			Note: str(t, "note"), NoteTone: str(t, "note_tone"), Help: str(t, "help")}
		act.Primary, _ = t["primary"].(bool)
		out = append(out, act)
	}
	return out
}

// stepsOf are a Lua list of { label, count, state, command, args, off } as lifecycle steps; state is done, current or
// ahead (the default).
func stepsOf(v any) []registry.Step {
	list, _ := v.([]any)
	var out []registry.Step
	for _, it := range list {
		t, ok := it.(script.Table)
		if !ok || str(t, "label") == "" {
			continue
		}
		st := registry.StepState(str(t, "state"))
		if st != registry.StepDone && st != registry.StepCurrent {
			st = registry.StepAhead
		}
		out = append(out, registry.Step{Label: str(t, "label"), Count: str(t, "count"), State: st, Command: str(t, "command"), Args: tableOf(t["args"]),
			Off: str(t, "off"), Help: str(t, "help")})
	}
	return out
}

// sessionTable is a session as Lua reads it: its fields, and its kind's own data under data.
func sessionTable(se core.SessionState) map[string]any {
	t := map[string]any{"id": string(se.ID), "name": se.Name, "kind": string(se.Kind), "status": string(se.Status), "prompt": se.Prompt,
		"ticket": se.Ticket, "branch": se.Branch, "dir": se.Dir, "archived": se.Archived, "started": se.Started}
	projects := make([]any, len(se.Projects))
	for i, p := range se.Projects {
		projects[i] = map[string]any{"name": p.Name, "dir": p.Dir, "repo": p.Repo, "branch": p.Branch, "primary": p.Primary}
	}
	t["projects"] = projects
	if d := se.Data(se.Kind); d != nil {
		var v any
		if b, err := json.Marshal(d); err == nil && json.Unmarshal(b, &v) == nil {
			t["data"] = v
		}
	}
	return t
}
