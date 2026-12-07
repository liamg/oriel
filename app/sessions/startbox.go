package sessions

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/sessionkit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// StartBoxKeyMode is the start box's keys while its field has focus.
const StartBoxKeyMode = "startbox"

const startBoxHelp = "shell/home#start"

// startBoxRepos is how many repos the box offers to tick; the launcher has the rest.
const startBoxRepos = 6

// ticketKey is a ticket's key typed alone: ENG-2240.
var ticketKey = regexp.MustCompile(`^[A-Z][A-Z0-9]+-[0-9]+$`)

// StartBox is Home › Now's start box while no session is open: what the agent should do, the kind and the repos.
// Start (⏎) starts it on the launcher's defaults, the launcher opening on what it still needs; Options… (⌥⏎) opens the
// launcher with it.
type StartBox struct {
	kit.Disposer
	h      plugin.Host
	prompt string
	kind   int
	repos  []core.RepoID
}

func (x *StartBox) Manifest() plugin.Manifest { return plugin.Manifest{ID: "start-box"} }

func (x *StartBox) Activate(_ context.Context, h plugin.Host) error {
	x.h = h
	shown := func(registry.Args) bool { return sessionkit.HasSessions(h) && len(h.State().Tabs) == 0 }
	for _, c := range []registry.Command{
		{ID: "home.start.run", Grant: registry.Open, Title: "Start the session Home's start box holds, opening the launcher on what it still needs",
			Available: shown, Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error { return x.run(true) }},
		{ID: "home.launcher.open", Grant: registry.Open, Title: "Open the launcher with what Home's start box holds", Available: shown, Args: registry.NoArgs,
			Run: func(registry.Ctx, registry.Args) error { return x.run(false) }},
	} {
		x.Add(h.Command(c))
	}
	x.Add(h.Keymap(registry.Keymap{Mode: StartBoxKeyMode, Keys: "<D-CR>", Command: "home.start.run", Desc: "Start"}))
	x.Add(h.Keymap(registry.Keymap{Mode: StartBoxKeyMode, Keys: "<M-CR>", Command: "home.launcher.open", Desc: "Options…"}))
	if !sessionkit.HasSessions(h) {
		return nil // no session host: nothing to start
	}
	x.Add(h.Contribute(uireg.Indicator{Name: "now.start", Slot: uireg.SlotNowStart, Title: "Start a session", Help: startBoxHelp,
		Note: func() string {
			if k := kit.BoundKey(h, "session.new", nil); k != "" {
				return k + " from anywhere"
			}
			return ""
		},
		Build: func(registry.Ctx) (ui.Node, error) { return &ui.Func{Key: "start-box", Fn: x.build}, nil }}))
	return nil
}

// kinds are the launcher's kinds that start from a prompt or a pull request: Work, Plan, Review PR.
func (x *StartBox) kinds() []core.KindSpec {
	return slices.DeleteFunc(LauncherKinds(registry.Kinds(x.h), ""), func(k core.KindSpec) bool { return !takesRepos(k) })
}

func (x *StartBox) build(c *ui.Ctx) {
	if !sessionkit.HasSessions(x.h) {
		return
	}
	th := c.Theme()
	kinds := x.kinds()
	x.kind = min(x.kind, max(len(kinds)-1, 0))
	c.Column("box", ui.Style{W: ui.Flex(1), Gap: 12, Pad: ui.Insets{T: 4}}, func(c *ui.Ctx) {
		r := widget.Input(c, "prompt", &x.prompt, widget.InputOpts{Label: "What should the agent do?", KeyMode: StartBoxKeyMode, Help: startBoxHelp,
			Files:       sessionkit.PastedFiles(x.h, ""),
			Placeholder: "What should the agent do? Describe a change, paste a ticket key like ENG-2240, or a PR link to review…"})
		if r.Submitted {
			kit.RunOrNotify(x.h, "start-box", "home.start.run", nil)
		}
		c.Row("fields", ui.Style{W: ui.Flex(1), Gap: 10, Cross: ui.Center, Wrap: true}, func(c *ui.Ctx) {
			if len(kinds) > 0 {
				titles := make([]string, len(kinds))
				for i, k := range kinds {
					titles[i] = k.Title
				}
				widget.Segmented(c, "kind", titles, &x.kind, widget.SegmentedOpts{Label: "Kind", Help: startBoxHelp})
			}
			x.repoChips(c)
			c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
			if widget.Button(c, "options", "Options…", widget.ButtonOpts{Key: kit.BoundKey(x.h, "home.launcher.open", nil), Help: startBoxHelp}) {
				kit.RunOrNotify(x.h, "start-box", "home.launcher.open", nil)
			}
			if widget.Button(c, "start", "Start", widget.ButtonOpts{Primary: true, Key: kit.BoundKey(x.h, "home.start.run", nil), Help: startBoxHelp}) {
				kit.RunOrNotify(x.h, "start-box", "home.start.run", nil)
			}
		})
		c.Text("hint", "a PR link starts a review · a ticket key starts from its ticket · the launcher's agent and sandbox",
			widget.MonoFont(10, th.C(theme.FgFaint)))
	})
}

// repoChips are the repos used last, to tick for the session.
func (x *StartBox) repoChips(c *ui.Ctx) {
	repos := slices.Clone(x.h.State().Repos)
	slices.SortStableFunc(repos, func(a, b core.Repo) int { return b.Used.Compare(a.Used) })
	c.Row("repos", ui.Style{Gap: 6, Cross: ui.Center, Wrap: true, Role: ui.RoleGroup, Label: "Repos"}, func(c *ui.Ctx) {
		for _, r := range repos[:min(len(repos), startBoxRepos)] {
			on := slices.Contains(x.repos, r.ID)
			if widget.ToggleChip(c, string(r.ID), string(r.ID), on, widget.ToggleChipOpts{Help: startBoxHelp}) {
				if on {
					x.repos = slices.DeleteFunc(x.repos, func(id core.RepoID) bool { return id == r.ID })
				} else {
					x.repos = append(x.repos, r.ID)
				}
			}
		}
	})
}

// run opens the launcher with what the box holds, starting it at once when start says so and nothing's missing.
func (x *StartBox) run(start bool) error {
	a := registry.Args{"start": start}
	if kinds := x.kinds(); x.kind < len(kinds) {
		a["kind"] = string(kinds[x.kind].Kind)
	}
	p := strings.TrimSpace(x.prompt)
	switch _, isPR := kit.Sites(x.h).URL(p); {
	case isPR && !strings.ContainsAny(p, " \n"):
		if i := slices.IndexFunc(x.kinds(), func(k core.KindSpec) bool { return startsFrom(k) == core.FromPR }); i >= 0 {
			a["kind"], a["pr"] = string(x.kinds()[i].Kind), p
		}
	case ticketKey.MatchString(p):
		a["ticket"] = p
	default:
		a["prompt"] = p
	}
	if len(x.repos) > 0 {
		var repos []any
		for _, r := range x.repos {
			repos = append(repos, string(r))
		}
		a["repos"] = repos
	}
	if err := x.h.Run(context.Background(), "session.new", a); err != nil {
		return err
	}
	if start {
		x.prompt = ""
	}
	return nil
}
