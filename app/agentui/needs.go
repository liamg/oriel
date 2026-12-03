package agentui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/services"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// The queue of what needs you: every NeedsSource's items, oldest first. The title bar's pill counts them and opens
// them; ⌘J goes to the first, and holding ⌘ walks them in the switcher; a session's tab peeks at its own. A prompt
// comes up in the middle while its session is in front, a security-key touch on its own at the top, a dialog in the
// middle. What you're ignoring on purpose, you snooze.
const (
	NeedsKeyMode    = "needs"
	SwitcherKeyMode = "needs-switcher"
	needsHelp       = "shell/needs"
)

// PromptPauseOption is how long no key must go down before a Prompt item comes up.
const PromptPauseOption = "needs.prompt_pause"

var (
	tNeedsPill   = theme.Declare("needs.pill", "status.needs_you")
	tNeedsRowSel = theme.DeclareOn("needs.row.selected", "alpha(accent, 6%)", "bg.raised")
)

// needsFilters are the queue's filters: their labels, and the items each lets through.
var needsFilters = []struct {
	label string
	keep  func(uireg.NeedsItem) bool
}{
	{"All", func(uireg.NeedsItem) bool { return true }},
	{"Me", func(c uireg.NeedsItem) bool { return c.Mine }},
	{"Agents", func(c uireg.NeedsItem) bool { return c.Group == uireg.GroupAgents }},
	{"Bus", func(c uireg.NeedsItem) bool { return c.Group == uireg.GroupBus }},
	{"PRs", func(c uireg.NeedsItem) bool { return c.Group == uireg.GroupCodeHost }},
	{"Sandbox", func(c uireg.NeedsItem) bool { return c.Group == uireg.GroupSandbox }},
}

// Needs is the queue: what waits on you from every source, and where each is answered.
type Needs struct {
	kit.Disposer
	h plugin.Host

	mu      sync.Mutex
	rows    map[string]*needsRow // by item key, while its source gives it
	order   []string             // item keys, as first seen
	putOff  map[string]bool      // prompts put off until their session next comes to the front, dialogs dismissed
	snoozed map[string]snooze
	pop     needsPopover
	sw      switcher

	front    core.SessionID // the session in front as the overlay last saw it
	frontAt  time.Time      // when it came to the front, on the UI's clock
	promptUp time.Time      // when a prompt was last up, on the UI's clock
	prompted string         // the prompt up in the last frame, by key; "" for none
	raise    core.SessionID // a session whose prompts come up at once, the pause skipped: asked for with needs.prompt.open
	// batch are the prompts of the session in front since none waited, answered ones too: "2 of 3".
	batch []batched
	// gathered is gather's last answer, for the frame and state it was read in: a frame asks it many times.
	gathered struct {
		frame int
		seq   uint64
		rows  []*needsRow
	}
}

// needsRow is an item as the queue last had it.
type needsRow struct {
	item  uireg.NeedsItem
	seen  time.Time
	shown time.Time // when it first came up over the window: once typing paused
}

func (r *needsRow) when() time.Time {
	if !r.item.Created.IsZero() {
		return r.item.Created
	}
	return r.seen
}

// batched is a prompt counted in its session's queue: by key, and its session's, kept once it's answered.
type batched struct{ key, session string }

// snooze is how long an item is put aside for: until a time, or until it says something else.
type snooze struct {
	until time.Time // zero: until it changes
	says  string    // what it said as it was snoozed
}

func (x *Needs) Manifest() plugin.Manifest { return plugin.Manifest{ID: "needs"} }

func (x *Needs) Activate(_ context.Context, h plugin.Host) error {
	x.h = h
	x.rows, x.putOff, x.snoozed = map[string]*needsRow{}, map[string]bool{}, map[string]snooze{}
	for _, c := range x.commands() {
		x.Add(h.Command(c))
	}
	for _, k := range x.keymaps() {
		x.Add(h.Keymap(k))
	}
	for _, cmd := range []string{"needs.next", "needs.open"} { // the queue's keys work on the start view too
		x.Add(h.Contribute(uireg.StartEntry{Name: cmd, Command: cmd, Unlisted: true}))
	}
	x.Add(h.Contribute(registry.KeyLayer{Name: "needs-switcher", Mode: SwitcherKeyMode, Active: x.switching}))
	x.Add(h.View(kit.OverlayPrefix+"needs", uireg.ViewFunc(func(uireg.ViewCtx) ui.Node {
		return &ui.Func{Key: "needs", Fn: x.overlay}
	})))
	x.Add(h.View(kit.WaitingView, uireg.ViewFunc(func(vc uireg.ViewCtx) ui.Node {
		return &ui.Func{Key: "waiting", Fn: func(c *ui.Ctx) { x.waiting(c, vc) }}
	})))
	x.Add(h.Contribute(registry.Service{Name: services.NeedsService, Impl: needsService{x}}))
	x.Add(h.Contribute(uireg.TabPeek{Name: "needs", Order: 10, Draw: x.peek}))
	x.Add(h.Contribute(x.nowNeeds()))
	x.Add(h.Option(registry.OptionSpec{Name: PromptPauseOption, Type: registry.Duration, Default: 3 * time.Second, Scopes: registry.ScopeUser,
		Validate: func(v any) error {
			if v.(time.Duration) < 0 {
				return fmt.Errorf("a pause can't be negative")
			}
			return nil
		},
		Help: "How long no key must go down before a prompt (an agent's permission) comes up in the middle of the window, so it never takes a key meant for what you're typing. 0 shows it at once."}))
	x.Add(h.Contribute(uireg.Indicator{Name: "needs", Slot: uireg.SlotTitleBar, Global: true, Order: 80, Help: needsHelp + "#pill",
		Build: func(registry.Ctx) (ui.Node, error) { return &ui.Func{Key: "needs", Fn: x.pill}, nil }}))
	return nil
}

func (x *Needs) keymaps() []registry.Keymap {
	return []registry.Keymap{
		{Mode: "global", Keys: "<D-j>", Command: "needs.next", Desc: "Next thing that needs you"},
		{Mode: "global", Keys: "<D-I>", Command: "needs.open", Desc: "What needs you"},
		{Mode: NeedsKeyMode, Keys: "j", Command: "needs.select.next", Desc: "Next"},
		{Mode: NeedsKeyMode, Keys: "<Down>", Command: "needs.select.next", Desc: "Next"},
		{Mode: NeedsKeyMode, Keys: "k", Command: "needs.select.prev", Desc: "Before"},
		{Mode: NeedsKeyMode, Keys: "<Up>", Command: "needs.select.prev", Desc: "Before"},
		{Mode: NeedsKeyMode, Keys: "<CR>", Command: "needs.go.run", Desc: "Go where it's answered"},
		{Mode: NeedsKeyMode, Keys: "z", Command: "needs.snooze.set", Desc: "Snooze it until it changes"},
		{Mode: NeedsKeyMode, Keys: "Z", Command: "needs.snooze.set", Args: registry.Args{"for": "1h"}, Desc: "Snooze it for an hour"},
		{Mode: SwitcherKeyMode, Keys: "<Down>", Command: "needs.next", Desc: "Next"},
		{Mode: SwitcherKeyMode, Keys: "<Up>", Command: "needs.prev", Desc: "Before"},
		{Mode: SwitcherKeyMode, Keys: "<CR>", Command: "needs.switcher.confirm", Desc: "Go there"},
		{Mode: SwitcherKeyMode, Keys: "<Esc>", Command: "needs.switcher.cancel", Desc: "Stay here"},
	}
}

func (x *Needs) commands() []registry.Command {
	popOpen := func(registry.Args) bool { x.mu.Lock(); defer x.mu.Unlock(); return x.pop.open }
	return []registry.Command{
		{ID: "needs.open", Grant: registry.Open, Title: "Show what needs you, from every session and source, oldest first; or hide it",
			Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error { x.togglePopover(); return nil }},
		{ID: "needs.next", Grant: registry.Open, Title: "Go to the next thing that needs you, in any session; held with ⌘, walk the queue. {except} skips a session's",
			Args: []registry.Arg{registry.StringArg("except")}, Run: func(_ registry.Ctx, a registry.Args) error { return x.next(a.String("except"), 1) }},
		{ID: "needs.prev", Grant: registry.Open, Title: "In the switcher, the thing before", Available: func(registry.Args) bool { return x.switching() },
			Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error { return x.next("", -1) }},
		{ID: "needs.switcher.confirm", Grant: registry.Open, Title: "Go to the thing selected in the switcher", Available: func(registry.Args) bool { return x.switching() },
			Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error { x.switchGo(); return nil }},
		{ID: "needs.switcher.cancel", Grant: registry.Open, Title: "Close the switcher and stay where you are", Available: func(registry.Args) bool { return x.switching() },
			Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error { x.switchCancel(); return nil }},
		{ID: "needs.select.next", Grant: registry.Open, Title: "The queue's next item", Available: popOpen, Args: registry.NoArgs,
			Run: func(registry.Ctx, registry.Args) error { x.move(1); return nil }},
		{ID: "needs.select.prev", Grant: registry.Open, Title: "The queue's item before", Available: popOpen, Args: registry.NoArgs,
			Run: func(registry.Ctx, registry.Args) error { x.move(-1); return nil }},
		{ID: "needs.go.run", Grant: registry.Open, Title: "Go where the queue's selected item, or {id} (source/id), is answered",
			Args: []registry.Arg{registry.StringArg("id")}, Run: func(_ registry.Ctx, a registry.Args) error { return x.goTo(x.target(a.String("id"))) }},
		{ID: "needs.snooze.set", Grant: registry.Open, Title: "Snooze the queue's selected item, or {id}: until it changes, or {for} a while (1h, 4h, tomorrow); it comes back on its own",
			Args: []registry.Arg{registry.StringArg("for"), registry.StringArg("id")}, Run: func(_ registry.Ctx, a registry.Args) error {
				return x.snooze(x.target(a.String("id")), a.String("for"))
			}},
		{ID: "needs.snooze.clear", Grant: registry.Open, Title: "Bring back {id}, or every snoozed item, into the queue",
			Args: []registry.Arg{registry.StringArg("id")}, Run: func(_ registry.Ctx, a registry.Args) error { x.wake(a.String("id")); return nil }},
		{ID: "needs.prompt.open", Grant: registry.Open, Title: "Bring up the prompts waiting in session {id}, or the one in front, at once, those put off too",
			Args: []registry.Arg{registry.StringArg("id")}, Run: func(_ registry.Ctx, a registry.Args) error {
				return x.raisePrompts(core.SessionID(a.String("id")))
			}},
		{ID: "needs.dismiss", Grant: registry.Open, Title: "Put off what's over the window: {id} (source/id), or the prompt up; a prompt comes back when its session next comes to the front",
			Args: []registry.Arg{registry.StringArg("id")}, Run: func(_ registry.Ctx, a registry.Args) error {
				id := a.String("id")
				if id == "" {
					x.mu.Lock()
					id = x.prompted
					x.mu.Unlock()
				}
				if id == "" {
					return errors.New("nothing is over the window")
				}
				return x.dismiss(id)
			}},
	}
}

// gather reads every source again: new items join the rows, and those a source no longer gives leave them. An item
// for a session that's archived (ended) or gone waits on no one: it's left out, whichever source gave it.
func (x *Needs) gather() []*needsRow {
	st := x.h.State()
	frame := -1
	if u := x.h.UI(); u != nil {
		frame = u.Frames()
	}
	x.mu.Lock()
	g := x.gathered
	x.mu.Unlock()
	if frame >= 0 && g.rows != nil && g.frame == frame && g.seq == st.Seq {
		return slices.Clone(g.rows)
	}
	kept := map[core.SessionID]bool{}
	for _, se := range st.Sessions {
		kept[se.ID] = !se.Archived
	}
	items := slices.DeleteFunc(uireg.NeedsItems(x.h), func(it uireg.NeedsItem) bool {
		return it.Session != "" && !kept[core.SessionID(it.Session)]
	})
	now := kit.WindowNow(x.h)
	x.mu.Lock()
	defer x.mu.Unlock()
	live := map[string]bool{}
	for _, it := range items {
		k := it.Key()
		live[k] = true
		r := x.rows[k]
		if r == nil {
			r = &needsRow{seen: now}
			x.rows[k] = r
			x.order = append(x.order, k)
		}
		r.item = it
	}
	x.order = slices.DeleteFunc(x.order, func(k string) bool {
		if live[k] {
			return false
		}
		delete(x.rows, k)
		delete(x.putOff, k)
		delete(x.snoozed, k)
		return true
	})
	out := make([]*needsRow, 0, len(x.order))
	for _, k := range x.order {
		out = append(out, x.rows[k])
	}
	slices.SortStableFunc(out, func(a, b *needsRow) int { return a.when().Compare(b.when()) })
	x.gathered.frame, x.gathered.seq, x.gathered.rows = frame, st.Seq, out
	return slices.Clone(out)
}

// asleep says r is snoozed now: until a time not yet come, or until it says something else, which it doesn't.
func (x *Needs) asleep(r *needsRow, now time.Time) bool {
	z, ok := x.snoozed[r.item.Key()]
	if !ok {
		return false
	}
	if z.until.IsZero() {
		return z.says == r.item.Says()
	}
	return now.Before(z.until)
}

// queue is what waits on you now, oldest first: every row not snoozed, filtered by keep (nil: every one).
func (x *Needs) queue(keep func(uireg.NeedsItem) bool) []*needsRow {
	rows := x.gather()
	now := kit.WindowNow(x.h)
	x.mu.Lock()
	defer x.mu.Unlock()
	var out []*needsRow
	for _, r := range rows {
		if !x.asleep(r, now) && (keep == nil || keep(r.item)) {
			out = append(out, r)
		}
	}
	return out
}

// sleeping are the snoozed rows, oldest first.
func (x *Needs) sleeping() []*needsRow {
	rows := x.gather()
	now := kit.WindowNow(x.h)
	x.mu.Lock()
	defer x.mu.Unlock()
	var out []*needsRow
	for _, r := range rows {
		if x.asleep(r, now) {
			out = append(out, r)
		}
	}
	return out
}

// target is the row id names (source/id), else the popover's selected one; nil for none.
func (x *Needs) target(id string) *needsRow {
	x.mu.Lock()
	if id == "" {
		id = x.pop.sel
	}
	x.mu.Unlock()
	for _, r := range x.gather() {
		if r.item.Key() == id {
			return r
		}
	}
	return nil
}

// snooze puts r aside: until it changes, or for a while ("1h", "4h", "tomorrow" for nine tomorrow morning).
func (x *Needs) snooze(r *needsRow, howLong string) error {
	if r == nil {
		return errors.New("snooze what? Nothing is selected")
	}
	now := kit.WindowNow(x.h)
	z := snooze{says: r.item.Says()}
	switch howLong {
	case "", "change":
	case "tomorrow":
		y, m, d := now.AddDate(0, 0, 1).Date()
		z.until = time.Date(y, m, d, 9, 0, 0, 0, now.Location())
	default:
		dur, err := time.ParseDuration(howLong)
		if err != nil || dur <= 0 {
			return fmt.Errorf("snooze for how long? %q isn't 1h, 4h or tomorrow", howLong)
		}
		z.until = now.Add(dur)
	}
	x.mu.Lock()
	x.snoozed[r.item.Key()] = z
	if x.pop.sel == r.item.Key() {
		x.pop.sel = ""
	}
	x.mu.Unlock()
	x.h.Redraw()
	return nil
}

// wake brings id back into the queue; "" brings back every snoozed item.
func (x *Needs) wake(id string) {
	x.mu.Lock()
	if id == "" {
		x.snoozed = map[string]snooze{}
	} else {
		delete(x.snoozed, id)
	}
	x.mu.Unlock()
	x.h.Redraw()
}

// goTo lands where r is answered: its Go; else its session, where a prompt comes up; else the queue, open on it.
func (x *Needs) goTo(r *needsRow) error {
	if r == nil {
		return errors.New("nothing needs you")
	}
	x.mu.Lock()
	x.pop.open = false
	x.mu.Unlock()
	switch it := r.item; {
	case it.Go != nil:
		return registry.RecoverAsError(func() error { it.Go(); return nil })
	case it.Session != "":
		x.mu.Lock()
		delete(x.putOff, it.Key())
		x.mu.Unlock()
		return x.h.Run(context.Background(), "session.focus", registry.Args{"id": it.Session})
	}
	x.mu.Lock()
	x.pop.open, x.pop.sel = true, r.item.Key()
	x.mu.Unlock()
	return nil
}

// dismiss puts off a prompt or a banner until its session next comes to the front, or dismisses a dialog, telling
// its source.
func (x *Needs) dismiss(k string) error {
	x.gather()
	x.mu.Lock()
	r := x.rows[k]
	if r == nil {
		x.mu.Unlock()
		return fmt.Errorf("nothing %q is waiting", k)
	}
	x.putOff[k] = true
	fn := r.item.Dismissed
	x.mu.Unlock()
	if fn != nil {
		registry.IgnorePanic(fn)
	}
	return nil
}

func (x *Needs) isPutOff(k string) bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.putOff[k]
}

// needsService is the queue as services.Needs.
type needsService struct{ x *Needs }

func (s needsService) Count(session string) (int, string) { return s.x.Count(session) }
func (s needsService) Waiting() int                       { return len(s.x.queue(nil)) }
func (s needsService) Outside(sessions []string) int {
	return len(s.x.queue(func(it uireg.NeedsItem) bool { return it.Session == "" || !slices.Contains(sessions, it.Session) }))
}
func (s needsService) Calling(session string) (string, string, bool) {
	return s.x.Calling(session)
}
func (s needsService) Next(except string) (string, string, bool) {
	for _, r := range s.x.queue(nil) {
		if r.item.Session != except || except == "" {
			return r.item.Session, r.item.Title, true
		}
	}
	return "", "", false
}

// Count is how many items wait in session, snoozed ones left out, and the tone of the first: its tab's badge.
func (x *Needs) Count(session string) (n int, tone string) {
	for _, r := range x.queue(nil) {
		if r.item.Session == session {
			if n == 0 {
				tone = r.item.Tone
			}
			n++
		}
	}
	return n, tone
}

// Calling says a Prompt item waits in session while another is in front: the newest's key, and its tone.
func (x *Needs) Calling(session string) (key, tone string, ok bool) {
	if session == "" || core.SessionID(session) == x.h.State().Focus {
		return "", "", false
	}
	for _, r := range x.gather() {
		if r.item.Prompt && r.item.Session == session {
			key, tone, ok = r.item.Key(), r.item.Tone, true
		}
	}
	return key, tone, ok
}

// draw draws a row's item where p says: its own Draw, or its face.
func (x *Needs) draw(c *ui.Ctx, r *needsRow, p uireg.ItemPlace) {
	if r.item.Draw != nil {
		draw := r.item.Draw
		if err := registry.RecoverAsError(func() error { draw(c, "card", p); return nil }); err != nil {
			c.Text("err", r.item.Title+": "+err.Error(), widget.MonoFont(10, c.Theme().C(theme.Error)))
		}
		return
	}
	x.face(c, r.item, p)
}

// toneOf is an item's colour: its Tone, else the accent.
func toneOf(th *theme.Resolved, it uireg.NeedsItem) render.Color {
	if tone, ok := th.Color(it.Tone); ok {
		return tone
	}
	return th.C(theme.Accent)
}
