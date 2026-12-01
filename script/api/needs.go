package api

import (
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/script"
	"github.com/liamg/oriel/ui"
)

//oriel:api name=needs cap=ui
type Needs struct{ a *APIs }

//oriel:api doc="Adds an item to the queue of what needs you (the title bar's pill, ⌘J, a session tab's peek), or replaces the one with its id: { id, type, title, sub (its row's second line), group (agents, bus, codehost (a pull request's activity; github is taken as it) or sandbox: its filter), mine, session, icon, tone (a theme token), kicker, detail, code, note, banner (on its own at the top of the window while it waits), prompt (in the middle of the window, one at a time, while its session is in front and once typing pauses; its tab calls for you while it is behind), expires (seconds from now: a countdown ring), body (oriel.ui nodes under its text, or fn() returning them: choices, a field to type an answer), actions = { { label, key, primary, command, args, run = fn() } }, go = { command, args } or fn() }. An action runs its command or its function and answers the item: it leaves the queue. go lands where the item is answered: ⌘J and the queue's rows run it."
func (i Needs) Add(item script.Table, where string) error {
	f := &fields{t: item, what: "the queue's item"}
	c := uireg.NeedsItem{ID: f.str("id"), Type: f.str("type"), Title: f.str("title"), Sub: f.str("sub"), Group: f.str("group"),
		Session: f.str("session"), Icon: f.str("icon"), Tone: f.str("tone"), Kicker: f.str("kicker"), Detail: f.str("detail"),
		Code: f.str("code"), Note: f.str("note"), Created: time.Now()}
	c.Mine, c.Banner, c.Prompt = f.boolean("mine"), f.boolean("banner"), f.boolean("prompt")
	expires, _ := f.number("expires")
	if err := f.err(); err != nil {
		return err
	}
	if u := i.a.Host.UI(); u != nil {
		c.Created = u.Now() // expires counts from the window's clock, as oriel.now does
	}
	if c.ID == "" || c.Title == "" {
		return errors.New("an item of the queue needs an id and a title")
	}
	if c.Group == "github" {
		c.Group = uireg.GroupCodeHost
	}
	if expires > 0 {
		c.Expires = c.Created.Add(time.Duration(expires * float64(time.Second)))
	}
	switch o := item["go"].(type) {
	case *script.Fn:
		c.Go = func() { i.a.callback(item, "go") }
	case script.Table:
		cmd, args := str(o, "command"), registry.Args{}
		if a, ok := o["args"].(script.Table); ok {
			args = registry.Args(a)
		}
		c.Go = func() { i.a.run(cmd, args) }
	}
	acts, _ := item["actions"].([]any)
	for _, v := range acts {
		t, ok := v.(script.Table)
		if !ok {
			continue
		}
		af := &fields{t: t, what: "the queue's item's action"}
		a := uireg.NeedsAction{Label: af.str("label"), Key: af.str("key"), Command: af.str("command"), Primary: af.boolean("primary")}
		if err := af.err(); err != nil {
			return err
		}
		if args, ok := t["args"].(script.Table); ok {
			a.Args = registry.Args(args)
		}
		id, cmd, args := c.ID, a.Command, a.Args
		run, _ := t["run"].(*script.Fn)
		a.Run = func() {
			if run != nil {
				i.a.callback(t, "run")
			} else if cmd != "" {
				i.a.run(cmd, args)
			}
			_ = i.Remove(id)
		}
		c.Actions = append(c.Actions, a)
	}
	if body, ok := item["body"]; ok && body != nil {
		c.Body = func(cx *ui.Ctx) {
			v := body
			if fn, ok := body.(*script.Fn); ok {
				out, err := i.a.VM.Call(fn)
				if v = nil; len(out) > 0 {
					v = out[0]
				}
				if err != nil {
					v = script.Table{"type": "text", "text": "✕ " + err.Error(), "style": "error"}
				}
			}
			cx.Column(nil, ui.Style{W: ui.Flex(1), Gap: 6}, func(cx *ui.Ctx) { build(cx, v, i.a) })
		}
	}
	i.a.mu.Lock()
	defer i.a.mu.Unlock()
	if i.a.needs == nil {
		i.a.needs = &luaNeeds{}
		i.a.owned = append(i.a.owned, i.a.Host.Contribute(uireg.NeedsSource{Name: "lua:" + i.a.Plugin.ID, Items: i.a.needs.list, Source: where}))
	}
	i.a.needs.put(c)
	i.a.Host.Redraw()
	return nil
}

//oriel:api doc="Takes the queue's item id away: it's been answered, or no longer needs you."
func (i Needs) Remove(id string) error {
	i.a.mu.Lock()
	in := i.a.needs
	i.a.mu.Unlock()
	if in != nil {
		in.drop(id)
		i.a.Host.Redraw()
	}
	return nil
}

// luaNeeds is a VM's items in the queue.
type luaNeeds struct {
	mu    sync.Mutex
	items []uireg.NeedsItem
}

func (in *luaNeeds) put(c uireg.NeedsItem) {
	in.mu.Lock()
	defer in.mu.Unlock()
	if j := slices.IndexFunc(in.items, func(x uireg.NeedsItem) bool { return x.ID == c.ID }); j >= 0 {
		c.Created = in.items[j].Created
		in.items[j] = c
		return
	}
	in.items = append(in.items, c)
}

func (in *luaNeeds) drop(id string) {
	in.mu.Lock()
	defer in.mu.Unlock()
	in.items = slices.DeleteFunc(in.items, func(x uireg.NeedsItem) bool { return x.ID == id })
}

func (in *luaNeeds) list() []uireg.NeedsItem {
	in.mu.Lock()
	defer in.mu.Unlock()
	return slices.Clone(in.items)
}
