package assistant

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

const (
	sideFrom    = 760 // the least window width the panel shows at by itself
	sideDefault = 300
	sideMin     = 220
	chatMin     = 260 // the least the conversation keeps beside the panel; narrower, the panel takes its place
)

// What Ori may do with a tool: an act asks first, or is allowed outright; any tool can be off.
const (
	toolAsk   = "Ask"
	toolAllow = "Allow"
	toolOn    = "On"
	toolOff   = "Off"
)

// features are the options the panel switches, in order.
var features = []struct{ name, label string }{
	{"assistant.personality", "personality"},
	{"assistant.remarks", "remarks"},
	{"assistant.reads", "news reads"},
	{"assistant.brief", "morning brief"},
	{"assistant.prep", "review prep"},
	{"assistant.retro", "Friday retro"},
	{"assistant.catchup", "catch-up chips"},
	{"assistant.asides", "asides"},
	{"assistant.web", "web search"},
}

func (x *Assistant) settingsOptions() []registry.OptionSpec {
	return []registry.OptionSpec{
		{Name: "assistant.allow", Type: registry.List, Default: []string{}, Scopes: registry.ScopeUser,
			Help: "Tools Ori uses without asking first, by name (start_session, stop_session…)."},
		{Name: "assistant.deny", Type: registry.List, Default: []string{}, Scopes: registry.ScopeUser,
			Help: "Tools Ori isn't given, by name: it can't read or do what they would. Its next conversation goes without them."},
		{Name: "assistant.threads.expire", Type: registry.Int, Default: 24, Min: 0, Max: 720,
			Help: "Hours after which a thread Ori started that you never wrote in leaves its history; 0 keeps them."},
	}
}

func (x *Assistant) list(name string) []string {
	l, _ := registry.Option[[]string](x.h.Options(), name, registry.At{})
	return l
}

func (x *Assistant) int(name string) int {
	n, _ := registry.Option[int](x.h.Options(), name, registry.At{})
	return n
}

// withholds says Ori's agent isn't given tool.
func (x *Assistant) withholds(tool string) bool {
	return slices.Contains(x.list("assistant.deny"), tool)
}

// allowed says an act of tool needs no yes.
func (x *Assistant) allowed(tool string) bool {
	return slices.Contains(x.list("assistant.allow"), tool)
}

// toolMode is what Ori may do with t, and the modes it could have.
func (x *Assistant) toolMode(t registry.AgentTool) (string, []string) {
	modes := []string{toolOn, toolOff}
	if t.Confirm != nil {
		modes = []string{toolAsk, toolAllow, toolOff}
	}
	switch {
	case x.withholds(t.Name):
		return toolOff, modes
	case t.Confirm != nil && x.allowed(t.Name):
		return toolAllow, modes
	}
	return modes[0], modes
}

// setToolMode keeps what Ori may do with tool in assistant.allow and assistant.deny.
func (x *Assistant) setToolMode(tool, mode string) {
	put := func(name string, in bool) {
		l := slices.DeleteFunc(slices.Clone(x.list(name)), func(s string) bool { return s == tool })
		if in {
			l = append(l, tool)
		}
		x.setOption(name, l)
	}
	put("assistant.deny", mode == toolOff)
	put("assistant.allow", mode == toolAllow)
}

// sideShown says the window shows the panel: as the user last left it, else when the window is wide enough.
func (x *Assistant) sideShown() bool {
	switch x.topics.Side {
	case "shown":
		return true
	case "hidden":
		return false
	}
	return x.win.Rect.Dx() >= sideFrom
}

func (x *Assistant) showSide(show bool) {
	x.topics.Side = map[bool]string{true: "shown", false: "hidden"}[show]
	x.saveTopics()
}

func (x *Assistant) sideOpts(room float32) widget.SplitterOpts {
	return widget.SplitterOpts{Default: sideDefault, Min: sideMin, Max: room, After: true, Label: "Resize Ori's panel", Help: assistantHelp + "#panel"}
}

// sideSplitter is the line before the panel, dragged to resize it; its width is kept once it's let go.
func (x *Assistant) sideSplitter(c *ui.Ctx, room float32) {
	widget.Splitter(c, "side-split", &x.sideSplit, x.sideOpts(room))
	if !x.sideSplit.Dragging() && x.sideSplit.Size != x.topics.SideWidth {
		x.topics.SideWidth = x.sideSplit.Size
		x.saveTopics()
	}
}

// sideHead is the panel's title and its hide button.
func (x *Assistant) sideHead(c *ui.Ctx) {
	th := c.Theme()
	c.Row("side-head", ui.Style{W: ui.Flex(1), Cross: ui.Center}, func(c *ui.Ctx) {
		c.Text("t", "SETTINGS", widget.KickerFont(th.C(theme.FgFaint)))
		c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
		if widget.IconButton(c, "hide", "»", widget.IconButtonOpts{Label: "Hide Ori's panel", Help: assistantHelp + "#panel"}) {
			x.showSide(false)
		}
	})
}

// permissions are Ori's tools, each with what it may do with it.
func (x *Assistant) permissions(c *ui.Ctx, width float32, heading func(c *ui.Ctx, key any, s string)) {
	th := c.Theme()
	heading(c, "can", "PERMISSIONS")
	widget.Wrap(c, "never", "It never edits code, runs commands or posts anywhere.", width, widget.UIFont(11.5, th.C(theme.FgMuted)))
	tools := slices.DeleteFunc(registry.AgentToolsOfferedTo(x.h, kit.AssistantAgent, true), func(t registry.AgentTool) bool { return t.Name == "reply" })
	slices.SortStableFunc(tools, func(a, b registry.AgentTool) int { // what acts first, then what reads
		acts := func(t registry.AgentTool) int { return map[bool]int{true: 0, false: 1}[t.Confirm != nil] }
		return cmp.Compare(acts(a), acts(b))
	})
	for i, t := range tools {
		switch {
		case i == 0 && t.Confirm != nil:
			c.Text("acts", "What it asks you about first", widget.UIFont(11, th.C(theme.FgFaint)))
		case t.Confirm == nil && (i == 0 || tools[i-1].Confirm != nil):
			c.Box("reads-gap", ui.Style{H: ui.Px(4)}, nil)
			c.Text("reads", "What it reads, or just does", widget.UIFont(11, th.C(theme.FgFaint)))
		}
		mode, modes := x.toolMode(t)
		x.settingRow(c, "can."+t.Name, strings.ReplaceAll(t.Name, "_", " "), t.Desc, func(c *ui.Ctx) {
			i := slices.Index(modes, mode)
			if widget.Segmented(c, "mode", modes, &i, widget.SegmentedOpts{Label: "What Ori may do with " + t.Name, Help: assistantHelp + "#panel"}) {
				x.setToolMode(t.Name, modes[i])
			}
		})
	}
}

// featureRows switch what Ori does by itself.
func (x *Assistant) featureRows(c *ui.Ctx, heading func(c *ui.Ctx, key any, s string)) {
	heading(c, "features", "WHAT IT DOES BY ITSELF")
	for _, f := range features {
		on := x.bool(f.name)
		x.settingRow(c, f.name, f.label, f.name, func(c *ui.Ctx) {
			if widget.Toggle(c, "on", on, widget.ToggleOpts{Label: f.label, Help: assistantHelp + "#panel"}) {
				x.setOption(f.name, !on)
			}
		})
	}
}

// settingRow is a label, with tip on hover, and its control at the right.
func (x *Assistant) settingRow(c *ui.Ctx, key any, label, tip string, control func(c *ui.Ctx)) {
	th := c.Theme()
	c.Row(key, ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center, Tooltip: tip}, func(c *ui.Ctx) {
		c.Box("l", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
			c.Text("t", label, ui.TextStyle{Font: typeset.FontSpec{Family: typeset.Mono, Size: 11}, Color: th.C(theme.FgMuted)})
		})
		c.Box("c", ui.Style{Keep: true}, control)
	})
}

// expireTopics lets go the threads Ori started that the user never wrote in, assistant.threads.expire hours on,
// unless one is open or waits to be read.
func (x *Assistant) expireTopics(now time.Time) {
	hours := x.int("assistant.threads.expire")
	if hours <= 0 {
		return
	}
	for _, tp := range slices.Clone(x.topics.List) {
		if tp.Kind == "chat" || tp.ID == x.topics.open || x.waitingIn(tp.ID) || now.Sub(tp.Last) < time.Duration(hours)*time.Hour ||
			slices.ContainsFunc(tp.Lines, func(l topicLine) bool { return l.Mine }) {
			continue
		}
		x.deleteTopic(tp.ID)
	}
}
