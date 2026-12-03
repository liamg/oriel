---
id: shell/strip
covers: [app.strip]
related: [shell/tabs, agent/plan, agent/reviews]
---

# The session strip

One row across the window under the session tabs, for the session in front. It says what the session is and offers
what can be done with it, so neither moves as you go from view to view.

- **The kind**, outlined in its colour: work, plan (plan → work once work has started), review, job.
- **The name**. Double-click it to rename the session in its tab.
- **Its facts**: the branch and how far it's ahead, how many repos, the ticket (a click opens it), what its kind says of
  it (a review's pull request, a plan's readiness), each open pull request it raised with its checks (`api #812 ✗ CI`;
  a click opens it, and it goes once merged or closed: [Pull requests](git/ship#prs)), its tasks done, and the agent's
  state. When the window is too narrow for them, the last fold behind **…**.
- **Its actions**, at the right, with the next step last and big: **Start work** on a plan. An action that can't run yet
  is dimmed and says why ("3 threads open"), and a note beside it says how far it is ("3 open"). The right side never
  folds: the next step is in view at any width.
- **⋯**: Agent console, Workspace, Rename… and End session….

`⌘↵` takes the next step wherever focus isn't in a text field; in a field, `⌘↵` keeps its own meaning (it sends a
message, or submits a form).

A plugin's kind of session fills its own strip: `actions` on `oriel.session.kind` lists them, the primary one last,
`steps` its lifecycle, and `tone` colours its badge ([api](plugins/api)).

## Steps {#steps}

Before the actions, the session's lifecycle as its kind tells it, each step done (✓), where it is now (in the accent), or
ahead (dim); a click goes to it. Work has none: each of its repos ships on its own, its open pull requests chips among
the facts.

- **Plan**: Draft → Start work.
- **Review**: Brief → Read → Submit review. Read counts the files you've marked read.
- **Job**: Running → Done.

{{keys "session.primary.run"}}
