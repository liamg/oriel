# Architecture

Oriel is one Go module (`github.com/liamg/oriel`) and one process per machine: the window, the renderer, the state
store and the session host all run together. Sessions are objects inside the host, reached by plain Go calls; there
are no per-session servers and no sockets between the UI and the host. Agents, builds and tests run in a sandbox per
workspace (a container or macOS's seatbelt), behind a gateway MCP server and an egress proxy.

## Module layout

| Package | Owns |
|---|---|
| `text` | rope, snapshots, anchors, authorship, undo tree |
| `edit` | editing primitives every input engine drives (cursors, edits, registers, marks, motions); `edit/input` is the `input.Engine` interface |
| `vim` | the modal engine over `edit`; `vim/vimtest` runs `.vt` keystroke cases |
| `regex` | PCRE2-style and vim regex engines |
| `syntax` | tree-sitter grammars under wazero: highlights, folds, code units, outline |
| `jsonrpc`, `lsp`, `dap` | JSON-RPC framing and processes; the LSP and DAP clients |
| `testrun` | test discovery and runner adapters (go, pytest, vitest/jest, cargo), results, coverage |
| `term` | the terminal model behind `term.Emulator`; `term/ghostty` (libghostty-vt, wasm or native), `term/pty`, `term/tty` (a terminal's modes) |
| `core` | sessions, workspaces, threads, tasks and the typed events that change them: pure state and logic |
| `agent` | the `Provider` interface, its optional ones (`Featured`, `Sandboxed`, `LoginStarter`, `LoginRenewer`, `LoginVerifier`, `Logged`, `UsageLogs`, `Discovered`) and transcript types; `agent/usage` (what a log says an agent used, as provider-neutral events: each provider reads its own log format into them, and one with no log writes them, which `agent/usage/stats` counts: the stats a provider's log adds up to, shared by the host and the app); `agent/claude` (and `agent/claude/claudebox`, what it needs in a sandbox), `agent/codex`; `agent/rpcagent` (the Oriel agent protocol: any provider over JSON-RPC, for plugins), `agent/acp` (any Agent Client Protocol agent), `agent/mcptools` (a session's tools as the MCP server oriel); `agent/price` (a `Book` of models' list prices, read from cost.dev's model list, with the snapshot vendored in `spec/cost-dev` as its default: every cost estimate prices tokens with one, a provider with `StartSpec.Prices`); `agent/agenttest` (the conformance suite, a fake provider and one that plays the suite); `agent/eventq` (an unbounded queue in front of a session's events), `agent/guard` (the guard rails every agent is held to, ahead of its own gate), `agent/release` (an agent's release for its sandbox, fetched and checked against its checksum), `agent/hostexec` (a provider's processes on this machine, outside any sandbox), `agent/packs` (each kind's prompt pack and the Oriel tools it expects), `agent/prompts` (the prompts the user can edit) |
| `host` | the session host: a facade over its parts (`host/worktree`, `host/agentrun`, `host/sandboxhost`, `host/ship`, `host/repos`, `host/jobs`, `host/utility`, `host/aireview`, `host/persist`, `host/pricing`: the live price book, cost.dev's list fetched at start and daily and kept in `~/.oriel/prices.json`), each seeing the host only as a `host/hostcore` State; it holds them as named fields and writes out its API, the `host/hostapi` contracts, on `host.Host` (`host/api.go`), each method calling the part that does the work, so no part's own methods leak onto it (`TestTheHostsAPIIsItsContracts`) |
| `sandbox` | sandbox backends, the gateway, egress, the static Linux helper the app embeds, and OS confinement: `sandbox/ossandbox` confines plugin processes (Landlock and seccomp on Linux, sandbox-exec on macOS) and `sandbox/seatbelt` agents, sharing `sandbox/sbpl`'s Seatbelt plumbing |
| `gitx` | git |
| `watch` | freshness managers: sources kept up to date only while something subscribes; `watch/gitsrc`, a work tree's git status as sources |
| `fswatch`, `search`, `sysload`, `semver` | file and folder changes from the OS; project search and replace (ripgrep, or the same in Go); how busy the machine is; semantic versions |
| `integ/*` | integrations: `integ/github`, GitHub's client (imported as `gh`), which the built-in GitHub code host uses in process; and the bundled process plugins: code hosts (`integ/gitlab`, `integ/azure`), a tracker (`integ/linear`) and the ACP bridge (`integ/acp`) |
| `registry` | the contribution registry, pure: commands, keymaps, options, events and hooks, kinds, services, help; `registry/uireg` is what's drawn (views, decorations, pickers, Home's sections, the navigator's sections and tools…); `registry/lang` holds language servers and debug adapters; `registry/services` holds the built-in services' contracts that draw nothing (`Editors`, `GitTrees`, `Watches`, `CodeSites`, `Ships`, `Reviews`…), so the registry itself reaches none of what they're made of |
| `plugin` | the plugin host: manifests, process RPC, wasm, permissions, `plugin.Load` |
| `script` | the Lua VM and the `oriel.*` bindings (`script/api`, documented in [api.md](api.md)) |
| `catalog` | the plugin registry client and the plugin manager |
| `render` | display lists and the backend interface; `render/gio` (the window), `render/raster` (CPU drawing), `render/typeset`, `render/headless` and `render/snapshot` (tests) |
| `ui` | the immediate-mode toolkit: layout, input routing, focus, accessibility; `ui/widget` (every control), `ui/layout` (the window's tree of views as data) |
| `theme`, `toml` | theme files and token resolution; a round-tripping TOML 1.0 editor for settings and themes |
| `zstd` | a Zstandard (RFC 8878) decoder: whole buffers or streamed within a frame's window; Codex's compressed rollouts |
| `app` | the desktop app: `app/shell` is the window every feature lives in, features live in `app/<feature>`, and they share `app/kit` (with `app/kit/draw` for what they draw alike with the app's types, `app/kit/edits` for a buffer's text, `app/kit/desktop` for the desktop's folder chooser, `app/kit/work` for work off the loop and periodic work, `app/kit/sessionkit` for the session host's parts and session args, `app/kit/icons` for the icon set and logo, `app/kit/markdown` for drawing markdown, `app/kit/statefile` for state files and freshness subscriptions, and `app/kit/prui` and `app/kit/agentkit` for what only some share); what draws nothing of the app's is `ui/widget`'s |
| `conversation`, `voice`, `update` | the assistant's conversation; dictation; signed self-update |
| `cmd/oriel` | the binary and its subcommands |
| `tools` | checks run by tests and CI: `layout`, `ratchet`, `depcheck`, `refcheck`, `leakcheck`, `framecheck`, `apigen`, `notices`, `perf` |
| `third_party` | dependencies `go.mod` replaces with a patched copy, each saying why in its `PATCHED.md` (wazero: its file cache read buffered); dropped once a release has the fix |

## Layering

`tools/layout` fails the build on any package that breaks these, through any chain of imports, tests included:

- `text`, `edit`, `vim`, `syntax`, `lsp`, `dap`, `jsonrpc`, `core`, `agent` and `term` never reach `ui` or `render`.
- `registry` never reaches `ui`, `render`, `lsp` or `dap`; `registry/uireg` may reach `ui` and `render` but not
  `lsp` or `dap`; `registry/lang` the reverse.
- `plugin` never reaches `ui/widget`.
- The host's parts never import each other, nor does `host/hostcore`; only the `host` facade wires them together.
  What one part needs of another, the facade hands it as a func in the part's `Deps`, all in one place
  (`Host.parts`), whose comment lists who calls whom.
- An `app/<feature>` package never imports another feature or the root `app`. Features share `app/kit`, meet through
  registry services, commands and events, and their tests drive the app through `app/apptest`.

Every seam that may be swapped is an interface in the consuming package, with implementations in subpackages.

## State and events

- The host is the source of truth for session state. It applies typed events to a `core.Store`, which the app shares.
- An event is a plain struct with `Scope()` and `Apply(*State) error`. The store applies it to a copy and keeps the
  copy only if it applied cleanly; an event that changes nothing is dropped.
- The UI reads the materialised `core.State` and never asks the host on a frame. Calls into the host run off the UI
  goroutine.
- Event logs are JSON lines; `core.Replay` reproduces a state byte for byte. Times are stored in UTC.
- Every exported host method (the part's, for one the host hands on), every goroutine it starts and every callback
  into the app recovers a panic (`hostcore.Env.Recover`), logs it and returns it as an error.

## Registry and services

Everything a feature adds goes through the registry: commands, keymaps, options, hooks, views, decorations, pickers,
session kinds, agent tools, help pages. Built-in features are plugins written against the same API a third-party
plugin uses, so each can be replaced, removed or configured from Lua.

What crosses features is a service, a command, a hook event or a core event, never another plugin's fields. A plugin
offers a typed service with `registry.Service{Name, Impl}` and others find it with `registry.ServiceOf[T]`; the
built-ins include `Editors`, `GitTrees`, `CodeSites`, `Ships` (`registry/services`), `Sessions` and the session host's parts (`hostapi.SessionCalls`, `hostapi.RepoCalls`…, published by the app's built-in `host` plugin). A plugin reads and
changes state through its `plugin.Host` (`State`, `Apply`).

A contract lives where its types let it, its name beside its interface: the session host's calls and the types they
carry in `host/hostapi`, a leaf the host's parts and the app both import (`app/kit` never reaches the host itself);
one that draws, or carries the toolkit's or a plugin's types, in `app/kit`; `Sessions`, which the registry itself asks
which session is in front, in `registry`; every other in `registry/services`. Every feature and plugin links the
contracts, so what they carry are plain values from leaf packages (`syntax/tree` for a parse, `sandbox/policy` for a
tool's decision), never the packages that make them: `registry/services` and `host/hostapi` never reach a wasm runtime,
`sandbox/gateway` or `sandbox/mcp` (`tools/layout`). A lookup's name says how it answers a missing service:
`XxxOf` answers `(T, bool)`; one that always answers something (`kit.Git`, `kit.Sites`) has no `Of`; and one that
refuses with an error is named for its part (`sessionkit.SessionCalls`, `sessionkit.ShipCalls`, in `app/kit/sessionkit`
with the other session helpers: which session a command means, and `session.start`'s args to and from a spec).

Plugins live as long as the app. Bringing a session in another directory to the front moves the window onto it
underneath them: the layout it leaves is saved and kept as it is, its views open, the pages over it close, the
`DirChanged` hook fires, and the new directory's layout comes back (the one kept, back on a directory the window has
been on, else the one saved for it), then the session's opening commands. Nothing a plugin offers (its agent
tools, hooks, subscriptions) goes away while it does, so a plugin keeps working for every session, not only the one
in front.

So a plugin asks where the window is when it needs to know, never once as it starts: `Host.Here()` is the session
and project in front, `kit.WindowDir` the directory, and the shell's `Parts.DirState` a state file kept for it; all
are safe off the loop. What it keeps per directory it keeps by directory (a language server per root, until its session ends; a directory's
breakpoints or saved terminal screens), so coming back finds it. One that must swap something as the window moves
does it on `DirChanged` (`kit.OnDirChanged`; `oriel.on("DirChanged", fn)` in Lua), which fires once the window is on
the new directory and before its layout comes back; a view opened from that hook is replaced by the layout, so open
one later. The layout waits behind the opening cover for what the new directory's views need: a plugin still reading
it takes `Window.Hold` in the hook and lets go once it has it (two seconds at most), and `Window.Arrived` says the
layout is back. A file kept per directory (the
layout, the sidebar, the debugger's breakpoints, saved terminal screens, the tests' runs) is a `kit.StateFile`: read
through the freshness manager, handed to the plugin as it starts and again as the window moves (holding the
window until then the first time; back on a directory, at once, as last written or read), written off the loop, and
read again when something else changes it. A project's own plugins (its settings' `[plugins]`) run while the window is on the project, starting and
stopping as it comes and goes.

What a plugin remembers per session across restarts (a panel's scope, that a kind's opening commands have run) it
keeps with `Host.Keep` and reads with `Host.Kept` (`oriel.session.keep` and `kept` in Lua): the window saves it in the
state directory until the session is gone.

### Command names

A command's id is lower-case dotted words, the thing first and what's done to it last: `noun[.noun].verb`, a word's
parts joined by `_`, never `-` (`term.host.open`, `review.pr.submit`, `term.last_output.copy`). The verb is one of a
fixed set (`commandVerbs` in `app/commands_test.go`): `open`, `close` and `toggle`, not `show` and `hide`; `confirm`
and `cancel` for a dialog's buttons. An ex command's name (`:Settings`, `:term`) is an alias of the command it runs,
not an id of its own: the command's `Ex` (`registry.Command`), with what's typed after it handed over as the argument
its `ExArg` names (`args` when it names none). `:Watch len(xs)` runs `debug.watch.add` with `expression`. A command
may have several (`buffers.pick`'s are `ls`, `buffers` and `files`), and one named by a vim command runs ahead of the
engine's own, so the window shows `:ls` and `:copen` in its own views and a plugin can take them over. A plugin gives
its own the same way (`oriel.command(id, fn, { ex = "Hi" })`, or a list); one whose id is a single word (`Hello`) is
its own ex name.

Two tests in `app` hold this. `TestCommandNamesFollowTheConvention` fails on a built-in command off the convention.
`TestNamedCommandsAreRegistered` checks that every command something
names is registered: a keymap's, any contribution's `Command` (menu items, start entries…), a help page's
`{{keys}}`, and an id written out in a `Run` in the code. Ids are strings, so a rename that misses one would
otherwise leave a key or button doing nothing.

### Who may run a command

A plugin runs a command with `oriel.run`, so every built-in command says what that takes: a `Grant`, the capability
a plugin must hold (`string(plugin.CapExec)`, `string(plugin.CapGit)`…); `registry.Open` when it only opens, shows or
moves through something and any plugin may; or `UserOnly`, for what changes who may do what (plugins, settings,
secrets, code hosts, updates, `lua.eval`), which no plugin may run. `GrantOn` says what the capability is checked
against for a command's args: a terminal checks `exec` against the program it runs. A command's `then` list needs
what each command in it needs, and a lazy plugin's command is checked as it is once loaded, not as its stand-in.
`TestBuiltinCommandsDeclareTheirGrant` fails on a built-in command that says none of these. An event can need a
capability to be hooked at all (`EventInfo.Grant`: `ModeChanged` needs `input.observe`).

### A command's arguments

A command declares the arguments it takes (`Command.Args`: each a name, a type as `Args` reads it — `string`, `text`
for a string or a number, `int`, `float`, `bool`, `list`, `map`, `any` — whether it's required, and a line of doc;
`registry.StringArg("path")` and the like for the common case). Running one with a key it doesn't name, a value of
the wrong type or a required one missing fails before its `Run`, naming the command and the key (`registry.CheckArgs`),
so a misspelled key is an error rather than a zero value. `registry.NoArgs` takes none; `registry.MoreArgs` among them
takes other keys too, for a command that hands its args on whole (`debug.launch`'s adapter keys). A ! after an ex name
comes as `bang`, which any command with an `Ex` takes. Every built-in declares its args, and what runs one — a keymap,
a contribution's `Command` and `Args`, a `Run` written out with a literal `registry.Args` — passes only what it takes:
`TestBuiltinCommandsDeclareTheirArgs` fails otherwise. A plugin's command declares them with `oriel.command`'s `args`
option; one that declares none takes anything.

### Plugin ids

A built-in plugin's id is kebab-case (`stats-page`, `session-end`, `which-key`), as a third-party manifest's
`<owner>/<name>` parts are: never dotted, which reads as a command. It shows as `builtin:<id>` on the Plugins page.
`TestBuiltinPluginIDsAreKebabCase` holds it, for every built-in the window starts with.

### View ids

A view id is a kebab-case name (`agent-console`, `pull-request`, `search-replace`). A view that fills a slot is the
slot's name, a dot, then its own kebab-case name: `app.overlay.theme-pick`, `status-line.left.05-explain`,
`diff.right.50-ai-review`. The slots are `kit.ViewSlots`; the dots only ever separate a slot from what fills it, so
no view id reads as a command id. `TestBuiltinViewIDsFollowTheConvention` holds it.

## Freshness

Nothing polls or watches on its own. What a feature wants kept up to date is a source (`watch.Source`: files, a work
tree's git status in parts, a pull request, a stats query), and the feature subscribes to it with a `watch.Need`: how
stale a reading may be, and what it wants while the window is behind another app (pause, the default; slow; keep).
A manager (`watch.Manager`) holds one reading per source, watches its files or polls it at the tightest need among its
subscriptions, re-reads a source derived from others only when their readings change, and with no subscribers lets it
go. Each session that isn't archived has a manager, and the app has one for what's no session's; `app/watches` makes
them, hands them the window's focus, and offers them as the `watches` service, with the sources Lua names
(`oriel.subscribe`, `oriel.source`). A view subscribes while it's drawn (the git trees, the stats); a plugin that must
hear in the background (pull requests' approvals) asks to keep. The Performance page lists every source and who holds it.
The session host is handed a session's manager by the app (`hostapi.App.Watches`): what a shell command changed is found
by snapshotting only the projects whose trees changed since the last mark, and every project without a window.

A file's contents are `watch.File`, so a file is read in one place however many want it: the settings files, and the
state files kept per directory (`kit.StateFile`). A reader that must start from what's on disk now (the settings as
the app starts, a directory's state as the window arrives) asks `Sub.Fresh`, which waits for a reading begun after it
asked; `Sub.Since` is the latest reading begun after a time, so a writer's own write isn't undone by an older read.
`kit.FileManager` is the app's manager, or one of a plugin's own when there's no window to share one.

## Plugins

| Tier | Runs as | Use it for |
|---|---|---|
| Config (`init.lua`) and Lua plugins | the in-process VM on the UI loop | keymaps, options, hooks, commands, views |
| Process plugins | a child process over JSON-RPC, OS-sandboxed | long-running work, integrations, other languages |
| WASM modules | wazero, in-process | grammars, pure transforms |
| Native Go | compiled in | the built-ins, and plugins linked with `oriel build --with` |

An installed plugin always enters through Lua, which starts its processes and wasm modules. Hooks can observe, veto,
rewrite or decide an event. Plugins are tested through the real app with `app/plugintest`. The Lua API is in
[api.md](api.md); [plugins.md](plugins.md) walks through writing one. A plugin brings an agent with a process speaking the Oriel agent protocol
([agent-protocol.md](agent-protocol.md)), or an Agent Client Protocol agent through the bundled ACP bridge.

## Sessions and kinds

A session is a workspace (plan docs plus a git worktree per repo, on the session's branch), a kind, an agent and
what accrues: threads, tasks, test runs, the transcript. Your own checkouts are never edited,
except by a `direct` session, which opens a directory in place.

A kind (work, plan, review, job, new repo, direct, or one a plugin adds) is a `registry.SessionKind` registered by the
plugin that owns it. Code asks the kind (`registry.Can`, `Label`, `Chips`, kind-scoped contributions) rather than
comparing `core.Kind*` values or reading another kind's data. A kind's own files say so with a `//oriel:kind <kind>`
line, and only they may name it.

## Agent providers

An agent provider (Claude, Codex, or a plugin's) is an `agent.Provider`, registered by its plugin as a
`services.AgentProvider` (`registry/services`): its name, title and square, and the provider. The built-ins are plugins too (`app/agents`),
so a plugin registering a provider under the same name replaces one. The sessions plugin gives the session host the
registry's providers with its tools and kinds, all at once (`hostapi.Wiring.Connect`, the `host.wiring` service only it uses);
a session handed over when Oriel quit resumes once its provider is back.
A plugin's provider that isn't Go is an `rpcagent.Client`: the whole provider, sessions and all, over the Oriel agent
protocol ([agent-protocol.md](agent-protocol.md)) to the plugin's process, whose agent's processes run through the
session's own exec, in its sandbox when it has one.

What a provider can do past `agent.Session`'s least it says (`agent.Features`: a terminal, a tool-less fork, images,
a sandbox, signing in from Oriel, its notes file), and the app offers only that. Nothing outside a provider's own
package names it.

Claude runs as its interactive CLI in a PTY, with Oriel's mod for hooks, never `claude -p` (that path is billed per
token). Claude Code's classic events Oriel reads (PermissionRequest, Stop, StopFailure, UserPromptSubmit) are
settings hooks passed with `--settings`, not the mod's: Claude Code runs settings hooks beneath every plugin, and its
built-in sec-default plugin, seated above the plugins a person installs on Team and Enterprise plans, sends classic
events past them. Nothing is written to the user's settings. Codex runs as `codex app-server` over stdio.

The guard rails every agent is held to are `agent/guard`'s `Check`, ahead of the agent's own gate. It allows
Oriel's own tools (and in a sandbox the gateway's, which gates its own calls) and puts every other MCP call to Oriel:
Claude's mod answers its tool check "ask", which raises the PermissionRequest Oriel's settings hook hands to the session host's
permission layers in any of Claude's modes, bypassPermissions included. An agent nobody can ask (`PolicyRefuse`) is
answered in the check instead (its `Allow` goes ahead, the rest is refused), as Claude's dontAsk refuses a plugin's
ask outright. A check the mod gets no answer to fails closed for MCP: Oriel's own tools still run, the gateway's are
the mode's, and any other MCP call is refused; other tools are left to the mode.

A sandbox knows no provider: each backend asks the session's provider what its agent needs where the backend puts it
(`agent.Sandboxed`: its binary for that platform, its config and sign-in in a directory of its own, the host
variables and endpoints it inherits, the hosts it reaches, the user's MCP servers for the gateway), and gives it that.
Every sandbox's gateway carries the same servers whatever its agent (`gateway.Found`, which the settings page lists
too): `sandbox.servers`, then those installed for each registered provider, the first of a name winning and
`sandbox.hidden_servers` left out; the gateway, on the host, never reads a repository's `.mcp.json`. Beside its own tools
(commit, push, fetch…) it carries those plugins contribute (`registry.GatewayTool`, `oriel.agent.gateway_tool`: Ship's
`pr_create`, GitHub's `ci` and `gh_*` over its REST API), each run on the host in the project its call names, under the
same rules. Inside the
sandbox, Claude isn't held to the gateway's servers (no `--strict-mcp-config`): the user's claude.ai connectors load,
and a repository's own servers run in the sandbox, approved ahead since nobody is at its terminal; every call to any of
them asks Oriel (`guard.Check`). Each sandbox has its own connections,
never shared, and a server starts on its first call: tools are listed from each server's list kept under
`sandbox.ToolsCache()` (tools only, keyed by a hash of the server's config), and a server with none kept yet is
started to list it. A call refreshes the kept list from the live server.
A sandboxed Claude gets the host's sign-in without its refresh token. While one runs, the provider hands every sandbox
the host's sign-in each minute, and near its end runs the host's own claude to renew it (`claudebox.Box.KeepLogins`).
A sandboxed agent signs in only on the host: its login card runs the provider's `HostCommand` in a host terminal,
never its own; a sandbox problem that a sign-in fixes (`SandboxProblem.SignIn`) raises the same card; and a sandboxed
agent that loses its sign-in is started once again on the host's, renewed if it's run out and handed over afresh,
before the card asks. An agent's copy of a sign-in can go while the host's still works (renewed since by another
claude), so a lost login's check asks the provider's service (`agent.LoginVerifier`: Claude's asks the usage API,
which bills nothing) rather than trusting what's on disk; once it's back, each agent that said its login was gone is
started again on the host's.

## Rendering and the toolkit

- `render` takes display lists built each frame; `render/gio` draws them in the window and `render/raster` on the CPU,
  blending in sRGB, for tests.
- `ui` is immediate-mode: widgets are functions over a `*ui.Ctx`, their state keyed by id. Views are composed from
  `ui/widget`; a view never builds its own clickable. If no widget fits, add a general one with its theme tokens.
- Behaviour lives in the toolkit, so every screen gets it:
  - Floats sit on named layers (`ui.LayerPopup`, `ui.LayerDialog`…), never numeric `Z`. One under `ui.LayerPane` is
    inlaid in its view and clipped as the view is, so it scrolls out with it.
  - Nothing covers the title bar. Every surface is one of four kinds: a place (Home, or a session: a tab in the title
    bar that owns everything under it), a view in a place, a floating window (`widget.Window`), or a dialog
    (`widget.Scrim`, `widget.Dialog`, `widget.Modal`). What no session owns is a Home section (`uireg.HomeSection`).
    Every closable surface has Escape and a visible close.
  - Nothing floating assumes the frame's sizes: the frame lays out its regions as `widget.Area`s (top, side, main,
    bottom), and the HUD's drawer or a window asks `widget.AreaRect` where one is.
  - Focus has one owner, the toolkit. A view marks its default target and moves focus on purpose with
    `Ctx.RequestFocus`. A node built under another parent from frame to frame (a card that follows its line between a
    list's rows) is named with `Style.Moves`: focus in it follows it, and takes it back when it's built again after a
    frame or two without it, unless a key or click came meanwhile. A click is taken on the frame it was aimed at, so
    one into a pane after a command focused another view, before a frame showed it, keeps focus where it went
    (`Ctx.FocusMovedByInput`).
  - Text never runs out of its box: a row too narrow cuts its text with "…". Strips of tabs scroll sideways
    (`widget.Strip`); tables scroll (`ScrollX`); rows that scroll across together, as a diff's lines do, name one
    `ScrollWith`; a chip that must stay whole is `Keep`. A view's scrolling list that should come back where it was
    after a tab in front of it names a `KeepScroll` key of its own (the diff's lists do): a node's state otherwise
    goes in the first frame it isn't built.
  - A long list is `Ctx.Items`, which builds only the items in view. One whose items change seldom names a `Rev` that
    changes with them (the diff's rows do), so a frame costs the items in view, not every item.
  - Text selects and copies by default: a drag, a double click (a word) or a triple click (a node's text), then the
    platform's copy key. A selection stays in the nearest `Selectable` box, else the nearest that scrolls or floats,
    else the window. Controls, menus and popovers never select, and `NoSelect` opts a box out. A box that takes focus or
    clicks for its own sake and holds text (a page, a pane, a window, a toast or ask card, a prompt) is `Selectable`, so
    a message or error in it is copied rather than retyped; a drag that selects isn't its click.
  - A drag goes as far as the pointer: it measures from where the press went down (`Interaction.PressedAt`), and a
    release the loop gets behind moves no frame has seen yet waits for that frame (`UI.Dragged`).
  - Loading looks the same everywhere: `plugin.Load` tracks a fetch, `widget.Async` and `widget.Busy` draw it.
  - A submit (a commit, a PR raised or edited, a job saved, a plugin installed) is busy from the press until what it
    changed is what's drawn, then shows that: never its form again, nor the state from before, while the new state
    is on its way. Its busy state ends in the turn of the loop that sets the new state: after the work, the view's
    data is read again on the same goroutine (Ship's `step`, gitui's `gitTree.settle` with `watch.Sub.Fresh`) or with
    `plugin.Load.ReloadThen`, never a fire-and-forget refresh. Its test is `apptest.Scene.Submits`, which checks
    every frame from the press.
  - Widgets get outside services with `ui.Provide` / `ui.Service`, never globals.
- Themes are TOML token tables (`theme`), resolved into a flat table the widgets read. A part of the window can be
  built in a variation of it: `theme.Resolved.With` changes some tokens, and a box's `Style.Theme` holds it for its
  subtree (`Ctx.Theme`).

## Accessibility

`ui` builds an accessibility tree from widget ids each frame, and the app loop sends a window that implements
`render.Accessible` only the changes (`render.AccessDiff`). The window queues the screen reader's actions, and the
loop runs them through `UI.Act`. `render/gio` keeps a mirror of the tree that each update patches in place, and
connects it to the platform:

- **macOS:** Gio's NSView gets one `NSAccessibilityElement` per node, created when VoiceOver first reaches it and
  released when the node goes (cgo, `access_darwin.go`). Nothing is built until VoiceOver asks the view for its
  children. Diffs post focus, value, title, selection, layout and announcement notifications.
- **Linux:** an AT-SPI application over D-Bus (godbus, `access_atspi.go`) exports Accessible, Component, Action,
  Text, EditableText and Value objects under `/org/a11y/atspi/accessible`, and sends events from diffs. It joins the
  accessibility bus only while `org.a11y.Status.IsEnabled` is true.
- A frame that changes nothing accessible sends nothing. The role and state tables and the event lists are plain Go
  and tested on every platform.

## Testing

- Test-first. Behaviour tests cite a source: a `ref:` to a pinned, vendored spec under `spec/` and a verbatim
  `quote:`. `tools/refcheck` checks that each resolves and each quote is there.
- Where an oracle exists it decides: vim cases (`.vt` files) are checked against headless nvim (`make oracle`), git
  behaviour against the `git` binary.
- Stdlib `testing` only: table tests and golden files. Goldens are rewritten with `ORIEL_UPDATE=1`.
- UI tests run headless: `app/apptest` drives the real app a frame at a time on a fixed clock, clicking and typing
  as a user would; `render/snapshot` compares display lists and perceptual PNG diffs. The fixture workspace is held
  to the reference mockups in `testdata/mockups`. A Window's clicks are aimed on the loop at the frame on screen once
  it shows what the input before them did (`UIView.InputShown`): a frame that reads input is drawn as it was before.
- Tests wait for work, never for a while. What a plugin does off the loop it reports as a `registry.Busy` (a
  `work.Busy` or `work.Work` (`app/kit/work`) counts it; a `work.Work.Loop` that runs as long as the plugin doesn't); `apptest`'s `Quiet`
  runs frames and the loop's queue until none is busy, and `ClickOn`, `ClickText`, `WantText` and `WantFrame` settle
  so first. A test of what shows while work is under way looks inside `Midway`. A Scene notes each read of the frame
  (`Text`, `Access`, `List` and what's built on them: `Has`, `Find`, `Node`, `Count`…) taken outside a wait while
  something is busy, the loop has work queued or a redraw is due, and a test that fails lists them with what was
  busy: the frame such a read saw may be from before the work landed. `ORIEL_TEST_LOOKS=strict` fails the test at
  each instead, to hunt them; it isn't on by default, as about a fifth of scene tests take one (most harmlessly).
  Every wait that times out (`Until`, `UntilEach`, `Quiet`, `Idle`, `WaitFor`, `Run`, a Window's waits, `RecvIn`)
  says where the app stood: its notices, what was busy, the last frame and the goroutines at work.
- Code that times or stamps things takes an `internal/clock.Clock` (`watch.Options.Clock`, `work.Still.Clock`,
  `app.Config.Clock`, `ui.UI.SetClock`), never a `func() time.Time`, and reads it through `clock.Or`: nil is the
  system's. Its tests move an `internal/clock/clocktest` clock (`Advance`, or `Set` to put it anywhere), so what's
  timed happens exactly when they say. A plugin times its work by the window's (`registry.Registry.Clock`) and reads
  the frames' time as `UIView.Clock`; the watch managers (`services.Watches`) run on it too. A Scene's is its `Now`
  (`Scene.Clock`), and what's timed on it waits for the scene to move on: `Scene.Advance`, or a wait (`Quiet`, `Idle`,
  `Until`), which steps to the next timer when something is busy but nothing is running: a `registry.Busy` is work
  running unless its `Waiting` says it only waits on the clock (a debounce, a watched source due a read). What's timed
  for now runs at once, as on the system's clock. Inside `Midway`, with work held, `Scene.ReadDue` moves the clock on
  for the watched sources alone. `Scene.HoldClock` stops waits stepping it, for a test of what the clock shows. A wait
  that only a move of the clock could end (nothing running or handed to the loop, a timer set, and no step to it)
  fails after two seconds rather than `apptest.Timeout`, listing the timers set and where each was set.
  `fswatch.NewScripted` is a file watcher whose events are the test's: the watch manager's tests send them, and
  only `fswatch`'s own test the OS's. A scene with `ScriptedFiles` (every `ShipScene`) gives the app such watchers:
  `Scene.WriteFiles` writes and says what changed, returning once every manager has taken it in, so the OS's late
  events for a test's own setup never move a count of reads.
- Every harness calls `internal/isolate.Test` first: its own TMPDIR, and a check that no goroutine outlives the test.
  Tests change a package's knob only through `internal/testhook.Set`. Tests run shuffled.
- No test is racy or depends on a timer. Pacing, debounces and polls are checked on a clock the test moves; what
  a frame or an event costs is checked by counting (frames built, reads, processes started), not by timing it. A
  Window test waits for the app to be idle with `Idle` (a Scene too, before it counts reads): nothing busy, no read
  or watched source due, over frames. That something didn't happen is asserted after a barrier, not a while: a
  Window's `Drain` (what was sent taken, then idle), a marker sent after it, or a scripted file watcher's events
  taken in. What no frame shows is waited for with `apptest.Recv` (a channel) or `apptest.Poll`, which share the
  harness's one `Timeout`; a move to a session's directory with `Scene.Follow`. Below the app, `internal/waitfor`'s
  `Recv`, `Poll` and `Change` do the same, never a `select` on a timer, a context with a deadline or a loop of the
  test's own (each a ratchet in `tools/ratchet`).
- `make test-chaos` runs the suite with the work off the loop slowed at random; `make test-chaos-changed`
  (`tools/cmd/chaoschanged`, CI's `chaos` job on a pull request) runs only the tests a change touches, three times
  each: a test whose lines changed, or that names a test helper that did.
- A test that measures the machine rather than the code (a time, throughput or allocation budget, a latency, a while
  left idle) is named `…Budget` and lives in a `_perf_test.go` file behind the `perf` build tag (`//go:build
  perf`): out of `go test ./...`, `make test` and CI, run by `make perf` (`-tags perf -run 'Budget$'`) on a quiet
  machine. `tools/perf` times a step by the thread's CPU against reference work. Its deterministic part (what's
  built, read or diffed, frames per event, the polls running) is a test of its own in the default suite.
- `tools/ratchet` counts what the code is moving away from; a count may only fall.
