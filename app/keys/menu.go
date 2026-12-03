package keys

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"slices"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/layout"
	"github.com/liamg/oriel/ui/layout/panes"
	"github.com/liamg/oriel/ui/widget"
)

// Menus is the window's right-click menu: the menu items that apply where it was clicked, by group,
// then Help. Built-in entries are menu items like any plugin's.
type Menus struct {
	kit.Disposer
	h      plugin.Host
	target ui.ID
	at     registry.MenuCtx
	items  []registry.MenuItem
}

func (m *Menus) Manifest() plugin.Manifest { return plugin.Manifest{ID: "menus"} }

func (m *Menus) Activate(_ context.Context, h plugin.Host) error {
	m.h = h
	m.Add(h.View(kit.OverlayPrefix+"context-menu", uireg.ViewFunc(func(uireg.ViewCtx) ui.Node {
		return &ui.Func{Key: "context-menu", Fn: m.build}
	})))
	for _, it := range []registry.MenuItem{
		{Name: "editor.path.copy", Label: "Copy path", Group: "edit", Order: 10, When: registry.MenuWhen{View: kit.EditorView}, Source: "builtin:menus",
			Run: func(_ registry.Ctx, at registry.MenuCtx) error {
				kit.CopyText(m.h, at.File)
				return nil
			}},
		{Name: "pane.move", Label: "Move pane…", Key: "⌃W M", Group: "pane", Order: 90, When: registry.MenuWhen{View: "*"}, Source: "builtin:menus",
			Run: func(ctx registry.Ctx, at registry.MenuCtx) error {
				m.h.Layout().Show(layout.ViewRef{ID: at.View, Instance: at.Instance})
				return m.h.Run(ctx, "layout.menu.open", nil)
			}},
		{Name: "pane.close", Label: "Close", Group: "pane", Order: 91, When: registry.MenuWhen{View: "*"}, Source: "builtin:menus",
			Run: func(ctx registry.Ctx, at registry.MenuCtx) error {
				return m.h.Run(ctx, "view.close", registry.Args{"id": at.View, "instance": at.Instance, "project": at.Project})
			}},
		{Name: "page.text.copy", Label: "Copy", Group: "edit", Order: 1, When: registry.MenuWhen{Text: true}, Source: "builtin:menus",
			Run: func(_ registry.Ctx, at registry.MenuCtx) error {
				kit.CopyText(m.h, at.SelectedText)
				return nil
			}},
		{Name: "image.copy", Label: "Copy image", Group: "edit", Order: 5, When: registry.MenuWhen{Subject: widget.ImageSubject}, Source: "builtin:menus",
			Disabled: func(at registry.MenuCtx) string {
				if _, ok := at.Offer.(image.Image); !ok {
					return "no picture here"
				}
				return ""
			},
			Run: func(_ registry.Ctx, at registry.MenuCtx) error {
				img, ok := at.Offer.(image.Image)
				if !ok {
					return errors.New("no picture here to copy")
				}
				var b bytes.Buffer
				if err := png.Encode(&b, img); err != nil {
					return err
				}
				return kit.CopyImage(m.h, b.Bytes())
			}},
		fieldItem("field.cut", "Cut", 1, "cut", true),
		fieldItem("field.copy", "Copy", 2, "copy", true),
		fieldItem("field.paste", "Paste", 3, "paste", false),
		fieldItem("field.all.select", "Select all", 4, "select-all", false),
		m.closeTabs("tab.others.close", "Close Others", 92, func(i, at int) bool { return i != at }),
		m.closeTabs("tab.left.close", "Close to the Left", 93, func(i, at int) bool { return i < at }),
		m.closeTabs("tab.right.close", "Close to the Right", 94, func(i, at int) bool { return i > at }),
		m.closeTabs("tab.all.close", "Close All", 95, func(int, int) bool { return true }),
	} {
		m.Add(h.Contribute(it))
	}
	return nil
}

// fieldItem is a text field's menu item making edit op in it (widget.TextField); selected says it needs a selection,
// which a field of hidden text won't give.
func fieldItem(name, label string, order int, op string, selected bool) registry.MenuItem {
	field := func(at registry.MenuCtx) (widget.TextField, bool) { f, ok := at.Offer.(widget.TextField); return f, ok }
	return registry.MenuItem{Name: name, Label: label, Group: "edit", Order: order, When: registry.MenuWhen{Subject: widget.TextFieldSubject},
		Source: "builtin:menus",
		Disabled: func(at registry.MenuCtx) string {
			f, ok := field(at)
			switch {
			case !ok:
				return "no text field here"
			case selected && f.Secret():
				return "hidden"
			}
			if from, to := f.Selection(); selected && from == to {
				return "nothing selected"
			}
			return ""
		},
		Run: func(_ registry.Ctx, at registry.MenuCtx) error {
			f, ok := field(at)
			if !ok {
				return errors.New("no text field here")
			}
			f.Edit(op)
			return nil
		}}
}

// closeTabs is a tab's menu item closing the tabs beside it in its pane that close says to, by place.
func (m *Menus) closeTabs(name, label string, order int, close func(i, at int) bool) registry.MenuItem {
	return registry.MenuItem{Name: name, Label: label, Group: "pane", Order: order, When: registry.MenuWhen{View: "*", Help: panes.HelpTab},
		Source: "builtin:menus", Run: func(ctx registry.Ctx, at registry.MenuCtx) error {
			v := layout.ViewRef{ID: at.View, Instance: at.Instance, Project: at.Project}
			var tabs []layout.ViewRef
			for _, t := range m.h.Layout().All() {
				if t.ID == v.ID && t.Instance == v.Instance && t.Project == v.Project {
					if w := m.h.Layout().Find(t); w != nil {
						tabs = slices.Clone(w.Leaf.Tabs)
					}
					break
				}
			}
			i := slices.IndexFunc(tabs, func(t layout.ViewRef) bool { return t.ID == v.ID && t.Instance == v.Instance && t.Project == v.Project })
			for j, t := range tabs {
				if i >= 0 && close(j, i) {
					if err := m.h.Run(ctx, "view.close", registry.Args{"id": t.ID, "instance": t.Instance, "project": t.Project}); err != nil {
						return err
					}
				}
			}
			return nil
		}}
}

// where is what node t at p is in: the view whose tab it is, or else the pane's view (the smallest pane holding
// p), and what that view says is there. A popup or dialog over the panes is in none of them.
func (m *Menus) where(t ui.ID, p render.Point, help, subject string) registry.MenuCtx {
	at := registry.MenuCtx{Help: help, Subject: subject}
	if v, ok := m.h.PaneTab(t); ok {
		at.View, at.Instance, at.Project = v.ID, v.Instance, v.Project
	} else if m.h.UI().LayerOf(t) < ui.LayerPopup {
		best := float32(-1)
		for _, v := range m.h.Layout().Visible() {
			r, ok := m.h.PaneRect(v)
			if !ok || p.X < r.Min.X || p.X >= r.Max.X || p.Y < r.Min.Y || p.Y >= r.Max.Y {
				continue
			}
			if area := r.Dx() * r.Dy(); best < 0 || area < best {
				best, at.View, at.Instance, at.Project = area, v.ID, v.Instance, v.Project
			}
		}
		if at.View == "" {
			at.View, at.Instance, at.Project, _ = uireg.EdgeViewAt(m.h, p.X, p.Y) // the navigator's
		}
	}
	if view, ok := m.h.ViewByID(at.View); ok {
		if l, ok := uireg.As[registry.Located](view); ok {
			at.File, at.Selection = l.Location(at.Instance)
		}
	}
	return at
}

func (m *Menus) build(c *ui.Ctx) {
	u := m.h.UI()
	if u == nil {
		return
	}
	if t, p, ok := u.ContextClick(); ok {
		at := m.where(t, p, u.Help(t), u.SubjectAt(t, p))
		at.Offer, at.SelectedText = u.OfferAt(t, p), u.SelectedText()
		if items := registry.MenuItems(m.h, at); len(items) > 0 || at.Help != "" {
			m.target, m.at, m.items = t, at, items
		}
	}
	if m.target == 0 {
		return
	}
	var entries []widget.MenuItem
	var index []int // entries' items, -1 for a separator
	for i, it := range m.items {
		if i > 0 && it.Group != m.items[i-1].Group {
			entries, index = append(entries, widget.MenuItem{Separator: true}), append(index, -1)
		}
		e := widget.MenuItem{Label: it.Label, Shortcut: it.Key, Help: widget.ContextMenuHelp}
		if it.Disabled != nil {
			_ = registry.RecoverAsError(func() error { e.Detail = it.Disabled(m.at); return nil })
			e.Disabled = e.Detail != ""
		}
		entries = append(entries, e)
		index = append(index, i)
	}
	res := widget.ContextMenu(c, "context-menu", m.target, entries)
	if res.Chosen >= 0 && res.Chosen < len(index) && index[res.Chosen] >= 0 && !entries[res.Chosen].Disabled {
		m.run(m.items[index[res.Chosen]])
	}
	if !res.Open {
		m.target = 0
	}
}

func (m *Menus) run(it registry.MenuItem) {
	at, ctx := m.at, context.Background()
	err := registry.RecoverAsError(func() error {
		if it.Run != nil {
			return it.Run(ctx, at)
		}
		where := registry.Args{"view": at.View, "instance": at.Instance, "file": at.File, "subject": at.Subject}
		return m.h.Run(ctx, it.Command, registry.ContextArgs(m.h, it.Command, where, it.Args))
	})

	if err != nil {
		kit.NotifyFailure(m.h, core.Notice{ID: "menu." + it.Name, Source: it.Source, AutoClear: true}, fmt.Errorf("%s: %w", it.Label, err))
	}
}
