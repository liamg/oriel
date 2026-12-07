---
id: shell/home
covers: [app.home, home.*, sessions.*]
related: [shell/tabs, shell/needs, shell/start, shell/strip]
---

# Home

Home is the window's place for what no session owns, and the first tab in the title bar, before the sessions: a
house, with a count beside it of what needs you. It can't be closed. Whatever is in front owns everything under the
title bar: Home, or a session.

- `⌘0`, or a click on its tab, brings Home to the front. The session in front stays as it was behind it: its tab, or
  back (`nav.back`), takes you back to it exactly as you left it.
- With no session open, Home is all the window shows.
- Opening something of a session's while Home is in front (a file, the agent console) puts Home away, so it's seen.

## Now {#now}

Now is where Home opens. While sessions are open it's **Needs you** (the queue, each item open to answer in place) and
**Your sessions** (a card each: what it's doing and what's waiting in it; a click brings it to the front), beside the
**tickets** assigned to you and **today**'s figures. Review requests are in Needs you, each once. Its head has the start actions, with their keys.

With no session open, the **start box** takes the top, over **Needs you**, then what's waiting and **Pick up where you
left off**: the sessions with no tab open and the directories opened lately (`⏎` opens one, `⌫` forgets a directory).

Plugins add panels of their own to Now, as to the HUD: an indicator in the `home.now` slot (the main column),
`home.now.side` (beside it) or `home.now.start` (across the top while no session is open).

### The start box {#start}

Type what the agent should do, pick **Work**, **Plan** or **Review PR**, tick the repos, and **Start** (`⏎`, `⌘⏎`): the
session starts on the launcher's defaults (its agent, the sandbox). When the launcher still needs something (a repo,
an agent) it opens on that. **Options…** (`⌥⏎`) opens the launcher with what you typed. A pull request's link starts
a review; a ticket's key starts from its ticket. A pasted screenshot or file goes to the agent with the prompt, as in
the [launcher](agent/launcher#prompt).

### Your sessions {#sessions}

A card for each session with a tab open, in the tabs' order: its state, what its agent last did, how many asks wait in
it, and its key (`⌘1`–`⌘9`). **New session** starts one.

## Sections {#sections}

Home's column lists its sections, each with how many want you or a figure of its own; a click shows one in the rest of
the window. In a window narrower than about 1100px it shows only their icons, each named in its tooltip.

- **Now**: what needs you and your sessions, or with none open, where to start ([Now](#now)).
- **Reviews**, **Tickets**, **Jobs**, **Repos**, **Stats**, **Usage**: what each lists, as it always has.
- **Sessions**: every session, as a board or a list ([All sessions](#all-sessions)).
- **Plugins** and **Settings**, Oriel's own, below.
- **Ori** and **Help** at the column's foot.

Opening a section's page from anywhere (`:Reviews`, `⌘⇧V`, a start entry, the omnibox) brings Home to the front on it.
Pages never cover the title bar: the session tabs and what needs you stay in view.

A plugin adds a section of its own with `uireg.HomeSection`; one with the same name replaces a built-in.

## Pinned sections {#pinned}

Right-click a section in Home's column and **Pin as tab** (`home.section.pin`) makes it a place of its own, Reviews on
a review-heavy day, say: a tab after Home and before the sessions, with its live count. It leaves Home's column, and
shows the whole window when you're on it. Right-click its tab and **Unpin, back into Home** puts it back. The pins are
kept, in `home.pinned`, so they're there after a restart; `⌘1`–`⌘9` stay the sessions'.

{{keys "home.*"}}

## All sessions {#all-sessions}

**Sessions** (`sessions.open`) is every session, however many run, whether it has a tab or not.

- **Board**: a column for each status, **Needs you**, **Working**, **CI**, **In review** and **Quiet**, its sessions newest
  first. Each card has the session's mark, name and kind, its tasks done, what it's on (what it asks, runs or last did)
  and how far its tasks are. A column's head folds it to its count; the board scrolls sideways, and each column on its
  own.
- **List**: the same, a line each, grouped by status, with the archived sessions folded at its foot.
- `/` filters both by name, repo, kind or status; `v` switches between them (`sessions.view.toggle`).

A click on a session brings it to the front, its tab opened; an archived one is brought back.

{{keys "sessions.*"}}
