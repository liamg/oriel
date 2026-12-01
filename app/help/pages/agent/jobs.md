---
id: agent/jobs
covers: [jobs.open, jobs.new, jobs.run, app.overlay.jobs.form]
related: [agent/launcher, agent/stats, agent/requests]
---

# Jobs

A job is a saved prompt you press Run on. It names no repo or branch: the prompt names the repos it needs, and the
agent running it adds them, from the repos Oriel knows, as worktrees of the run's own. Each job is one file under
`~/.oriel/jobs`, and each run is a session of kind job in a fresh workspace, given the prompt as `JOB.md`.

Nobody is there to answer a run's questions, so its agent runs in its own auto mode: Claude's asks only of what it
judges risky. In a sandbox nothing asks; the sandbox is the gate. A call to an MCP tool asks you whatever the mode
([MCP calls](agent/asks#mcp)), and the run waits for your answer.

## The Jobs section {#page}

A section of [Home](shell/home): `:Jobs` or `⌘⇧J`, or **Jobs** in Home's column. The jobs on the left, the selected
one's prompt, schedule and runs on the right. **Stats** opens Home's Stats filtered to `kind=job`. `esc` goes back to
the session behind Home.

## The list {#list}

The jobs, the one that ran last first. Each says how its last run went, when, where it runs (sandbox, host, or
`sandbox.default`) and its schedule. `j`/`k` move; the filter narrows by title or prompt.

## A job {#job}

**Edit** (`e`) and **Duplicate** open the job in the dialog; **Delete** asks once more, then forgets the job: its
runs are sessions of their own and stay. **Run** (`⌘↵`) starts a run now. The prompt picks out the repos it names in
their colours.

## New job {#new}

`n` in Jobs, or **Save as job** in the launcher: a title (the prompt's first line when empty), the prompt, where it
runs, the agent with its model and effort, and its schedule. **Save** keeps it; **Save and
run** (`⌘↵`) runs it too.

## Schedule {#schedule}

Manual by default, or every weekday, weekly on a day, or on the days you pick, at a time in this machine's clock.
A run that's due while the last one is still going is skipped. Runs start while Oriel is open; one that came due
while it was closed runs once when it opens.

## Runs {#runs}

Newest first, filtered by status: **running**, **done** (the agent answered its request), **blocked** (it stopped to
ask, or answered `**Blocked:**`, and the run's request waits in Requests with its question) or **stopped** (stopped before either). Each row has
the repos it worked in, the agent's summary, its cost and how long it took. **Open** brings a live run's session to
the front, **Resume** starts its agent again, **Delete** throws its workspace away: the worktrees go, the repos stay.

## A run's session {#activity}

A run is a session of its own: it lands with the agent console open in the drawer, since it runs by itself and its
progress is the point. Its navigator leads with **Activity**, how it's going and its latest calls (◌ running, ✓ done,
✕ failed), then its repos. Its strip's steps are Running → Done.

## Cost {#cost}

A run's cost is **est.**, from its agent's own transcript, with a strip of its split by repo; under the pointer, the
split in full. A click opens the run's session stats.
