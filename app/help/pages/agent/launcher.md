---
id: agent/launcher
covers: [app.overlay.launcher]
related: [agent/console, shell/start, agent/plugins]
---

# New session

The launcher starts a session: `⌘N`, **New Session** on the start view, or `session.new` from anywhere (with
`kind`, `prompt`, `ticket`, `pr`, `dir`, `repos` or `provider` filled in). `⌘↵` starts it, `esc` closes it.

## Quick session {#quick}

**Quick session** (`⇧⌘N`, `session.quick.start`, **Quick Session** on the start view, or right-click the tabs' `+`) skips the
launcher: it starts what Start would with nothing changed, a Work session on the default agent and model (what you
last started a session on, even if that session is gone; else the first that's signed in), sandboxed as `sandbox.default` says, with no repos and no prompt. Add
repos and say what to do once it's open.

## Prompt

What the agent should do. A **ticket** names the branch and goes to the agent too. **Review PR** asks for a pull
request's URL instead; a pull request's link pasted into the prompt picks Review PR with the link filled in.

Paste a screenshot (`⌘V`) into the prompt, paste copied files or drop them on it, as in a
[request's box](agent/requests#composer). They wait for the session, which copies them into its agent folder as it
starts, so the agent, sandboxed or not, gets them with its first request.

## Ticket

A ticket's ID in the ticket field (`ENG-2231`) expands into a card once a tracker's plugin knows it (Linear's does):
its key and state, its title, the start of its description, and what's on it (attachments, a linked PR, comments).
The ticket, with its comments and attachments, goes to the agent as context after your prompt; with no prompt of
your own, the ticket is the request. **✕** takes it off. Start waits while the card is still being looked up.

## Mode

The kind of session, and so the prompt pack its agent starts with: **Work** (the default) goes straight to the
worktrees; **Plan** drafts docs first and makes worktrees at Start work; **Review PR** checks out someone else's change
read-only. Work and Plan start with no repos too: a chat, or work whose repos come later. `h` and `l` move along the
strip.

The other kinds aren't modes here: a **job** runs from the Jobs page (`:help jobs`), and **New repo**, **Direct** or
any kind starts with `session.start {kind}` (from Lua, the omnibox or Ori). `session.new {kind}` opens the launcher on
any kind, and a plugin's kind is a mode here when it asks to be (`Launcher` on its kind).

## Agent

Claude, Codex or another provider, with its model, effort and what's left of its plan; or no agent at all. An agent
in a **Direct** session edits your real files. A provider that isn't signed in, or whose login has stopped working,
says so instead of its plan. A plugin can add an agent here, or take a built-in's place (`:help agent/plugins`).

Agents are found on your shell's `PATH`. Opened from the Finder, the Dock or a launcher rather than a terminal, Oriel
asks your login shell for it as it starts (`$SHELL -i -l`, its config files read, with `ORIEL_RESOLVING_ENVIRONMENT=1`
set so your config can skip anything slow), and keeps the desktop's directories after it. It takes the shell's ssh
agent too (`SSH_AUTH_SOCK`, when it's a socket that's there), so a key the shell's config reaches, such as one kept in
1Password, works for git and for the agent a sandbox is lent, as it does in a terminal.

When the ticket already has a session, Start continues it on the agent it runs on, and this says which in place of
the agents. **Start another** brings them back, for a new session on the ticket.

## Repositories

The repos the session works on: each gets a worktree, all on one branch. Pick a registered repo with **+ add**, or
type a checkout's path. The branch is the ticket's id as written (ENG-2231, then ENG-2231-2 if that's taken), or
with no ticket your name and the session's id (liam/k7m2q9xa), unless you name it. A session's id is short and its
own; its name is separate, and you can change it. To register a repo first, run `repos.add` with its `path`, or
`repos.clone` with a `url`.

## Runs in

Whether the agent runs in a sandbox (with the gateway for git and GitHub; on unless the `sandbox.default` setting says
`host`), and whether the sandbox's network is open or asks per new host.

**Sandbox type** shows when this machine can run more than one kind of sandbox: `docker`, a container, or `seatbelt`,
macOS's own sandbox. It starts at the `sandbox.backend` setting; the session keeps the one you pick.

**Allow sandbox customisation** (off by default) builds the session's sandbox on the base image with the primary
repo's `.oriel/sandbox.Dockerfile`. Off, the repo's file is ignored and the sandbox runs the base image
([Workspace](agent/workspace)).

## Recent prompts

The prompts recent sessions started with. Choosing one fills in its prompt, mode and repos again.

## Pre-flight

What starting will do: when worktrees are made, how many repos are fetched, the agent and its prompt pack, and where
it runs.

## Save as job

**Save as job** keeps the prompt to run again: it opens the New job dialog with the prompt, the agent and where it
runs filled in, and the launcher closes. A job names no repo or branch, so the repos you picked aren't kept: name
them in the prompt. See Jobs (`:help jobs`).
