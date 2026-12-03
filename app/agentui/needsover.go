package agentui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// typingPause is how long typing must stop before a banner comes over the window, so it doesn't cover the text being
// written or catch a key meant for it.
const typingPause = 1200 * time.Millisecond

// overlay is what's over the window: a banner on its own at the top, then a dialog or the prompt up in the middle,
// then the queue's popover and the ⌘J switcher.
func (x *Needs) overlay(c *ui.Ctx) {
	var banner, dialog []*needsRow
	for _, r := range x.queue(nil) {
		k := r.item.Key()
		switch {
		case x.isPutOff(k):
		case r.item.Dialog:
			r.shown = cmp.Or(r.shown, c.Now()) // a dialog answers what was just done: it shows at once
			dialog = append(dialog, r)
		case r.item.Banner && !r.item.Prompt:
			if r.shown.IsZero() {
				if last := c.LastTyped(); !last.IsZero() && c.Now().Sub(last) < typingPause {
					c.WakeAt(last.Add(typingPause))
					continue
				}
				r.shown = c.Now()
			}
			banner = append(banner, r)
		}
	}
	if len(banner) > 0 {
		top := widget.AreaFloat(c, widget.AreaTop, render.Point{X: .5, Y: 1}, render.Point{X: .5}, render.Point{Y: 10})
		c.Column("banner", ui.Style{W: ui.Px(440), Gap: 8, Z: ui.LayerToast, Float: top, Role: ui.RoleGroup, Label: "Needs you now"}, func(c *ui.Ctx) {
			for _, r := range banner {
				k := r.item.Key()
				c.Box(k, ui.Style{W: ui.Flex(1)}, func(c *ui.Ctx) {
					x.draw(c, r, uireg.ItemPlace{Over: true, TakeFocus: r.item.TakesKeys, Dismiss: func() { _ = x.dismiss(k) }})
				})
			}
		})
	}
	if len(dialog) > 0 {
		x.mu.Lock()
		x.prompted = ""
		x.mu.Unlock()
		x.dialog(c, dialog[0])
	} else if p := x.prompt(c); p != nil {
		x.promptDialog(c, p)
	}
	x.popover(c)
	x.switcherView(c)
}

// dialog draws a Dialog item in the middle of the window; closing it dismisses it.
func (x *Needs) dialog(c *ui.Ctx, r *needsRow) {
	k := r.item.Key()
	if widget.Dialog(c, "dialog", widget.DialogOpts{Label: cmp.Or(r.item.Kicker, r.item.Title), Help: needsHelp + "#dialogs"}, func(c *ui.Ctx) {
		c.Box(k, ui.Style{W: ui.Flex(1)}, func(c *ui.Ctx) { x.draw(c, r, uireg.ItemPlace{Over: true}) })
	}) {
		_ = x.dismiss(k)
	}
}

// prompt is the Prompt item up in the middle of the window now, if any: the first waiting for the session in front
// (or none), not put off, once no key has gone down for the pause; at once if none has since the session came to
// the front or a prompt was last up, as the keys that answered that one were its, not typing. Coming to the front
// brings back the session's prompts that were put off.
func (x *Needs) prompt(c *ui.Ctx) *needsRow {
	now := c.Now()
	focus := x.h.State().Focus
	rows := x.gather()
	x.mu.Lock()
	if focus != x.front {
		x.front, x.frontAt = focus, now
		for _, r := range rows {
			if r.item.Prompt && r.item.Session == string(focus) {
				delete(x.putOff, r.item.Key())
			}
		}
	}
	frontAt, promptUp, raise := x.frontAt, x.promptUp, x.raise == focus
	var next *needsRow
	for _, r := range rows {
		if !r.item.Prompt || x.putOff[r.item.Key()] || r.item.Session != "" && r.item.Session != string(focus) {
			continue
		}
		if next == nil || !r.shown.IsZero() && next.shown.IsZero() {
			next = r
		}
	}
	x.prompted = ""
	if next == nil {
		x.batch = nil
	}
	x.mu.Unlock()
	if next == nil {
		return nil
	}
	if next.shown.IsZero() {
		last, pause := c.LastKey(), x.promptPause()
		if !raise && !last.IsZero() && last.After(frontAt) && last.After(promptUp) && now.Sub(last) < pause {
			c.WakeAt(last.Add(pause))
			return nil
		}
		next.shown = now
	}
	x.mu.Lock()
	x.promptUp, x.prompted, x.raise = now, next.item.Key(), ""
	x.mu.Unlock()
	return next
}

// queued is where prompt r is in its session's queue: its place, and how many there are, counting those answered
// since none waited. One put off leaves it.
func (x *Needs) queued(r *needsRow) (n, of int) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.batch = slices.DeleteFunc(x.batch, func(b batched) bool { return x.putOff[b.key] || b.session != r.item.Session })
	for _, k := range x.order {
		row := x.rows[k]
		if row.item.Prompt && row.item.Session == r.item.Session && !x.putOff[k] && !slices.ContainsFunc(x.batch, func(b batched) bool { return b.key == k }) {
			x.batch = append(x.batch, batched{k, row.item.Session})
		}
	}
	return slices.IndexFunc(x.batch, func(b batched) bool { return b.key == r.item.Key() }) + 1, len(x.batch)
}

func (x *Needs) promptPause() time.Duration {
	d, _ := registry.Option[time.Duration](x.h.Options(), PromptPauseOption, registry.At{})
	return d
}

// promptDialog draws a Prompt item in the middle of the window over a scrim, its keys answering it; closing it puts
// it off.
func (x *Needs) promptDialog(c *ui.Ctx, r *needsRow) {
	k := r.item.Key()
	n, of := x.queued(r)
	place := uireg.ItemPlace{Over: true, TakeFocus: true, Dismiss: func() { _ = x.dismiss(k) }, Prompt: true, N: n, Of: of}
	o := widget.DialogOpts{Label: cmp.Or(r.item.Title, r.item.Kicker), Help: needsHelp + "#prompts", Width: widget.PromptWidth(c)}
	if widget.Dialog(c, "prompt", o, func(c *ui.Ctx) {
		c.Box(k, ui.Style{W: ui.Flex(1)}, func(c *ui.Ctx) { x.draw(c, r, place) })
	}) {
		_ = x.dismiss(k)
	}
}

// face is an item with no Draw of its own: its fields in an action card, its actions running their commands.
func (x *Needs) face(c *ui.Ctx, it uireg.NeedsItem, p uireg.ItemPlace) {
	th := c.Theme()
	o := widget.ActionCardOpts{Kicker: it.Kicker, Title: it.Title, Detail: it.Detail, Code: it.Code, Note: it.Note, Tone: toneOf(th, it),
		Help: needsHelp + "#items", Dismiss: p.Dismiss != nil, TakeFocus: p.TakeFocus}
	switch {
	case p.UnderRow && it.Detail != "": // its row says what it is and whose: the card leads with what it says
		o.Title, o.Detail = it.Detail, ""
	case p.UnderRow: // nor does it repeat the row's title
		o.Label, o.Title = it.Title, ""
	case (p.Over || p.Listed) && o.Kicker == "" && it.Session != "":
		if s, ok := x.h.State().Session(core.SessionID(it.Session)); ok {
			o.Kicker = s.Name() + " · " + strings.ReplaceAll(it.Type, "-", " ")
		}
	}
	if !it.Expires.IsZero() {
		now := c.Now()
		o.Left = max(it.Expires.Sub(now), 0)
		o.Countdown = max(it.Expires.Sub(it.Created), o.Left)
		if it.Created.IsZero() {
			o.Countdown = max(2*time.Minute, o.Left)
		}
		if o.Left > 0 {
			c.WakeAt(now.Add(o.Left % time.Second).Add(time.Millisecond))
		}
	}
	for _, a := range it.Actions {
		o.Actions = append(o.Actions, widget.CardAction{Label: a.Label, Key: a.Key, Primary: a.Primary})
	}
	var res widget.ActionCardResult
	if p.Prompt {
		res = promptFace(c, it, o, p)
	} else {
		res = widget.ActionCard(c, "card", o, it.Body)
	}
	if res.Dismissed && p.Dismiss != nil {
		p.Dismiss()
	}
	if res.Action < 0 {
		return
	}
	x.runAction(it.Actions[res.Action])
}

// runAction runs an item's action: its Run, else its command.
func (x *Needs) runAction(a uireg.NeedsAction) {
	if a.Run != nil {
		registry.IgnorePanic(a.Run)
		return
	}
	if a.Command != "" {
		kit.RunOrNotify(x.h, "agentui", a.Command, a.Args)
	}
}

// actionButtons are an item's actions as buttons in a line, the primary one filled.
func (x *Needs) actionButtons(c *ui.Ctx, it uireg.NeedsItem) {
	c.Row("actions", ui.Style{Gap: 6, Cross: ui.Center}, func(c *ui.Ctx) {
		for i, a := range it.Actions {
			if widget.Button(c, i, a.Label, widget.ButtonOpts{Primary: a.Primary, Help: needsHelp + "#items"}) {
				x.runAction(a)
			}
		}
	})
}

// promptFace is a Prompt item with no Draw of its own as a prompt: its detail and code as the prompt's detail, its
// actions as its answers.
func promptFace(c *ui.Ctx, it uireg.NeedsItem, o widget.ActionCardOpts, p uireg.ItemPlace) widget.ActionCardResult {
	po := widget.PromptCardOpts{Kicker: o.Kicker, Title: o.Title, Where: o.Detail, Tone: o.Tone, Help: o.Help, Dismiss: o.Dismiss, TakeFocus: p.TakeFocus}
	if p.Of > 0 {
		po.Count = fmt.Sprintf("%d of %d", p.N, p.Of)
	}
	for _, l := range strings.Split(it.Code, "\n") {
		if it.Code != "" {
			po.Detail = append(po.Detail, widget.PromptLine{Text: l})
		}
	}
	for _, a := range it.Actions {
		po.Options = append(po.Options, widget.PromptOption{Key: a.Key, Label: a.Label})
	}
	po.Where = kit.JoinParts(o.Detail, it.Note)
	res := widget.PromptCard(c, "card", po)
	return widget.ActionCardResult{Action: res.Option, Dismissed: res.Dismissed}
}
