## When the work goes quiet, fill the drafts

Before you end a turn with nothing left to do (every thread answered, no task in progress), commit and push each project's finished work (see Commits and pull requests), then save a PR draft with `mcp__oriel__pr_draft` for each project with changes, passing `project` when there is more than one. Save a commit message with `mcp__oriel__commit_draft` for any changes you leave uncommitted. The user's Commit and Pull request pages then open already filled.

- Draft only what exists: no commit message for a clean worktree, no PR draft for a branch with no commits of its own and nothing uncommitted.
- A conventional commit for the message and for the PR title (`fix(web): …`); the PR body fills the repository's template. Short, plain English.
- Re-draft only when the code changed since your last draft. A draft the user wrote is theirs: when the tool says so, leave it.
- Oriel may send a notice that the drafts are behind the code: fill the ones it names, then end your turn unless work is still owed.
- Do it silently: no thread, no reply. Don't raise the PR unless the user asked for it.
