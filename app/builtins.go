package app

import (
	"cmp"
	"path/filepath"

	"github.com/liamg/oriel/app/github"
	"github.com/liamg/oriel/app/keys"
	"github.com/liamg/oriel/app/mirror"

	"github.com/liamg/oriel/app/assistant"

	"github.com/liamg/oriel/app/agentui"
	"github.com/liamg/oriel/app/dictation"
	"github.com/liamg/oriel/app/editor"
	"github.com/liamg/oriel/app/explain"
	"github.com/liamg/oriel/app/gitui"
	"github.com/liamg/oriel/app/help"
	"github.com/liamg/oriel/app/jobs"
	"github.com/liamg/oriel/app/lang"
	"github.com/liamg/oriel/app/linkpreview"
	"github.com/liamg/oriel/app/luaconfig"
	"github.com/liamg/oriel/app/navigator"
	"github.com/liamg/oriel/app/omnibox"
	"github.com/liamg/oriel/app/overview"
	"github.com/liamg/oriel/app/plugins"
	"github.com/liamg/oriel/app/repos"
	"github.com/liamg/oriel/app/review"
	appsessions "github.com/liamg/oriel/app/sessions"
	"github.com/liamg/oriel/app/settings"
	"github.com/liamg/oriel/app/shell"
	"github.com/liamg/oriel/app/ship"
	"github.com/liamg/oriel/app/spelling"
	"github.com/liamg/oriel/app/stats"
	"github.com/liamg/oriel/app/terminal"
	"github.com/liamg/oriel/app/themes"
	"github.com/liamg/oriel/app/tickets"
	"github.com/liamg/oriel/app/updates"
	"github.com/liamg/oriel/app/watches"
	"github.com/liamg/oriel/plugin"
)

// builtins are the window's built-in plugins, in the order they start: the shell's own (p) and the features'. They're
// made once and run as long as the app: what they keep per directory follows the window's (kit.WindowDir,
// p.DirState, DirChanged).
func (cfg Config) builtins(p shell.Parts) []plugin.Plugin {
	c := p.Config // the window's, as it starts
	dirState := func(name string) func() string { return func() string { return p.DirState(name) } }
	ed, gits := &editor.Editor{Files: c.Files, Clipboard: p.Clipboard, Tools: p.Tools}, &gitui.Git{}
	st, dictate := &stats.Stats{}, &dictation.Voice{Config: cfg.Voice}
	out := []plugin.Plugin{p.UI, p.Frames, &watches.Watches{Timing: cfg.WatchTiming}, &hostPlugin{Host: c.Host}}
	// The agent providers come before the plugins and config that may register their own under the same name.
	out = append(out, cfg.Agents...)
	return append(out, &editor.Languages{Dir: filepath.Join(c.ConfigDir, "languages")}, &themes.Themes{Dir: filepath.Join(c.ConfigDir, "themes")}, p.Layout, gits,
		&navigator.Navigator{DirState: p.DirState}, &gitui.Explorer{Git: gits}, p.Start, &overview.Overview{WorkDir: p.WorkDir}, &omnibox.Introspect{ConfigDir: c.ConfigDir}, p.StatusLine, &appsessions.SessionTabs{}, &appsessions.Strip{}, &appsessions.StartBox{}, &settings.About{Version: c.Version},
		&stats.HUD{}, &agentui.Needs{}, &omnibox.Omnibox{}, &omnibox.Picker{}, &keys.WhichKey{}, &plugins.Consent{}, &help.View{ConfigDir: c.ConfigDir}, p.Nav, &keys.Menus{},
		p.Notices, &lang.Problems{ConfigDir: c.ConfigDir}, &settings.ThemeEditor{Dir: filepath.Join(c.ConfigDir, "themes")},
		&explain.Presenter{}, ed, &editor.Markdown{Pictures: p.Pictures}, &editor.Images{}, p.Desktop, &editor.GitSigns{Editor: ed},
		&editor.Search{Editor: ed, Tools: p.Tools}, &lang.LSP{Version: c.Version, Logger: c.Logs.Logger, Servers: cfg.LanguageServers,
			InstallDir: filepath.Join(cmp.Or(cfg.DataDir, DefaultDataDir()), "lsp")},
		lang.TestsEntries(), &lang.Tests{StateFile: dirState("tests")}, lang.DebugEntries(),
		&lang.Debug{StateFile: dirState("debug"), Logger: c.Logs.Logger},
		&explain.Explain{}, &explain.Walkthrough{ConfigDir: c.ConfigDir},
		&terminal.Terminals{StateFile: dirState("terminals"), Clipboard: p.Clipboard},
		&settings.Settings{ConfigDir: c.ConfigDir}, &ship.CodeSites{}, &appsessions.Sessions{ConfigDir: c.ConfigDir},
		p.Quit, &settings.SandboxSettings{Backends: cfg.SandboxBackends}, &agentui.Console{}, &agentui.Permissions{},
		&appsessions.Workspace{}, st, &stats.Page{Stats: st}, &jobs.Jobs{}, &repos.Repos{}, &stats.Machine{Load: cfg.Load}, &stats.Perf{Load: cfg.Load},
		&updates.Update{Updates: cfg.Updates, StateDir: c.StateDir}, &settings.Prompts{ConfigDir: c.ConfigDir}, dictation.NewVoiceEntries(dictate), dictate,
		&assistant.Assistant{ConfigDir: c.ConfigDir, StateDir: c.StateDir, Tools: p.Tools}, &spelling.Spelling{}, &tickets.Tickets{}, &review.Reviews{}, &github.Host{Client: cfg.GitHubClient},
		&appsessions.Launcher{}, &agentui.Requests{}, &appsessions.Plan{}, &gitui.Diff{}, &ship.Ship{ConfigDir: c.ConfigDir}, &review.PRReview{},
		&linkpreview.LinkPreview{}, &appsessions.SessionsBoard{},
		&appsessions.End{}, &ship.AIReview{ConfigDir: c.ConfigDir}, &ship.Verify{ConfigDir: c.ConfigDir}, &mirror.Mirror{}, &settings.Secrets{},
		&luaconfig.Lua{Dir: c.ConfigDir}, &plugins.Catalog{GitHub: cfg.GitHub, ConfigDir: c.ConfigDir,
			DataDir: cmp.Or(cfg.DataDir, DefaultDataDir()), StateDir: c.StateDir, CacheDir: c.CacheDir, Bundled: cfg.Bundled, Self: cfg.Self},
	)
}
