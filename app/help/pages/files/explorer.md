---
id: files/explorer
covers: [explorer]
related: [shell/navigator, layout/panes]
---

# Explorer

The work tree, in three scopes. `⌥1` `⌥2` `⌥3` switch between them, and each session remembers its own. In the
[navigator](shell/navigator#repos) it's the open repo's files: **CHANGED | ALL** on the Repos heading switches its
scope, a repo's **⋯** has Uncommitted, and `⌘⇧E` picks the open file in All.

## Scopes {#scopes}

- **Changed**: every file the branch changes against its base (the merge-base with origin's default branch, or
  main), uncommitted work and new untracked files included. `⏎` or a click opens a file's diff; `o` opens the file.
- **Uncommitted**: the work tree against HEAD, in Staged, Unstaged and Untracked. `⏎` or a click opens a file's diff
  against HEAD (`explorer.diff.open`); `o` opens the file, and the editor's gutter marks what isn't committed while
  it shows.
- **All**: every file, marked as Changed marks it. Ignored files and directories are dimmed ([Ignored](#ignored)).

## Changed {#changed}

Each file has a dot: `●` uncommitted only, `◉` committed with more on top, `○` committed only. **tree** nests
files by directory; **flat** lists them by path.

## Columns {#columns}

In All, the cog at the Explorer's top right (on the Repos heading, in the navigator) turns columns on and off: **status** (the letter, and the name tinted to match), **± lines**
(with a bar for the size of the change) and **diag** (error and warning counts). Folders show a dot and how many
changed files are under them. **Changed only** (`⌥C`) narrows All to the changed files. **Hidden files** shows dot
files (and what's under dot directories) that haven't changed; a changed one always shows.

## Comments {#comments}

A file with open comment threads shows `▪` and how many: the agent's, yours, and a code host's reviewers' mirrored
into the session. A folder shows the sum of its files'. Resolved threads and side questions (btw) don't count. Hover
the mark for "N comments". Plugins add marks of their own the same way (`uireg.FileBadge`).

## Ignored {#ignored}

What git ignores (`node_modules/`, build output, a `.env`) shows only in All, dimmed and marked **ignored**. An
ignored folder opens like any other in All, its files read from disk as it opens, and a file in it opens in the
editor. Changed and Uncommitted never list what's ignored: git doesn't track it, so it hasn't changed.

## Scratchpad {#scratchpad}

In All, a sandboxed session's **scratchpad** sits under the repo: the agent's temp dir, where it keeps screenshots,
notes and other scratch files. Folders read as they open, and what the agent adds shows as it lands; a file opens as
any other.

## Files {#files}

Right-click a file or folder for what you can do with it:

- **New file…** and **New folder…** ask for a name and make it in that folder (a file's own folder for a file). A
  name can hold folders: `api/handler.go`. A new file opens in the editor.
- **Rename…** gives it a new name in the same folder.
- **Duplicate** copies it beside it, as `name copy`.
- **Delete…** asks, then moves it to the trash (`~/.Trash` on macOS, the desktop's trash on Linux). If it can't, the
  notice offers **Delete for good…**, which asks again.
- **Copy path** and **Copy relative path** (from the repo's root) copy it to the clipboard.
- **Reveal in Finder** (macOS) or **Reveal in file manager** shows it there.

In a project the session only reads (a review's checkout), the items that change files are greyed, with why. If a
renamed or deleted file is open in the editor, a notice says so: its tab keeps what it held.

They're commands too, each taking a `{path}`: `explorer.file.new` and `explorer.folder.new` (with `{name}`, no
dialog), `explorer.rename` (`{name}`), `explorer.duplicate`, `explorer.delete` (`{confirm}`, `{permanent}`),
`explorer.path.copy` (`{relative}`) and `system.reveal`.

## Keys {#keys}

In Uncommitted, fugitive's keys: `s` stages the file (or unstages a staged one), `u` unstages, `x` discards its
unstaged changes after asking (an untracked file is deleted), `=` opens its diff and `o` the file. `c` commits what's staged and `C`
everything uncommitted, past the commit gates (**Commit…** does the same).

{{keys "explorer.*"}}
