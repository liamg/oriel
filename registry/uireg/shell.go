package uireg

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/ui"
)

// StartEntry is an action on the start view, dimmed while its command isn't available. A Link is a small
// link under the actions instead of a card, with its Note: a page and its headline figure.
type StartEntry struct {
	Name    string // unique among start entries: "session.new"
	Icon    string
	Title   string
	Desc    string
	Command string
	Args    registry.Args
	Order   int
	Link    bool
	// Unlisted isn't drawn: only its command's keys work on Home with no directory open, which keeps the others out.
	Unlisted bool
	Note     func() string // its figure, beside its title: "$96.40 this week"
	Shown    func() bool   // whether it's listed at all; nil always is
	Source   string
}

func (StartEntry) ContributionKind() string   { return "start.entry" }
func (e StartEntry) ContributionName() string { return e.Name }

// Listed says whether the entry is listed, asking its Shown.
func (e StartEntry) Listed() bool {
	if e.Shown == nil {
		return true
	}
	ok := false
	registry.IgnorePanic(func() { ok = e.Shown() })
	return ok
}

// StartEntries are the start view's actions that are shown, by Order.
func StartEntries(r registry.Contributions) []StartEntry {
	var out []StartEntry
	for _, e := range registry.ContributionsOf[StartEntry](r) {
		if e.Listed() {
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(a, b StartEntry) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), strings.Compare(a.Name, b.Name))
	})
	return out
}

// Place is a full-window page the window's history goes back and forward through (nav.back, nav.forward, the mouse's
// side buttons). The history is the session in front and the place showing, recorded whenever either changes.
type Place struct {
	Name    string      // unique among places: "home"
	Title   string      // what the history calls it
	Shown   func() bool // it's showing now
	Command string      // opens it
	Args    registry.Args
	Close   func() // puts it away
	// Within is where in it it shows now (Home's section), a stop of its own in the history: going back there runs
	// Command with Args and WithinArg set to it.
	Within    func() string
	WithinArg string
	Source    string
}

func (Place) ContributionKind() string   { return "place" }
func (p Place) ContributionName() string { return p.Name }

// PlaceByName is the place called name, or the place that name is a stop within ("home/reviews"); args open it
// there.
func PlaceByName(r registry.Contributions, name string) (p Place, args registry.Args, ok bool) {
	name, within, _ := strings.Cut(name, "/")
	for _, p := range registry.ContributionsOf[Place](r) {
		if p.Name != name {
			continue
		}
		args = registry.Args{}
		maps.Copy(args, p.Args)
		if within != "" && p.WithinArg != "" {
			args[p.WithinArg] = within
		}
		return p, args, true
	}
	return Place{}, nil, false
}

// ShownPlace is the place showing now, "" for none; ok is false while two are, as one opens over another.
func ShownPlace(r registry.Contributions) (name string, ok bool) {
	for _, p := range registry.ContributionsOf[Place](r) {
		shown := false
		if p.Shown != nil {
			registry.IgnorePanic(func() { shown = p.Shown() })
		}
		if !shown {
			continue
		}
		if name != "" {
			return "", false
		}
		name = p.Name
		if p.Within != nil {
			within := ""
			registry.IgnorePanic(func() { within = p.Within() })
			if within != "" {
				name += "/" + within
			}
		}
	}
	return name, true
}

// OverviewPanel is a panel on each card of the project overview: one card per repo or directory open.
// Compute runs off the app's loop, once per card and again when a repo's HEAD moves; the node it returns is drawn in
// the card, under Title.
type OverviewPanel struct {
	Name    string // unique among panels: "languages"
	Title   string
	Order   int
	Width   float32 // 0 shares the width the fixed ones leave
	Repos   bool    // on git repos' cards
	Dirs    bool    // on plain directories' cards
	Compute func(ctx registry.Ctx, dir string) (ui.Node, error)
	Source  string
}

func (OverviewPanel) ContributionKind() string   { return "overview.panel" }
func (p OverviewPanel) ContributionName() string { return p.Name }

// OverviewPanels are the overview's panels by Order.
func OverviewPanels(r registry.Contributions) []OverviewPanel {
	var out []OverviewPanel
	out = append(out, registry.ContributionsOf[OverviewPanel](r)...)
	slices.SortFunc(out, func(a, b OverviewPanel) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), strings.Compare(a.Name, b.Name))
	})
	return out
}

// SettingsSection is a section of the settings page that isn't options: listed with the options'
// sections by Name, its rows drawn by Build.
type SettingsSection struct {
	Name  string     // "secrets"
	Count func() int // the figure beside its name: how many are set; nil for none
	Build func(c *ui.Ctx)
	// Fill has it take the whole pane, unpadded and unscrolled, with no options under it: an editor of its own.
	Fill   bool
	Source string
}

func (SettingsSection) ContributionKind() string   { return "settings.section" }
func (s SettingsSection) ContributionName() string { return s.Name }

// SettingsSections are the settings page's own sections, by name.
func SettingsSections(r registry.Contributions) []SettingsSection {
	var out []SettingsSection
	out = append(out, registry.ContributionsOf[SettingsSection](r)...)
	slices.SortFunc(out, func(a, b SettingsSection) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// Indicator is a small live readout in a slot: the title bar's right, the status line's sides, the
// HUD's panels, a panel's own slot. What Build returns is kept and drawn until the indicator is built again: every
// Every, when one of the events named in On happens, or when it's refreshed (the hud.refresh command). A node that
// reads state as it's drawn (a ui.Func) is live without any of them.
type Indicator struct {
	Name  string // unique among indicators: "deploys"
	Slot  string // SlotTitleBar, SlotTitleBrand, SlotStatusLeft, SlotStatusRight, SlotHUD, or a slot a panel draws: SlotHUDToday, SlotNeedsFoot
	Order int    // in its slot, among the slot's views: title-bar.right.40-usage is 40
	// Title is a HUD panel's heading, Note what it says at the heading's right ("3 online"), and Span how many of the
	// HUD's four columns it takes (1 if 0). Help is its help page and anchor.
	Title, Help string
	Note        func() string
	Span        int
	Every       time.Duration
	On          []string // core event names that build it again: "MachineChanged"
	Build       func(ctx registry.Ctx) (ui.Node, error)
	Global      bool // it doesn't need a session: a Global frame (Home) draws it too
	// Shown says whether it's drawn now: a panel with nothing to show leaves its slot. Nil is always.
	Shown  func() bool
	Source string
}

// The slots indicators go in.
const (
	SlotTitleBar    = "title-bar.right"
	SlotTitleBrand  = "title-bar.brand" // the title bar's left, before the session tabs: the logo
	SlotStatusLeft  = "status-line.left"
	SlotStatusRight = "status-line.right"
	SlotHUD         = "hud"        // the HUD's panels
	SlotHUDToday    = "hud.today"  // under the HUD's Today panel: a plugin's lines
	SlotNeedsFoot   = "needs.foot" // the queue's foot: agentbus's presence
	// Home › Now's panels, each with its Title: across the top while no session is open (the start box), down its
	// main column (what needs you, your sessions), and beside that (tickets, today).
	SlotNowStart = "home.now.start"
	SlotNowMain  = "home.now"
	SlotNowSide  = "home.now.side"
)

// Indicators are the indicators in slot, by Order then name.
func Indicators(r registry.Contributions, slot string) []Indicator {
	var out []Indicator
	for _, i := range registry.ContributionsOf[Indicator](r) {
		if i.Slot != slot {
			continue
		}
		shown := true
		if i.Shown != nil {
			registry.IgnorePanic(func() { shown = i.Shown() })
		}
		if shown {
			out = append(out, i)
		}
	}
	slices.SortStableFunc(out, func(a, b Indicator) int { return cmp.Compare(a.Order, b.Order) })
	return out
}

func (Indicator) ContributionKind() string   { return "hud.indicator" }
func (t Indicator) ContributionName() string { return t.Name }

// PlaceShown says a place (a page) is showing over the layout.
func PlaceShown(r registry.Contributions) bool {
	name, ok := ShownPlace(r)
	return name != "" || !ok
}

// ClosePlaces puts away every place showing, as something else is put in front.
func ClosePlaces(r registry.Contributions) {
	for _, p := range registry.ContributionsOf[Place](r) {
		if p.Shown == nil || p.Close == nil {
			continue
		}
		shown := false
		registry.IgnorePanic(func() { shown = p.Shown() })
		if shown {
			registry.IgnorePanic(func() { p.Close() })
		}
	}
}

// HomeSection is a section of Home, the window's place for what no session owns: listed down Home's column with its
// count, and drawn in Home's main area while it's chosen. home.open with its name brings Home to the front on it.
type HomeSection struct {
	Name  string // unique among sections: "reviews"
	Title string // "Reviews"
	Icon  string // a built-in icon's name or a glyph
	Order int    // top to bottom in its group
	// Group is "" for what you do (Now, Reviews, Tickets…) or GroupOriel for Oriel's own (Plugins, Settings), below.
	Group string
	// Count is how many there want you, and the theme token of its badge; 0 for none. Note is dim at its right when
	// it has no count: "wk 71%".
	Count func() (n int, tone string)
	Note  func() string
	// Build draws the section in Home's main area. KeyMode is its keys while it's showing.
	Build   func(c *ui.Ctx, vc ViewCtx)
	KeyMode string
	// Command opens it ("reviews.open"): its keys work anywhere on Home, and its row's tooltip names them.
	Command string
	Source  string
}

// GroupOriel is the group of Home's sections that are Oriel's own: Plugins, Settings.
const GroupOriel = "oriel"

func (HomeSection) ContributionKind() string   { return "home.section" }
func (s HomeSection) ContributionName() string { return s.Name }

// HomeSections are Home's sections: the top group, then Oriel's, each by Order.
func HomeSections(r registry.Contributions) []HomeSection {
	var out []HomeSection
	out = append(out, registry.ContributionsOf[HomeSection](r)...)
	slices.SortStableFunc(out, func(a, b HomeSection) int {
		if a.Group != b.Group {
			return strings.Compare(a.Group, b.Group)
		}
		return cmp.Or(cmp.Compare(a.Order, b.Order), strings.Compare(a.Name, b.Name))
	})
	return out
}

// HomeSectionNamed is Home's section called name.
func HomeSectionNamed(r registry.Contributions, name string) (HomeSection, bool) {
	for _, s := range registry.ContributionsOf[HomeSection](r) {
		if s.Name == name {
			return s, true
		}
	}
	return HomeSection{}, false
}
