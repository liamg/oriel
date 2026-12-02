---
id: agent/workspace
covers: [workspace.open, session.rename, workspace.image.rebuild, workspace.restart, agent.permissions.dock.toggle, term.host.open]
related: [agent/permissions, agent/console, shell/navigator]
---

# Workspace

Where the session in front's agent works, the sandbox it runs in, and what it may do: a tab in the session. Open it
with **Workspace** in the navigator's head, a repo's `⋯` → **Workspace**, the session strip's `⋯` → **Workspace**, or
`workspace.open` (with `{tab}` for one tab); `⌘W` closes it. A repo's directory is also on its node in the navigator:
rest the pointer on it, or **Copy path** in its `⋯` ([navigator](shell/navigator#repos)).

## Overview

**Rename…** beside the session's name changes how it's shown (`session.rename`): ⏎ saves, Escape cancels. Its id,
branches and workspace stay as they are.

The session, the sandbox's backend, container and image, and every directory the session uses: each project's
checkout, the session's state, the scratchpad (the agent's temp dir), the sandbox's own directory, the agent's
home, its config in this sandbox (Claude's `CLAUDE_CONFIG_DIR`, Codex's `CODEX_HOME`), what it writes back to your
machine (Claude's transcripts) and the shared Go cache. A directory the agent sees somewhere else says where
("in the sandbox: /tmp/claude-501"). **Browse** opens it in Files; **Copy** copies its path. A running container's
mounts follow, each read-only or read-write.

**Restart sandbox** stops the agent once its turn ends and starts it again in a new sandbox, resumed: the
conversation carries on.

**Sandbox terminal** opens a shell in the sandbox, beside the agent: every terminal you open while a sandboxed
session is in front runs there. **Host terminal** (`term.host.open`) opens one on your machine instead, in the
workspace, with your own access.

## Files

The scratchpad, or any of the session's directories, as a tree. Opening a file opens it in the editor.

## Image

The image the sandbox runs, where it comes from (the base image, `sandbox.image`, or a repo's
`.oriel/sandbox.Dockerfile`), and its Dockerfile. **Rebuild image** builds it again without the cache, so its
downloads are fetched afresh, then restarts the agent on it once its turn ends.

The base image is pulled from `ghcr.io/liamg/oriel-sandbox`, built from the same Dockerfile for amd64 and arm64
(a release pins it by digest); when the pull fails, it's built here instead. **Rebuild image** always builds it here.

A repo's Dockerfile is used only by a session started with **Allow sandbox customisation** ticked
([New session](agent/launcher#runs-in)); otherwise the sandbox runs the base image. It's read from the repo's own
checkout, committed or not (keep it out of git with `.git/info/exclude`), else from its default branch; never from a
session's worktree.

A repo's Dockerfile adds to the base image: Oriel puts the base under it, so a new base or an edit to the file builds
it again (`RUN apt-get install -y …`). It can't replace the base: one with a `FROM` line of its own is refused, and
the session doesn't start until the line is removed. An image named in your settings is run as it is: Oriel doesn't
build it.

## Build log

The end of the image's last build, following a rebuild as it runs. **Copy** copies it.

## Permissions

What the sandboxed agent may do and the connections it made: see [Permissions](agent/permissions).
`agent.permissions.dock.toggle` docks the same view at the bottom instead.

A session whose agent runs on your machine has its directories only: no sandbox, image or permissions.

## The agent's tools {#tools}

Beside its provider's own, a session's agent has Oriel's tools, as `mcp__oriel__…`: `reply`, `thread`,
`comment` and `ask` (a question in a thread, which waits for your answer) for threads, `task_add`, `task_update` and `tasks` for the Tasks rail, `projects` to list the session's
projects, `repos` and `add_project` to bring another repo in, `commit_draft` and `pr_draft` for the Ship page's
drafts, and `test_run` to run tests as evidence. `ticket` reads a ticket from your trackers by its key and
`pull_request` a pull request from your code hosts by its URL. Plugins add more (language servers' lookups).

In a session with branches of its own, `rename_branch` renames a project's branch and `new_branch` starts a fresh one
off the default branch, so the agent never creates or switches branches with git: Oriel pushes only the session's
branch (see [Branch](git/ship#branch)).
