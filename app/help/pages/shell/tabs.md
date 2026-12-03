---
id: shell/tabs
covers: [app.title-bar]
related: [shell/omnibox, errors]
---

# Session tabs

Each session has a tab across the top, its name over a line of its state and its key. The session in front is the
window under the tabs: its tab is cut from the same surface and runs into it, while the others sit on the band
above (a step lighter than a dark window, darker than a light one), so the session tabs never look like the file
tabs inside it. More tabs than fit shrink, then fold into the overflow ([Many sessions](#many)).

A tab's mark is its status, by shape as well as colour: a red `!` needs you, a
violet `?` wants permission, a cyan spinner is working, a blue `◌` is waiting on CI, a pink `…` is with a reviewer, a
green `✓` is quiet, a grey `○` is off. The HUD uses the same marks. A `✕` and a number mean errors
in that session you haven't seen yet. A count in a tab's state line is what waits on you in that session; Home's tab
counts only what no session's tab shows ([The pill](shell/needs#pill)).

A tab behind with a permission waiting calls for you: it pulses in the permission's colour a few times as each one
comes, then stays lit until you go to it, when the permission comes up at once
([Prompts](shell/needs#prompts)). With reduced motion (`ui.reduced_motion`) it's lit without pulsing.

- Click a tab, or press `⌘1` to `⌘9`, to bring that session to the front.
- Drag a tab onto another to move it to its place (`session.tab.move`); `⌘1` to `⌘9` follow the order.
- Its `✕`, shown under the pointer at the tab's end (the name gives up room for it, so the tab keeps its width), ends
  the session: its agent stops and it's archived, asking first when something would be lost
  ([Ending a session](#end)).
- Right-click a tab for **Rename…** (edit the name in the tab; ⏎ keeps it, Escape drops it), **Close tab** and **End session…**.

## Many sessions {#many}

Nothing caps how many sessions run. While every tab fits, each shows in full. When they don't, each shrinks to its
mark and a short name (the whole name in its tooltip), and the ones that still don't fit fold into a **`+13 ▾`** chip
after them. The session in front, and any that needs you, keep their place on the strip: one that starts needing you
comes out of the overflow, and the chip shows a dot while one inside it waits on you.

The chip's menu lists the folded sessions by status (**Needs you**, **Working**, **CI**, **In review**, **Quiet**), each
with its kind, what it's on and its key. Type to filter them by name, kind or status; a click, or `⏎` on the first,
brings one to the front, onto the strip. `⌘J` still walks the queue, whether a session has a place on the strip or
sits in the overflow, and **Home › Sessions** shows every session as a board ([All sessions](shell/home#all-sessions)).

## New session {#new}

The `+` after the tabs opens the launcher (`⌘N`). Right-click it for **Quick session** (`⇧⌘N`), a session started at
once on the defaults ([Quick session](agent/launcher#quick)), and **New session…**.

## When Oriel starts {#launch}

Oriel opens as you left it: the tabs that were open, in their order, with the session that was in front in front
again, or the first tab when that one's gone. A session deleted since is left out. The start view is for when no tabs
are open: with tabs open, one is always in front.

{{keys "session.*"}}

## Ending a session {#end}

**End session…** asks how, in one dialog, and says first what would be lost, project by project: uncommitted files,
commits not pushed, an open pull request of its own (it stays open on its host), an unsent review, an agent mid-turn, the subagents, background
tasks and processes it's still running (they stop with it), a running sandbox.

- **Archive**: the worktrees go; threads, transcript and test runs stay, searchable, and opening it again makes its
  worktrees again on their branches. It's the choice to start on while a project has commits not pushed, which
  deleting its branch would lose.
- **Delete**: the worktrees, workspace and log go, with everything in them. The repos themselves stay. Its id isn't
  given to another session: one started later with the same name is `name-2`. It's the choice to start on otherwise,
  however the dialog opened; `session.end_default` set to `archive` starts it on Archive instead. A direct session's
  directory isn't Oriel's, so it can only be archived.
- With uncommitted work, Archive becomes **Discard and archive**.
- **Delete the local branches too** deletes each project's local branch; remote branches, a pull request's included, stay.
  It's ticked on Delete and clear on Archive, until you tick or clear it yourself; commits that would go with a branch
  are listed first, as lost with it.

`⌘↵` ends it, `Esc` cancels. Archiving offers **Undo** in its notice while the branches are still there.

The same dialog opens from the Workspace page's Overview, and **Finish session** on the Ship
page once every pull request is merged.

Closing a session's tab (its `✕`, **Close tab**, `session.close`) archives it. When nothing would be lost it does so
without asking, and its notice offers **Undo**. When something would be (any of the list above but a sandbox), the
dialog opens first, starting where End session… would. A session that looks finished opens the dialog too, with **Delete the local branches
too** ticked: a review whose last review you sent approved the pull request, or a session whose pull requests are all
merged with nothing uncommitted or unpushed in any of its projects. Closing a pull request review deletes it, its
local branch too: there's nothing of it to keep (a kind of session says so with `deletes-on-end` in its `can`). It
asks first, starting on Delete, only when something would be lost, such as a review you haven't sent. Cancel leaves
the session as it was, its tab open. A plugin says when a session is finished with `oriel.session.done`, and what
ending it would lose that only the plugin knows of with `oriel.session.unsaved`. `session.end` with `how` (`archive` or `delete`) ends one without asking; `session.tab.close`
closes only the tab.

Ending a session stops everything it was running: its agent, every process the agent started and left running
(found by the session's mark in their environment, so a detached server or one whose shell has exited goes too),
and its sandbox's containers, network and volume. Opening an archived session again makes its worktrees and its
sandbox again, in the same place, with the sandbox's home as it was; only its caches start empty.

{{options "session"}}
