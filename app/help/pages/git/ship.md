---
id: git/ship
covers: [ship, git, pull-request, pr, ship.open, ship.commit, ship.push, ship.all.push, ship.sync, ship.raise, ship.all.raise, ship.pr.open, ship.rename, ship.branch.back, ship.branch.adopt, ship.merge, ship.default_branch.merge, ship.next_pr.start, ship.browse, ship.link.copy, ship.merge_method, code.setup.open, code.hosts, code.api]
related: [shell/navigator, agent/requests, files/explorer]
---

# Ship

Each project's way from uncommitted work to a merged pull request: **uncommitted → behind its base → unpushed → PR →
checks**. Each project ships on its own, in any order: commit and raise a PR in one, then another, then the next PR in
the first. The navigator's head has [Git](#git), every project's changes and commit box, and [Pull
requests](#prs), every PR the session raised; the Ship page has every project side by side. Each repo's node in the
navigator carries its next step, **Commit…**, then **Push**, then **Raise PR…** ([Repos](shell/navigator#repos)); its
**⋯** has that step, Git and its **Pull request** panel. Every step runs with your own git and your code host's account: the agent can draft a commit
or a PR, never send one. The PR's steps work on any code
host a plugin brings (GitHub is built in; GitLab and Azure DevOps are bundled), in its own words: **Raise MR** on GitLab.

## The page {#page}

**Ship page ⇉** on the Pull requests tool (`ship.open`) opens it. One column per project, its steps numbered down the left: a step that's done is ticked and folded to a line, the next
one to do is open. The chip by a project's name says where it stands: needs you (uncommitted work or conflicts), CI
running, CI failing, ready, merged. At the right: what has to happen before it ships, the order the PRs merge in, and
the session's ticket, whose key opens it in a tab of its own (`ticket.open`). `ship.refresh` reads every project again, fetching and asking GitHub.

More columns than fit scroll sideways. A project with nothing to ship (nothing uncommitted, no commits on its
branch, no pull request) gets no column: the line over the columns names them, and **Show** brings their columns
back.

## Git {#git}

**Git** is a tool in the navigator's head (`⌘⇧G`), its figure how many projects have changes to commit. **Commit…** on
a repo's node, or Git in its **⋯**, opens it on that project. Each project is a section: its branch and how far it is
from its base ("2 commits ahead of main · 1 behind", or "the default branch" when it's on it), **Rebase on main**, **Push** and **Rename…**, **Raise PR…** once it has commits and no pull request,
then what's uncommitted with its own commit box, and the commits left to push. On a branch other than the session's
it says so first (see [Branch](git/ship#branch)). **↺** on a file throws its changes away, after asking.

A project with nothing to do (nothing to commit, push or pull) folds to its heading, which says its branch and the
commits to push (↑) and to pull (↓); it opens by itself once it has something. A click on a heading folds or opens it,
and it stays as you left it until it's asked for again (its **Commit…**). A session of one project shows it alone. An
opened directory is a session too (a direct one, with no agent), so Git, Pull requests and Ship work there as they do
in any session.

## Signed commits {#signed}

When your git signs commits (`commit.gpgSign`), Oriel pushes only signed ones. **Push**, and a sandboxed agent's push,
refuse a branch with an unsigned commit that isn't on a remote yet, naming it. A sandbox has no key to sign with,
so its own git signs by a program that refuses and says to commit through the gateway (`oriel__commit`), which
signs on this machine. An agent outside a sandbox runs your git, which signs as it does for you; to stop it turning
signing off, deny `--no-gpg-sign` and `commit.gpgSign=false` in the agent's own permission rules.

## Pull requests {#prs}

**Pull requests** is a tool in the navigator's head: every pull request the session raised, by project. Its figure is
how many are open, red while one's checks fail or a reviewer has asked for changes.

- An open PR says its number and title (a click opens its tab), where it stands (open, draft, approved, changes
  requested, needs re-review), its checks, and the commits left to push to it, with **Push**.
- A project with commits of its own and no open PR has **Raise PR…**.
- Merged and closed PRs fold under **Done**; a click on one opens it on its code host.
- **Ship page ⇉** in its heading opens [the page](#page).

Each open PR is also a chip in the session's strip: the project (in a session of several), the number and its checks
(`api #812 ✗ CI`; ◌ running, ✓ passed). A click opens its tab. A PR's chip goes once it's merged or closed, and past
three the rest fold into one, **+n more**, which opens Pull requests.

## Branch {#branch}

**Rename…** renames the branch (`ship.rename`). It stops tracking the old name on origin, so the next push makes the
new one there. A branch whose PR is open isn't renamed: the PR would stay on the old one.

Each project of a session has a branch of the session's own, and Oriel pushes, pulls and raises PRs from that branch
only: never `main`, never another session's. The agent changes it with its own tools rather than with git:
`rename_branch` renames it (as **Rename…** does) and `new_branch` starts a fresh one off the repo's default branch,
freshly fetched, switching the worktree to it. `new_branch` refuses while there's uncommitted work, unless asked to
carry it over; the branch it leaves is kept on this machine, commits and all, and is no longer pushed. The agent's
notes in the workspace (`CLAUDE.md`, `AGENTS.md`) say which branch each project is on and to use these tools.

When a project's worktree is on a branch other than the session's anyway (the agent ran `git checkout -b`, say),
Oriel won't push it, and Git and the project's column on the Ship page say **Not on this session's
branch**, with two ways out:

- **Switch back to** the session's branch (`ship.branch.back`), carrying uncommitted work over where git can.
- **Make** the branch it's on **this session's branch** (`ship.branch.adopt`): from then on Oriel pushes it, and
  raises its PR from it. It's offered only when that's safe; otherwise it's off, saying why. The branch must not be
  detached, the repo's default branch or the branch the project merges into, or another session's (any session's
  project of the same repo, archived ones included). It must hold every commit of the session's branch, so nothing of
  the session's is left behind: a branch cut with git straight from `main` after the session has commits doesn't,
  while one cut before it has any does, since then there's nothing to leave (a session's branch that's gone, renamed
  with git, counts as held). And origin mustn't have a branch of that name already: it may be someone else's, and a
  push would replace it.

Nothing is adopted by itself: only the button, or the command, does it.

## Commit {#commit}

The uncommitted files, each with its lines added and removed. Untick a file to leave it out. The message starts as the
agent's draft; type to make it yours. Over **Commit** a line names the branch the commit goes on, the one checked out:
"api · on liam/feature". On the repo's default branch it says so in amber ("on main, the default branch"), as it does
with no branch checked out ("on no branch (detached HEAD)"). **Commit** commits with your git identity; **Commit all** on the page commits
each project with its message. While it commits the button says **Committing…** and the box can't be changed, until
the project's been read again and shows the commit; one git refuses says why, with the message kept.

## Drafts {#drafts}

The agent commits and pushes its work to the session's branch as it goes, never to the default branch unless you say
so. When its work goes quiet it saves a PR (`pr_draft`) for each project with changes, and a commit message
(`commit_draft`) for whatever it left uncommitted, without being asked; they show here marked with who drafted them, and **stale** once the code has moved on
since. When a turn ends with a draft missing or stale, Oriel asks the agent once for that code. What you type into the
commit box or the Raise PR tab is kept as yours ("written by you"): the agent isn't asked for it and can't overwrite
it. **Redraft** hands it back and asks the agent for a new one.

## Gates {#gates}

"Before this ships" lists the gates: the plan approved, threads resolved, tests run, and what plugins add (the verify
quiz, second opinion). A gate can offer a button on its row that works towards it: **Verify…** starts
the verify quiz (`git/verify`), **Review** gets a second opinion. A gate that doesn't apply is greyed out: the plan of work
started with no plan or ticket. A plugin can stop a commit with a veto hook on `ShipCommit`:
its reason shows in the commit box, and a rewrite can change the commit (add a trailer, say). A veto on `ShipRaise`
stops a raise the same way, the agent's included.

## Sync {#sync}

**Behind main** counts the commits the base has that the branch lacks, and says whether a rebase would conflict.
**Rebase** (or **Sync all**) fetches and rebases onto it, carrying uncommitted work over; one that conflicts is undone
and says where.

## Push {#push}

The commits origin hasn't got. **Push** pushes the session's branch, and only it. In an opened directory that's the
branch it's on now. Once every project's PR is open, the header offers **Push all** in place of a raise, for any with
commits to push (`ship.all.push`).

A step that can't run says why when the pointer rests on it: Push with no origin to push to, when not on a branch
or not on the session's,
or with nothing origin hasn't got; any step while another of the project's runs. Every disabled button with a
reason shows it the same way (`widget.ButtonOpts.Why`). The branch is pushed where git would push it:
`branch.<name>.pushRemote`, then `remote.pushDefault`, then `origin` ([Forks](#fork)). A repo with no remote named
`origin` is told so, with the names it has. The repo's remote is read again whenever its git config changes,
on **Read again** (↻), and on every read while it seemed to have none.

After a rebase, the branch has rewritten commits origin already has ("n rewritten"), and Push reads **Force push**.
It replaces origin's branch with a lease: only while origin still has what you last fetched and rebased from. If
someone else pushed to the branch since, the push is refused and nothing of theirs is lost: rebase again, then push.

## Raise PR {#raise}

**Raise PR…** opens a main tab. Its first line, **MERGES**, names both branches in the code host's order, the
branch merged into the one it merges into ("liam/feature → main"), and the commits it brings; then the title, the body (the agent's draft, else the first commit's message and the repo's template) with a preview,
reviewers (CODEOWNERS of the change first; add or take off any), and the session's other PRs it ships with, in merge
order. Typing in **Add a reviewer** offers the people and teams of the repo's org that match, as its code host lists
them (read once an hour): ↓ and ↑ move through them, ⏎ or Tab adds one, and a click adds one too. Any login or
`org/team` can still be typed and added with ⏎. **Push +
raise PR** pushes and raises it, **Raise as draft** raises it as a draft, **Save draft** keeps what's written. While
it's being created (or updated) the form is locked and says so beside a spinner. As soon as the code host answers,
the tab shows the PR itself (below), headed with a badge of where it stands: **Merged** (purple) or
**Closed** (red) over anything a reviewer said, then **Changes requested** (amber), **Approved** (green), **Draft** or
**Open**, and from Approved on its boxes are bordered in that colour; **Edit PR** there brings the form back, **Update PR** saves it and
**Cancel** leaves it as it was. **Push + raise all** raises every project's in merge order. A description is sent as
written: Oriel adds nothing to it, and takes out the list of linked PRs earlier versions added. A repo with a fork
beside origin also shows **PUSH TO** and **OPEN PR ON** above the title ([Forks](#fork)).

The session's agent can raise it too, when you ask it to, with its `pr_create` tool: the same push and raise, through the same
`ShipRaise` hooks, from its saved draft unless it gives a title and body. A sandboxed agent has the same through its
gateway, as `oriel__pr_create`, which asks you first.

## Forks {#fork}

A checkout can have a fork beside origin, the repo it was forked from. Add it as a remote of its own
(`git remote add fork https://github.com/you/api.git`). Then, on the Raise PR tab, **PUSH TO** picks the remote the
branch is pushed to, and **OPEN PR ON** the one its PR is raised on (`ship.remotes.set`, with `push` and `pr` as
remote names):

- Pushed to the fork, raised on origin: the usual fork PR. The PR names its branch by the fork's owner
  (`you:my-branch`), and its checks are read at its head commit.
- Pushed to origin and raised on origin: for a repo you can push to.
- Pushed to the fork and raised on the fork: a PR on your own fork's main.

The picks are kept in the repo's git config, for that branch only: the push in git's own `branch.<name>.pushRemote`,
the PR in `branch.<name>.orielPrRemote`. A pick that git would make anyway isn't written, so
`git config remote.pushDefault fork` makes the fork every branch's push by default. Behind, rebase and "push main
first" compare the branch with the PR remote's base (`fork/main`), which **↻** fetches too. Once the PR is raised its
remotes stay as they are: the rows say where it's pushed and where it's open. A PR pushed to one repo and raised on
another needs GitHub; other hosts take only the picks where both are the same remote.

## The PR {#pr}

The PR's number, title and state, its reviewers, **Ready for review** for a draft, **Merge…**, and **Open on GitHub ↗**
(or the project's code host). Plugins add buttons beside them (`oriel.ship.action`), such as one that asks your team's
chat to take a look.

Its **REVIEWERS** line, here and on the PR's tab, lists everyone asked and everyone who has reviewed, with where they
stand. On an open PR, each who has reviewed (approved, asked for changes or commented) and isn't asked now has **↻**
beside them (re-request review), as GitHub's sidebar does, whether or not you've pushed since: it asks them again on
the code host, where it can (GitHub). Their row says **asking…** until the PR, read again, has them asked, then
**re-requested** (**re-review** after an approval). A reviewer whose latest review is of an older commit says **changed since**, whatever they said:
you've pushed since they looked. While any do, **Re-request review** asks each of them at once, and the session's strip
offers the same as its next step (`⌘↵`). Someone who reviewed the PR as it is now isn't asked by it.

The **Pull request** panel in the dock reads top to bottom:

- **Header**: the title, a state chip (open, draft, merged, closed, drafting, not raised), the number and commits, and
  the branch it merges into. **↻** reads it again: fetches origin and asks the code host.
- **Checks**: one line for all of them (all passed, how many fail, how many run, none reported), then each failing or
  running check. The footer says when the code host was last asked and at which commit (`checked 28s ago · at
  c3f1a9e`); it turns amber when the answer is stale, red with why when the host couldn't be reached.
- **Reviews**: each reviewer and where they stand: approved, re-review (approved before the latest push, or asked again since), changes, commented or waiting,
  and **changed since** when their latest review is of an older commit. On an open PR, a reviewer who has reviewed and
  isn't asked now has **↻** (re-request review), as on the REVIEWERS line; they then show as re-requested, or re-review after an approval.
- **Branch**: committed, up to date with the base, pushed, and **On origin**: **new commits** when the PR's head isn't
  the commit checked out and nothing here waits to be pushed (someone else pushed). The footer says when git was read.

Once a project's PR is raised, its tab (**View PR** on the Pull request panel) is the PR as it stands: its title, its
link (click it to open the PR in the browser) with **Copy link** to share it, the checks as they run, the description
as it reads on the code host, and the review: each reviewer's thread and the conversation, with **Open** to take one
up in Requests. Its side has the [timeline](#timeline).

## The timeline {#timeline}

**TIMELINE**, at the side of a raised PR's tab (and of a review session's Brief), is what has happened to the PR,
oldest first, down a rail: who did what, in plain words, and how long ago. It was opened; a run of one person's pushes
with nothing between them is one line (**liam pushed 3 commits**, with the latest commit under it); each head's checks
once they've all finished (**CI failed · 2 checks**, **CI passed**), not each check; each review (**priya requested
changes**, **priya approved**) and comment; marked ready or made a draft again; retitled; closed, reopened and
**merged into main**. Its dot is green for an approval, passing checks and a pass, red for changes asked for, failing
checks and a close, purple for the merge, and quiet for pushes and comments. A click on one opens it on the code host:
the commit, the review, the checks. A long timeline shows its first event and its latest, its middle folded into
**Show 12 earlier events** until that's clicked.

It's read from the code host in one call when the tab first shows it, and again each time the PR is read again
(**↻**, a push, a poll). GitHub tells the lot; GitLab and Azure DevOps tell what their pull request says of itself:
when it was opened, its pushes, reviews and comments where their plugin gives them, the checks on its head, and
whether it's merged or closed. A plugin's code host gives its own with `timeline` (`oriel.code.host`).

## Merge {#merge}

**Merge…** first shows what stands in the way: review comments not resolved and the session's own open threads, each
counted ("2 reviewer comments, 1 Oriel thread unresolved"), changes still asked for, failing or running checks, a draft,
conflicts, behind its base, missing required reviews, and a PR before it in the merge order. **Show** opens one.
**Continue** merges anyway, **Cancel** doesn't; where the host would refuse (a conflict, a draft, required reviews),
Continue is off. With nothing in the way it's **Merge**. The method is `ship.merge_method` when the repo allows it, else
the repo's own default, else squash, and can be changed for this merge; **Delete the branch** deletes it on the host
after. It merges the commit the dialog showed: a push since makes the host refuse it. Plugins add reasons with the
`ShipMerge` hook. The agent can't merge.

Once every project's pull request is merged, the page's main button is **Finish session**, and so is the merged PR's:
it opens the End session dialog (see Session tabs). `session.archive_on_merge` archives the session by itself instead,
once nothing in its worktrees is uncommitted.

## Merge into main, without a PR {#merge-default}

**⋯ → Merge into main…** in Git (`ship.default_branch.merge`) merges the branch's commits into the repo's default
branch (origin's, as a local branch: `main` here) on this machine, after asking in a dialog in the middle of the window. It's a fast-forward where it can be,
else a merge commit; one that would conflict is refused, naming the files, and nothing changes. Where `main` is checked
out (your own checkout, say), that checkout moves to it, and only when it has no uncommitted changes. Nothing is
pushed: push `main` yourself when you're ready. Uncommitted work on the branch isn't merged: it comes along to the next PR.

## The next PR {#next}

Once a project's PR is merged, it moves on to the next PR by itself, with nothing asked: it brings the default branch
up to date and cuts a fresh branch from it, in the same worktree, whether the PR was merged from Oriel (**Merge…**,
**Merge into main**) or on GitHub. With the agent mid-turn, it waits for the turn to end, so the branch doesn't move
under it. What's on the old branch since the PR comes along: uncommitted changes, and commits that aren't pushed or
the PR's. Where git can't carry them (they conflict with the default branch), the project stays on its branch as it
was and a notice says why, with **Start next PR** (`ship.next_pr.start`) to try again once that's sorted. A PR closed
with work still on its branch offers **Raise a new PR…** instead; one closed with nothing left offers **Start next
PR**.

A PR that merged while Oriel wasn't looking (it was closed, say) leaves its project on its branch. Once the project
has commits since, past the PR's own, its next step is **Raise PR…**: it moves them to a fresh branch from the updated
base first, as above, then opens the Raise PR tab for the next PR. Push to the merged PR's branch is off meanwhile.

After **Merge into main**, the new branch starts from your local `main`: push `main` before raising its PR, or the PR
would show the merged commits again (the Pull request panel says **main pushed · n to push**). A project that moved
on from a merged PR still counts as merged for **Finish session**; with `session.archive_on_merge` on, a merge that
leaves every PR merged archives the session instead of starting the next PR.

**Previous** on the PR tab and the Ship page lists the PRs the session has moved on from, each with where it ended;
click one to open it on its code host.

## Code hosts {#hosts}

A project's PR goes to the code host its PR remote is on: origin, unless the branch picks another
([Forks](#fork)). github.com, gitlab.com and dev.azure.com are known by name. For
a server of your own, Oriel looks in turn at `code.hosts` (hostname → host), the servers gh and glab are logged into,
and then asks the server itself, once and without a token. A URL whose shape says whose it is (`/_git/` is Azure
DevOps) isn't enough to let that host's plugin reach the server: a notice offers to set it up. If none of those tells,
**Set up…** on the PR step asks you. **Set up…** (`code.setup.open`) is also where a server's token goes: the API URL
(`code.api` when it isn't the usual one), the token with the host's instructions and **Create a token ↗**, kept as
its own secret (`GITLAB_TOKEN:git.acme.corp`) and sent only to that server, by that host's plugin. It's asked once per
server and used for every repo on it. **None of these** leaves the server's PR steps off.

## Checks {#checks}

The checks on the PR's branch, with how long each took and, for a failing GitHub Actions job, the line of its log that
says what failed. **Fix CI with agent** writes a request asking the agent to fix it, with that line attached.

{{keys "ship.*"}}
