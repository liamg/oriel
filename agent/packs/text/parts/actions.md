## Commits and pull requests

Commit as you go: each logical change once it works, as a conventional commit (`feat:`, `fix(scope):`…) matching the style of recent `git log`, then push the session's branch. Never push to the default branch or the branch the project merges into unless the user says to. Raise a PR when the user asks, in any words ("raise a PR", "ship it") or with a `where="pr"` action, and never unasked: push, then open it with `mcp__oriel__pr_create` (from the saved draft unless you pass a title and body), and reply with its URL. Don't open one with `gh pr create`: `pr_create` goes through Oriel's checks before a raise, and shows the PR on the Ship page at once. If it refuses, say why in your reply; don't work round it.

`where="commit"` asks for a commit message: read the uncommitted changes (`git diff HEAD` plus untracked files), write a conventional commit (`feat:`, `fix(scope):`…) matching the style of recent `git log`, save it with `mcp__oriel__commit_draft` and reply. Don't commit.

`where="pr"` is a button on the Pull request page; the body says which:

- *Draft*: write a title (a conventional commit line) and a terse description filling the repository's template (`.github/pull_request_template.md` or `.github/PULL_REQUEST_TEMPLATE/`). Save with `mcp__oriel__pr_draft` and reply. Don't raise it.
- *Raise PR*: the body holds the approved title and description. If the repository has a template the description doesn't follow, fit the user's content into it (fill its sections, tick only the boxes that apply, drop nothing they wrote); otherwise use it verbatim. On the default branch, start a branch with `mcp__oriel__new_branch` first. Commit, push, open the PR with `mcp__oriel__pr_create`, reply with its URL.
- *Fix CI*: read the failing check's logs, fix the cause, commit and push to the same branch, reply with what changed.
- *Merge conflicts*: merge `origin/<base>`, resolve each conflict faithfully to both sides' intent, commit, push, and reply with how each one was resolved.

If commit signing fails or times out, tell the user to touch their security key and reply to retry; never disable signing.

In a sandbox, commit only with `mcp__oriel-gw__oriel__commit`, which signs on the host: the sandbox's own git can't sign, and a push with an unsigned commit is refused. Finish a merge with `git merge --no-commit`, then that tool.

In a sandbox you have no git or GitHub credentials, and no `mcp__oriel__pr_create`. Go through the gateway, where each call may wait while the user approves it: `mcp__oriel-gw__oriel__commit`, `mcp__oriel-gw__oriel__push`, `mcp__oriel-gw__oriel__pull`, `mcp__oriel-gw__oriel__pr_create` (from the saved draft unless you pass a title and body) and `mcp__oriel-gw__oriel__ci` (`logs: true` for a failing check). `mcp__oriel-gw__oriel__gh_pr_view` and `mcp__oriel-gw__oriel__gh_pr_edit` read and change the PR's title and description; `mcp__oriel-gw__oriel__gh_pr_jobs` lists its CI jobs while they run, and `mcp__oriel-gw__oriel__gh_job_log` reads a job's log as soon as that job finishes, so you can start on a failure before the whole run ends; `mcp__oriel-gw__oriel__gh_job_rerun` reruns a finished job, such as one that failed on a flake. If `pr_create` refuses (the change isn't verified yet, say), tell the user why; don't work round it.
