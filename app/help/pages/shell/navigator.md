---
id: shell/navigator
covers: [app.navigator, navigator.*, project.open, project.move, project.fold]
related: [shell/strip, files/explorer, agent/requests, agent/plan, shell/home]
---

# The navigator

A session's left column, and nothing else shares the left edge. It mirrors how a session is built: its requests, and
its repos with their files.

## Its head {#tools}

The session's tools, as icons:

- **Outline**, the navigator itself, its sections below.
- **Search**: project search and replace (`⌘⇧F`).
- **Tests**: the test tree (`⌘⇧T`), with how many failed on its icon.
- **Debug**: variables, stack and breakpoints.
- **Git**: every repo's changes and commit box, with how many have changes on its icon (`⌘⇧G`, [Git](git/ship#git)).
- **Pull requests**: every pull request the session raised, by repo, with how many are open on its icon, red while one
  fails its checks or has changes requested ([Pull requests](git/ship#prs)).
- **Workspace**: where the session's repos and directories are on your machine, its sandbox and what its agent may
  do. It opens as a tab in the session ([Workspace](agent/workspace)).

A tool takes the column over; **‹** goes back to the outline. Workspace is the exception: it opens its tab. A kind
shows only the tools it can use: a review has Outline, Search and Workspace. **«** folds the navigator to its icons.
Drag its right edge to make it wider or narrower, up to half the window; a double click puts it back. The width is
kept for the directory.

## Its sections {#sections}

Each is a heading with its count; a click folds it or opens it. Open ones that list or tree share the column's height:
drag the rule between two of them to give one more, or double-click it for even shares. The shares are kept for the
directory.
With the focus on the headings, `j` and `k` move between them, and `⏎`, `Space`, `l` and `h` open and fold them. `/`
goes to any request, file or symbol by name.

- **Requests**: the session's requests, grouped as they go; its count is how many wait on you (`⌘⇧R`).
- **Repos**: a node for each repo the session works in ([below](#repos)).
- **Workspace**, in place of Repos while the session has no repos: the files of the session's own directory
  ([below](#workspace)).
- **Plan**: a plan's docs once work has started, folded until you open it ([plan](agent/plan#docs)).
- **Docs**, first in a plan: the plan's documents, its source, and the requests on the whole plan. While you plan it
  takes Requests' place, since a doc's threads are in its margin.

A section's key (`⌘⇧R`, `⌘⇧E`) opens it, widening the navigator if it's folded, and moves the focus into it; a tool's
key shows the tool or puts it away.

## Repos {#repos}

Each repo's node has its name, its colour and `⌃1`–`⌃9`, and under them its state: the branch, how far it's ahead and
behind, how many files changed (or read-only), then what plugins add, such as its pull request and CI. Resting the
pointer on it says where the repo is on your machine, and the checkout it's a worktree of.

- The open repo's files are under its node: this is the [Explorer](files/explorer). **CHANGED | ALL** on the Repos
  heading switches between its changed files and its whole tree, with their counts.
- `⌘⇧E` shows the open file: its repo's tree on All, the file picked, and the focus on the tree.
- A click on another node, or `⌃n`, opens that repo; a click on the open one folds its files.
- Beside it is the repo's next step on its way to a merged pull request ([Ship](git/ship)), one at a time:
  **Commit…** while it has changes, which opens Git on it; then **Push** while it has commits origin hasn't got; then
  **Raise PR…** once they're pushed and it has no pull request (or new commits since its pull request merged: [The
  next PR](git/ship#next)), which opens its pull request's form. A repo with nothing to do has none. While a step runs
  on the repo its button spins, labelled with the step (**Pushing…**), until the repo's been read again.
- Its **⋯** starts with that step too, then the repo's own tools: Uncommitted (its uncommitted files, to stage and commit), Git (`⌘⇧G`), its pull request,
  search in the repo, a terminal there. Under them, where it is: **Copy path** copies its directory, **Reveal in
  Finder** (or your file manager) shows it, and **Workspace** opens the session's Workspace.

## Workspace {#workspace}

A session with no repos yet works in a directory of its own, which isn't a repo. Its navigator shows that directory's
files as **Workspace**, where Repos would be: a click on a folder opens it, and a click on a file opens it in an editor.
Once you add a repo, Repos takes its place.

## Folded {#folded}

In a window narrower than about 1400px, or after **«** (`⌘B`), the navigator is a 44px strip of its tools' and
sections' icons, each with its count. Resting the pointer on the strip shows the navigator over the content, without
moving anything; **»** widens it again. A window keeps the form you gave it (`navigator.form`).

## Plugins {#plugins}

A plugin adds a section with `oriel.navigator.section`, a tool with `oriel.navigator.tool` (one that shows a view in
the column, or runs a command, as Workspace opens its tab), and parts of a repo's state line, or its next step, with
`oriel.repo.line` ([api](plugins/api)). A view a plugin opens docked on the left shows in the
navigator as a tool of its own.

{{keys "navigator.*"}}
