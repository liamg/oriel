---
id: shell/settings
covers: [settings.open]
related: [shell/theme, shell/help]
---

# Settings

A section of [Home](shell/home), under Oriel's own: `:Settings`, `⌘,` or Home's **Settings**. Every option, by section, with what it does, its value and where that value
comes from. Settings live in `~/.config/oriel/settings.toml`, and a project's in `.oriel/settings.toml`. Edit
them here or by hand; both apply at once, and a change here rewrites only its own line.

## Sections {#sections}

One per option prefix (`editor`, `ui`, `whichkey`), or the section a plugin gives. The dot counts the options
set away from their default. A few sections aren't options: **secrets** lists the secrets your plugins declare, to
set, replace or clear ([secrets](plugins/secrets#settings)), **prompts** is where you edit the [prompts](agent/prompts), and
**rules** lists the rules for all sessions, what each lets through and when it was made, each with **Remove**
([For all sessions](agent/asks#all-sessions)).

## Search {#search}

Words match an option's name, help, vim aliases and value. `@modified` keeps the ones set anywhere, `@project`
the ones the project file sets, and `@plugin:id` a plugin's.

## Scope {#scope}

What the page edits: your settings file, this project's, or this session (never written to disk). Later ones
win: defaults, your file, `init.lua`, the project's file, the session.

## Options {#rows}

Each row shows its value and where it was set: default, user, project, session, or `set in init.lua:12`. A
value set in Lua can't be changed here; change it in Lua. A bar on the left marks a value that isn't the
default. A list is a row per item: edit one in place and press Enter, `✕` removes it, and the field under them
adds one; an item that's wrong says why on its row. A list with known values (environment variables, servers) is a
menu you tick them in. A table of named values says how many it has; **Edit…** opens it in a dialog where you add,
change and remove entries, then Save (Escape or Cancel leaves it as it was).

## Reset {#reset}

`↺` resets an option at the scope you're editing: its line leaves the file. Reset section and Reset all do the
same for more; Undo takes the last change back.

## As TOML {#toml}

Shows the line you'd write by hand for each option, and the Lua.

## Project settings {#trust}

A project's settings file applies only once you trust it, and again each time it changes: Oriel asks with a
notice. Your own edits to it from this page are trusted. The repos your sessions work in bring their own project
files too, each trusted the same way.

## Sandbox {#sandbox}

The `sandbox` section is how sandboxed agents run: their image, memory and processes, the host variables they
get, network rules (`allow *.golang.org:443`), gateway rules (`deny oriel__push`), and extra MCP servers for the
gateway, each a URL or a command line (`npx -y @foo/mcp`). Every sandbox's gateway carries these and the servers you
installed for any of your agents; one in `sandbox.servers` wins over an installed one of the same name. New sessions run sandboxed unless `sandbox.default` says
`host`. A project's file can add its own rules and image. Changes apply to the sandboxes opened next.
