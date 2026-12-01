package sessions

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/draw"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/internal/words"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// SessionsKeyMode is Home › Sessions' keys.
const SessionsKeyMode = "home.sessions"

const (
	sessionsSection = "sessions"
	sessionsHelp    = "shell/home#all-sessions"
	columnW         = 268
)

// statusGroup is a column of the board, and a group of the list: the statuses it holds.
type statusGroup struct {
	name     string
	statuses []core.Status
}

var statusGroups = []statusGroup{
	{"Needs you", []core.Status{core.StatusNeedsYou, core.StatusPermission}},
	{"Working", []core.Status{core.StatusWorking}},
	{"CI", []core.Status{core.StatusCI}},
	{"In review", []core.Status{core.StatusReviewer}},
	{"Quiet", []core.Status{core.StatusQuiet, core.StatusOff, ""}},
}

// groupOf is the group a status is in.
func groupOf(st core.Status) string {
	for _, g := range statusGroups {
		if slices.Contains(g.statuses, st) {
			return g.name
		}
	}
	return "Quiet"
}

// SessionsBoard is Home › Sessions: every session, as a board of columns by status or a list, filtered by name, repo,
// kind or status; the archived ones folded at the list's foot.
type SessionsBoard struct {
	kit.Disposer
	h        plugin.Host
	list     bool
	filter   string
	ask      bool            // the filter takes focus when next drawn
	folded   map[string]bool // the board's columns and the list's groups folded to their counts
	archived bool            // the list's archived sessions unfolded
}

func (x *SessionsBoard) Manifest() plugin.Manifest { return plugin.Manifest{ID: "sessions-board"} }

func (x *SessionsBoard) Activate(_ context.Context, h plugin.Host) error {
	x.h, x.folded = h, map[string]bool{}
	x.Add(h.Contribute(uireg.HomeSection{Name: sessionsSection, Title: "Sessions", Icon: "sessions", Order: 30, KeyMode: SessionsKeyMode,
		Command: "sessions.open", Build: func(c *ui.Ctx, _ uireg.ViewCtx) { x.page(c) },
		Count: func() (int, string) {
			n := 0
			for _, s := range x.h.State().Sessions {
				if !s.Archived && groupOf(s.Status) == "Needs you" {
					n++
				}
			}
			return n, "status.needs_you"
		},
		Note: func() string {
			n := 0
			for _, s := range x.h.State().Sessions {
				if !s.Archived {
					n++
				}
			}
			return fmt.Sprint(n)
		}}))
	for _, c := range []registry.Command{
		{ID: "sessions.open", Grant: registry.Open, Title: "Bring Home to the front on Sessions: every session, as a board by status or a {view} board or list",
			Args: []registry.Arg{registry.StringArg("view")}, Run: func(ctx registry.Ctx, a registry.Args) error {
				switch a.String("view") {
				case "board":
					x.list = false
				case "list":
					x.list = true
				}
				return h.Run(ctx, "home.open", registry.Args{"section": sessionsSection})
			}},
		{ID: "sessions.filter", Grant: registry.Open, Title: "Filter Home's Sessions by name, repo, kind or status", Args: registry.NoArgs,
			Run: func(registry.Ctx, registry.Args) error { x.ask = true; return nil }},
		{ID: "sessions.view.toggle", Grant: registry.Open, Title: "Show Home's Sessions as a list, or as a board again", Args: registry.NoArgs,
			Run: func(registry.Ctx, registry.Args) error { x.list = !x.list; return nil }},
	} {
		x.Add(h.Command(c))
	}
	for _, k := range []registry.Keymap{
		{Mode: SessionsKeyMode, Keys: "/", Command: "sessions.filter", Desc: "Filter"},
		{Mode: SessionsKeyMode, Keys: "v", Command: "sessions.view.toggle", Desc: "Board or list"},
	} {
		x.Add(h.Keymap(k))
	}
	return nil
}

// sessions are the sessions the filter lets through: the archived ones, or the rest.
func (x *SessionsBoard) sessions(archived bool) []core.SessionState {
	var out []core.SessionState
	q := strings.ToLower(strings.TrimSpace(x.filter))
	for _, s := range x.h.State().Sessions {
		if s.Archived != archived || q != "" && !strings.Contains(x.haystack(s), q) {
			continue
		}
		out = append(out, s)
	}
	return out
}

// haystack is what the filter looks in: a session's name, repos, kind and status.
func (x *SessionsBoard) haystack(s core.SessionState) string {
	parts := []string{kit.Label(s), string(s.Kind), registry.Label(x.h, s), kit.StatusName(s.Status), groupOf(s.Status)}
	for _, p := range s.Projects {
		parts = append(parts, p.Name)
	}
	return strings.ToLower(strings.Join(parts, " "))
}

// page is the section: its head, then the board or the list.
func (x *SessionsBoard) page(c *ui.Ctx) {
	th := c.Theme()
	open := x.sessions(false)
	tabs, need, working := 0, 0, 0
	for _, s := range open {
		if slices.Contains(x.h.State().Tabs, s.ID) {
			tabs++
		}
		switch groupOf(s.Status) {
		case "Needs you":
			need++
		case "Working":
			working++
		}
	}
	c.Column("sessions", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Pad: ui.Insets{L: 24, R: 24, T: 20}, Gap: 16}, func(c *ui.Ctx) {
		c.Row("head", ui.Style{W: ui.Flex(1), Gap: 14, Cross: ui.Center}, func(c *ui.Ctx) {
			c.Text("t", "SESSIONS", ui.TextStyle{Font: typeset.FontSpec{Family: typeset.Display, Size: 18, Weight: typeset.SemiBold, Tracking: .08}, Color: th.C(theme.Fg)})
			c.Row("facts", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
				c.Text("t", fmt.Sprintf("%s · %d need you · %d working · %d in tabs", words.Counted(len(open), "session"), need, working, tabs),
					widget.MonoFont(10.5, th.C(theme.FgFaint)))
			})
			c.Row("filter", ui.Style{W: ui.Px(260)}, func(c *ui.Ctx) {
				r := widget.Input(c, "q", &x.filter, widget.InputOpts{Label: "Filter sessions", Placeholder: "⌕ filter by name, repo, kind, status  /",
					TakeFocus: x.ask, Help: sessionsHelp})
				x.ask = false
				if r.Cancelled {
					x.filter = ""
				}
			})
			view := 0
			if x.list {
				view = 1
			}
			if widget.Segmented(c, "view", []string{"board", "list"}, &view, widget.SegmentedOpts{Label: "Show sessions as", Help: sessionsHelp}) {
				x.list = view == 1
			}
		})
		if x.list {
			x.listView(c, open)
		} else {
			x.boardView(c, open)
		}
	})
}

// boardView is a column for each status group, its sessions newest first; a column's head folds it to its count.
func (x *SessionsBoard) boardView(c *ui.Ctx, open []core.SessionState) {
	th := c.Theme()
	now := c.Now()
	c.Row("board", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Gap: 14, ScrollX: true, Role: ui.RoleGroup, Label: "Sessions by status"}, func(c *ui.Ctx) {
		for _, g := range statusGroups {
			ss := inGroup(open, g)
			folded := x.folded[g.name]
			w := ui.Px(columnW)
			if folded {
				w = ui.Size{}
			}
			c.Column("col."+g.name, ui.Style{W: w, H: ui.Flex(1), Gap: 8, Role: ui.RoleList, Label: g.name}, func(c *ui.Ctx) {
				if widget.Clickable(c, "head", ui.Style{Dir: ui.Row, W: ui.Flex(1), Pad: ui.PadXY(2, 6), Gap: 7, Cross: ui.Center, Stroke: groupTone(th, g), Selected: folded,
					Label: fmt.Sprintf("%s, %d", g.name, len(ss)), Tooltip: "Fold the column to its count, or show it again", Help: sessionsHelp}, func(c *ui.Ctx) {
					c.Box("dot", ui.Style{W: ui.Px(7), H: ui.Px(7), Radius: 4, Fill: groupTone(th, g)}, nil)
					c.Text("t", strings.ToUpper(g.name), widget.KickerFont(th.C(theme.FgMuted)))
					c.Text("n", fmt.Sprint(len(ss)), widget.MonoFont(10, th.C(theme.FgFaint)))
				}).Clicked {
					x.folded[g.name] = !folded
				}
				widget.Rule(c, "rule")
				if folded {
					return
				}
				c.Column("cards", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Gap: 8, ScrollY: true}, func(c *ui.Ctx) {
					for _, s := range ss {
						x.boardCard(c, s, now)
					}
				})
			})
		}
	})
}

// listView is a group for each status, a row for each session, then the archived sessions, folded.
func (x *SessionsBoard) listView(c *ui.Ctx, open []core.SessionState) {
	th := c.Theme()
	now := c.Now()
	c.Column("list", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Gap: 4, ScrollY: true, Role: ui.RoleList, Label: "Sessions"}, func(c *ui.Ctx) {
		for _, g := range statusGroups {
			ss := inGroup(open, g)
			if len(ss) == 0 {
				continue
			}
			c.Row("g."+g.name, ui.Style{W: ui.Flex(1), Pad: ui.Insets{T: 10, B: 4}, Gap: 7, Cross: ui.Center}, func(c *ui.Ctx) {
				c.Box("dot", ui.Style{W: ui.Px(7), H: ui.Px(7), Radius: 4, Fill: groupTone(th, g)}, nil)
				c.Text("t", fmt.Sprintf("%s · %d", strings.ToUpper(g.name), len(ss)), widget.KickerFont(th.C(theme.FgMuted)))
			})
			for _, s := range ss {
				x.listRow(c, s, now)
			}
		}
		gone := x.sessions(true)
		if len(gone) == 0 {
			return
		}
		arrow := "▸"
		if x.archived {
			arrow = "▾"
		}
		if widget.Clickable(c, "archived", ui.Style{Dir: ui.Row, Pad: ui.Insets{T: 14, B: 4}, Gap: 7, Selected: x.archived, Label: "Archived sessions", Help: sessionsHelp},
			func(c *ui.Ctx) {
				c.Text("t", fmt.Sprintf("%s ARCHIVED · %d", arrow, len(gone)), widget.KickerFont(th.C(theme.FgFaint)))
			}).Clicked {
			x.archived = !x.archived
		}
		if x.archived {
			for _, s := range gone {
				x.listRow(c, s, now)
			}
		}
	})
}

// inGroup is the sessions in g, the newest first.
func inGroup(ss []core.SessionState, g statusGroup) []core.SessionState {
	var out []core.SessionState
	for _, s := range ss {
		if slices.Contains(g.statuses, s.Status) {
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b core.SessionState) int { return b.Created.Compare(a.Created) })
	return out
}

func groupTone(th *theme.Resolved, g statusGroup) render.Color {
	return th.C(kit.StatusTokens[g.statuses[0]])
}

// boardCard is a session on the board: its mark, name and kind, its tasks done, what it's on, and how far its tasks are.
func (x *SessionsBoard) boardCard(c *ui.Ctx, s core.SessionState, now time.Time) {
	th := c.Theme()
	edge := th.C(tCardLine)
	if groupOf(s.Status) == "Needs you" {
		edge = th.C(tCardCall)
	}
	done, all := tasksDone(s.Tasks)
	if widget.Clickable(c, s.ID, ui.Style{Dir: ui.Column, W: ui.Flex(1), Pad: ui.Pad(10), Gap: 6, Fill: th.C(tCard), Stroke: edge, Border: 1, Radius: 8,
		Label: kit.Label(s), Subject: kit.SessionSubject + string(s.ID), Help: sessionsHelp}, func(c *ui.Ctx) {
		c.Row("top", ui.Style{W: ui.Flex(1), Gap: 7, Cross: ui.Center}, func(c *ui.Ctx) {
			draw.StatusMark(c, "mark", s.Status, 9)
			c.Row("name", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
				c.Text("t", kit.Label(s), ui.TextStyle{Font: typeset.FontSpec{Family: typeset.UI, Size: 12.5, Weight: typeset.SemiBold}, Color: th.C(theme.Fg)})
			})
			widget.Chip(c, "kind", registry.Label(x.h, s), x.kindTone(th, s), sessionsHelp)
			if all > 0 {
				c.Text("tasks", fmt.Sprintf("%d/%d", done, all), widget.MonoFont(10, th.C(theme.FgFaint)))
			}
		})
		x.detail(c, s, now)
		if all > 0 {
			widget.ProgressBar(c, "progress", widget.ProgressOpts{Frac: float64(done) / float64(all), Height: 2, Tone: th.C(kit.StatusTokens[s.Status]),
				Label: fmt.Sprintf("%d of %s done", done, words.Counted(all, "task"))})
		}
	}).Clicked {
		kit.RunOrNotify(x.h, "sessions", "session.open", registry.Args{"id": string(s.ID)})
	}
}

// listRow is a session in the list: its mark, name, kind and what it's on, in a line.
func (x *SessionsBoard) listRow(c *ui.Ctx, s core.SessionState, now time.Time) {
	th := c.Theme()
	if widget.Clickable(c, s.ID, ui.Style{Dir: ui.Row, W: ui.Flex(1), Pad: ui.PadXY(8, 6), Gap: 10, Radius: 6, Cross: ui.Center, Role: ui.RoleListItem,
		Label: kit.Label(s), Subject: kit.SessionSubject + string(s.ID), Help: sessionsHelp}, func(c *ui.Ctx) {
		draw.StatusMark(c, "mark", s.Status, 9)
		c.Row("name", ui.Style{W: ui.Px(240), Clip: true}, func(c *ui.Ctx) {
			c.Text("t", kit.Label(s), widget.UIFont(12.5, th.C(theme.Fg)))
		})
		widget.Chip(c, "kind", registry.Label(x.h, s), x.kindTone(th, s), sessionsHelp)
		c.Row("detail", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { x.detail(c, s, now) })
	}).Clicked {
		kit.RunOrNotify(x.h, "sessions", "session.open", registry.Args{"id": string(s.ID)})
	}
}

// detail is what a session's on, in a line: what it asks, runs or last did.
func (x *SessionsBoard) detail(c *ui.Ctx, s core.SessionState, now time.Time) {
	th := c.Theme()
	tone := th.C(theme.FgFaint)
	if groupOf(s.Status) == "Needs you" {
		tone = th.C(kit.StatusTokens[s.Status])
	}
	c.Row("detail", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
		c.Text("t", kit.StatusDetail(s, now), widget.MonoFont(10.5, tone))
	})
}

func (x *SessionsBoard) kindTone(th *theme.Resolved, s core.SessionState) render.Color {
	if k, ok := registry.KindOf(x.h, s.Kind); ok {
		return kit.TokenColour(th, k.Spec().Tone, th.C(theme.Accent))
	}
	return th.C(theme.Accent)
}
