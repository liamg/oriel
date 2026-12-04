---
id: plugins/lua
covers: [lua]
related: [plugins/api, plugins/hooks, plugins/inspect, shell/settings]
---

# Lua

Your config is `~/.config/oriel/init.lua`, with modules under `lua/` for `require`. It runs in one Lua VM with the
`oriel` API (write `local L = oriel` for a short name): options, keymaps, commands, hooks, views, decorations, and registrations for agent
tools, prompt packs, session kinds, HUD indicators and status rules. Saving it reloads it, with a toast; an error says
where.

## When it fails {#errors}

An error says where, as `init.lua:14` or `lua/my/tickets.lua:8`, with the Lua traceback: frames in the `oriel` API
show as the call (`oriel.agent.tool`), and the Go frames under it are behind **show**. It's a notice with a link to
the line, a mark on the line, and a row in `:Problems`.

- A config that fails to reload leaves the last good one running. At startup, what ran before the error is
  running, and the toast's **Edit init.lua** opens the line. Saving a fix reloads it and clears the toast.
- A hook, view or decoration that errors 3 times in a row is turned off, with **Turn back on**.

## The REPL {#repl}

`:lua` opens it; `:lua <code>` runs one line. A line is tried as an expression first, so `oriel.api.version` shows its
value. `⇥` completes names under `oriel`, `↑` brings back earlier lines. An error shows with its trace
under the line.

## UI {#ui}

`L.view.override(id, fn)` registers a view: a new one (a panel, opened with `view.open` in a dock, a split or a
tab), a segment of the title bar or status line (`title-bar.right.*`, `status-line.left.*`, `status-line.right.*`),
or a built-in it replaces. `fn` returns `L.ui` nodes: `row` and `column` (with `gap` and `pad`), `scroll` (a column
that scrolls, taking the height it's given; with `follow = true` it stays at its end as lines are added, as a chat
does, until you scroll up), `text` (its third argument `{ wrap = true, select = true }` wraps it to the width in the
UI's face and lets it be selected on its own), `markdown` (drawn as comments are, `{ breaks = true }` for a newline
that breaks the line), `spacer`, `indicator`, `ring` (a dial with a short label in it), `list`, `button` (`on_click`
runs Lua), `icon_button` (a title bar's button with a built-in icon, a `badge` count and `active` lit while its window
is open: `L.view.shown(id)` says whether it is), `input`, `toggle` and `select` (their `on_change` gets the new value),
`tabs` (scroll sideways when they don't fit, with a `count` beside a tab's label; `on_pick` gets the tab's `key`)
and `mode`. Any node takes a `tooltip`, shown when the pointer rests on it. `oriel.ui.state(key, initial)` is a table
kept across redraws, for what a view shows. `view.open` with `place = "float"` opens a view as a floating window;
with `global = true` too it stays over every session, as a chat window does, rather than with the session's layout.
Tab moves between controls. Any node can be dragged (`drag = { kind, data, label }`) or take drops (`accepts`, `on_drop`), by pointer
or keyboard (Space picks up and drops). `oriel.decorations.provider` marks lines in the editor, and `oriel.menu.add` adds a
right-click entry.

## Options {#options}

`oriel.option.name = value` sets your settings (by name or vim alias, at the Lua layer, which beats settings.toml);
`oriel.buffer_option` the current buffer's; `oriel.session_option` the session's; `oriel.preview_option` a value
only being tried out, over every other layer and saved nowhere (set it to nil to end it). A value for an option
nothing has registered yet waits for it.
`oriel.option{ name, type, default, help, values }` declares one, for the settings page and settings.toml; a
plugin's are named `plugin.<name>.…` and saved under `[plugin.<name>]`. Declare one `user_only = true` when its value is
code the plugin runs: then only your own config and the settings page set it, not a plugin, its own included.

## Time and programs {#time}

`L.now()` is Oriel's clock in seconds (use it, not `os.time`, for anything you show: tests can fix it), and
`L.platform` the OS (`darwin`, `linux`). `L.exec_async(argv, opts, fn(output, err))` runs a program without holding up
the window.

## Later features {#later}

Namespaces for features that aren't here yet (`L.linear`, `L.thread`, `L.lsp`, `L.coverage`,
`L.http`) load, and calling into one says which ticket brings it.

## Types {#types}

`script/types/oriel.d.lua` has LuaLS annotations for the whole API, generated from the same Go as the bindings.
