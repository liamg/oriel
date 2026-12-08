---
id: agent/console
covers: [agent.console.toggle]
related: [agent/asks, terminal, layout/panes]
---

# Agent console

The console shows what the agent of the session in front is doing, as it does it. It lives in the session's drawer
along the bottom, shrunk to its **ticker**: who's working, the request it's on, the call running and for how long, how
full its context is and what it has cost. `⌘⇧A`, a click on the ticker, or the strip's **⋯** → Agent console opens the
drawer under the panes; `⌘⇧A` again, `⌃W S`, a click on its head (its ⌄ or anywhere on the bar) or `Esc` (once the
agent is idle) shrinks it back, and ⧉ pops it out to float. It has no ✕ there, so it can't be closed away by accident: shrunk, it's always a click away. A
job's drawer starts open. It moves like any pane (`⌃W M`).

Its text selects and copies like text anywhere in Oriel: drag across it, double-click a word or triple-click a line,
then `⌘C` (`⌃⇧C` on Linux). Buttons, chips and menus keep their clicks.

## Header

The provider, model and effort, a chip for what the agent is doing (working, wants permission, needs you, idle), and
the ticket, session and branch.

## Working {#working}

While a turn runs, the end of the transcript has a working line: three dots in the working colour with a wave
crossing them, who's working and for how long ("Claude is working · 0:42"). The thread it's on shows the same line
under its last comment, in the Request view and between the editor's lines. With reduced motion the dots hold still.

## In the background {#background}

When the agent's turn ends with work still running that will wake it again (a shell left running, a background
subagent, a monitor), the header says **working in the background** and the end of the transcript lists each, by
kind and what it's for. The threads that turn was handling stay busy and the session working until a turn ends with
nothing left running.

## Running {#running}

What the agent's last turn left running that won't wake it (a dev server, a watcher: Codex's background terminals)
is listed under **RUNNING** at the end of the transcript: each command, with its pid, CPU and memory when the
provider says them. It doesn't keep the session working. **Stop** ends one, when the agent's provider can stop them
(`agent.process.stop`). The list is what the last turn's end found running; it's cleared when the agent stops.

## Fork

Asks the agent a side question ("btw"), answered from its context by a fork that has no tools and doesn't join the
conversation. The answer shows at the end of the transcript.

## Interrupt

Ends the agent's turn (`Esc` with the transcript focused). With the agent idle, `Esc` closes the console.

## Starting {#starting}

While the agent starts, a card with a spinner says what its start is doing and for how long: "Building the sandbox
image", "Installing go@1.26 in the sandbox". A step that only happens once says so; later sessions reuse what it
made and start in seconds. Your request is queued meanwhile and goes to the agent once it's up. If the start fails,
a card in red takes its place with the whole error, and the request it was given says **QUEUED · AGENT FAILED** with
the same card under it.

## Raw terminal

Opens the agent's own terminal as a terminal tab: what the CLI shows, and what you type
goes to it. While the agent is still starting there is no terminal yet, and the tab says so. An agent that has no
terminal of its own (Codex runs as a server) has no **Raw terminal** button.

## Transcript

Each block is one thing the agent did: its prose, the prompt it was given, a tool call, an error. `j` and `k` move
between blocks, `⏎` folds or unfolds the selected one, and a click on a block's head does the same. The request the
turn works on shows above it, with its file and line.

## Tool calls

A mark says how the call went, by its shape as well as its colour: a spinner while it runs, ✓ done, ✗ failed. At the right: lines read, hits found, how long
it took. An edit shows its lines as a small diff; **view in diff** opens the file. A shell command's output is
folded until you open it.

## Thinking

The model's reasoning, dimmed and folded.

## Composer

`i` writes to the agent. `⏎` sends; while it works, the message waits as **QUEUED** and goes when the turn ends.
`⌘⏎` sends now, interrupting the turn. Name a file with `@path`. The chips are the session's model, effort and gate.

## Session stats {#stats}

What the session has used: its context window, cache hits, turns and tool calls, tokens, an estimate of the cost, and
how long its turns ran. Then each provider's plan windows, this session's first. They're in a side column at the
console's right, which goes when the console is too narrow to have both: the ticker and the tab's peek still say it.

## Subagents {#subagents}

The helpers the agent started, newest first, in the side column under the tasks: each with its mark (a spinner while it
runs, ✓ done), what it was asked to do, its type, how long it ran and how many tools it used. A click opens its detail: when
it started and finished, the requests it worked on, its prompt, and what it said back. `Esc` closes it.

## Rules in force {#rules}

What lets the agent through without asking: its own gate (edits automatic, shell asks), the sandbox's network and
gateway, and every rule **Allow for this session** made; the rules for all sessions are in Settings › rules
([For all sessions](agent/asks#all-sessions)).

The gate is the mode the agent starts in. A mode it's switched to in the session (Claude's `⇧Tab`, or leaving plan
mode for auto) is kept from the end of the turn it was switched in: when the agent starts again on its conversation (a
project joins its sandbox, **Restart sandbox**, it exits, Oriel quits and opens again) it comes back in that mode,
except bypass outside a sandbox. A fresh conversation starts on the gate.

{{keys "agent.*"}}

## Details {#details}

A tool call's **⤢**, and an ask's **Details**, open it in full in a dialog: the whole command, its input as JSON, and
its status. A call still running shows a spinner until its result lands, then the result; an ask's dialog answers it
as its card does. Its title says how long ago it ran ("5m"); rest the pointer on that for the full time. Escape or ✕
closes it.
