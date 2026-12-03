package kit

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
)

// The window's views, which a plugin may replace.
const (
	RootView       = "app.root"        // fills the window
	StatusLineView = "app.status-line" // along the bottom
	// TitleBarView is the bar across the top: the logo, the session tabs, and segments named title-bar.right.* (the
	// usage and bus indicators) at its right.
	TitleBarView = "app.title-bar"
	// StripView is the session strip under the title bar: the session in front's kind, name, facts and next step.
	StripView = "app.strip"
	// WaitingView is under the strip: what holds the session in front's agent until you answer it, and the way to it.
	WaitingView = "app.waiting"
	// The status line's segments are views named for their side and place: status-line.left.00-mode,
	// status-line.right.90-position. Any plugin adds one by registering a view so named; they sit in name order. A
	// segment with nothing to show builds no node, and takes no room.
	StatusLeft  = "status-line.left."
	StatusRight = "status-line.right."
	// NavigatorView is the navigator down a session's left edge: its tools, then its sections (requests, repos and
	// their files, a plan's docs). Wide, or folded to an icon strip.
	NavigatorView = "app.navigator"
	// EditorView is the editor pane's view id; each window is an instance of it, named by the window's id.
	EditorView = "editor"
	// OverviewView is the project overview, which the window shows with a directory or session open but no view in it.
	OverviewView = "app.overview"
	// OverviewPanelsView is a directory's overview panels alone, the directory its instance: the Repos page's stats.
	OverviewPanelsView = "app.overview-panels"
	// AgentConsoleView is a session's agent console.
	AgentConsoleView = "agent-console"
	// ConsoleSide prefixes the views a plugin adds to the agent console's right column.
	ConsoleSide = "agent-console.side."
	// RequestsView is the Requests list: every thread of the session in front, by where it stands.
	RequestsView = "requests"
	// RequestView is a thread's own tab: the request, its comments and the reply box.
	RequestView = "request"
	// TicketView is a ticket's own tab, its key the instance: its title, state, fields and description in full.
	TicketView = "ticket"
	// PermissionsView is what the session in front's sandboxed agent may do: the asks waiting on you, each gateway
	// tool and network rule in force with where it comes from, and every connection it made or tried.
	PermissionsView = "agent-permissions"
	// WorkspaceView is where the session's agent works: its sandbox, image and what it may do, as a tab in the session.
	WorkspaceView = "workspace"
	// ExplorerView is the Explorer: the work tree in three scopes, Changed, Uncommitted and All.
	ExplorerView = "explorer"
	// DiffView is a repo's branch diff: one instance per work tree.
	DiffView = "diff"
	// PlanDocsView is a planning session's plan documents.
	PlanDocsView = "plan-docs"
	// SearchView is project search.
	SearchView = "search"
	// TerminalView is a terminal: one instance per terminal.
	TerminalView = "terminal"
	// ReplaceView is a change to files shown as a diff before it's made, by Apply (edits.preview): a replace, a rename.
	ReplaceView = "search-replace"
)

// ViewSlots are the slots a view fills by its id: the slot's name, a dot, then the view's own name
// (status-line.left.00-mode, app.overlay.omnibox). Any other view id is a name alone. Names are kebab-case.
var ViewSlots = []string{"app", "app.overlay", "status-line.left", "status-line.right", "title-bar.right", "agent-console.side",
	"diff.top", "diff.header", "diff.side", "diff.right"}

// DiffHeader is the prefix of the views a diff's header shows at its right.
const DiffHeader = "diff.header."

// WindowNow is the window's clock, a test's fixed one; before there's a window, the registry's, the same clock. A
// zero time would date a wait begun then from long ago: its loading state would show at once and keep the result
// back for its least time on screen, on a clock a test only moves on purpose.
func WindowNow(h plugin.Host) time.Time {
	if u := h.UI(); u != nil {
		return u.Now()
	}
	return h.Clock().Now()
}

// The diff's view prefixes: DiffTop views pinned across its top (a review's brief), DiffSide views beside the changed
// files (authorship), DiffRight views in a column at the right (a second opinion's findings).
const (
	DiffTop   = "diff.top."
	DiffSide  = "diff.side."
	DiffRight = "diff.right."
)

// SidebarArgs are a command's args as the sidebar runs it: a view docked on the left opens alone and fixed, so the
// dock shows one panel at a time.
func SidebarArgs(command string, a registry.Args) registry.Args {
	if !strings.HasPrefix(command, "view.") || a.String("place") != "dock" || a.String("edge") != "left" {
		return a
	}
	a = maps.Clone(a)
	a["alone"], a["fixed"] = true, true
	return a
}

// ThemeNames are the registered themes' names, sorted.
func ThemeNames(h registry.Registry) []string {
	srcs := h.Themes()
	var out []string
	for _, src := range srcs {
		if !slices.Contains(out, src.Name()) {
			out = append(out, src.Name())
		}
	}
	slices.Sort(out)
	return out
}
