---
id: agent/plan
covers: [plan, plan-docs]
related: [agent/requests, agent/launcher, agent/console]
---

# Plan

A plan session drafts the change as markdown docs before any code is written: `PLAN.md`, and one more doc per big
piece, at the workspace root. You read them here as documents, comment on their lines, and press **Start work** when
the plan is right. The docs hold decisions only: what the agent can't settle from the code or your request, it asks
you in the plan thread first, one question at a time with options to pick from, each answer shaping the next, and
writes the plan from your answers. It opens by itself the first time a plan session comes to the front; after that
the session keeps your place (Requests, say) when you come back to it, and `plan.open` opens the plan again.

## Header

The doc's title, the agent and how many times it has revised the doc, and what it's editing now. **Start work** is lit
once the plan is ready (see Readiness).

## Doc

The doc rendered: headings, paragraphs, lists, tables, fenced code, mermaid diagrams and images, GIFs playing (click
one to zoom it). The agent is asked to keep the docs easy to read: bullets, the odd diagram, emoji, meme or GIF. A
line number shows beside a line with a thread on it, and its edge takes the thread's colour. The agent's latest edit shows in green for a few minutes, what it took
out struck through. Click a line, or move with `j` and `k` and press `c` or `⏎`, to comment on it.

## Docs

The first section of the plan's [navigator](shell/navigator): every doc at the workspace root, `PLAN.md` first, with
how many of its threads need you (red), are being worked on (blue) or are open. Clicking one shows it, bringing the
plan to the front from behind whatever tab was there. A plan started from a ticket shows **Ticket ENG-2231** below
them, which opens the ticket in a tab of its own (`ticket.open`); a prompt is the plan's own thread, under **On the
whole plan**. The repos it's about are the navigator's Repos, read-only until Start work.

Once work starts, the docs move to a **Plan** section under Repos, folded, so the repos, their files and changes,
and the Git and pull request tools keep the navigator; opening the plan shows the doc without taking the column.

## Threads

Threads sit in the margin beside the lines they're about, the plan's one place for them while you plan: the navigator
has no Requests list then. Its Docs counts each doc's open threads, and **On the whole plan** has the
requests on no line, the plan's own first (where the agent asks what it needs), then **On the code** those still open
on lines of code, with **New request**. Once work starts, Requests is back with every thread. A comment goes to the agent at once, anchored to its line
(it follows the line as the doc is edited). Reply in the card; **resolve** closes the thread, and **defer** puts it
off without holding up Start work. A closed thread folds to one line: click it to read the thread while it stays closed (its chevron collapses it again), or
**reopen** it.

## Readiness

How many threads still hold up Start work, beside it in the strip ("3 open"). Start work unlocks when every thread is
resolved or deferred; the plan's own thread, where the prompt was, and side questions don't count.

## Start work

Opens a dialog of how the plan becomes work; `⌘↵` starts, `esc` or Cancel closes it.

- **Clear the plan's threads**: resolved threads go, and open or deferred ones go into what the agent is told, so
  nothing asked is lost. Off, they stay.
- **Restart the agent with a fresh context**: a new agent starts from the plan docs and the work prompt. Off, the
  plan's agent carries on with what it knows; in a sandbox it starts again on its conversation, in a sandbox that
  holds the worktrees.
- **Branches**: each repo's branch, the ticket's id, or your name and the session's id; change it here.
- **Sandbox**, **Open network**, and the **model** and **effort** for the work.

Start work makes a worktree of each repo on its branch, tells the agent the plan is approved and where to implement
it, and moves the window to the worktree, with the Requests panel showing and the plan's request open: the one the
agent was just told to build it in, so you follow the work from there. From then on it's a work session: laid out as
one, its changes beside the request, with no plan steps in its strip, and comments arrive on the code. Only the
navigator's **Plan** section keeps the docs.
`session.work.start` does the same from Lua, with `clear`, `fresh`, `branches`, `sandbox`, `network`, `model` and
`effort`.
