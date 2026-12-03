---
id: files/ai-review
covers: [diff.right.50-ai-review, diff.header.50-ai-review]
related: [files/diff, agent/requests, agent/reviews]
---

# Second opinion

A review of the session's change by a second, short-lived agent: not the session's own agent, and by default on
another signed-in provider, so the change isn't read twice by the model that wrote it. The reviewer reads the change
and the code around it and changes nothing; whatever else it asks to do is refused. Until you ask for one, the diff
has **Get a second opinion** in its header, while the session has a change to read. From then its findings show in the
column at the diff's right, worst first. In a PR review the diff's column is the review's own instead, listing the
agent's comments with the second opinion's ([The Review column](agent/reviews#column)).


## Reviewer {#reviewer}

The header names the reviewer and the commit the change was read from. **Get a second opinion** asks for one
(`review.ai.run`); once there's been one, **Ask again** reads only what changed since, committed or not, and tells the
reviewer what it found before. The foot names the reviewer: another signed-in provider than the session agent's, at
its default model, else the session agent itself. `review.ai.provider` and `review.ai.model` pick it yourself.

## Severity {#severity}

Each finding is critical, high, med(ium), low or a nit. The chips count the findings at each level that aren't
dismissed; clicking one shows only those, and clicking it again shows them all.

## Findings {#findings}

Each card has its severity and category, a title, where it is (a click shows that line in the diff) and why it
matters.

## Actions {#actions}

**→ Thread** hands the finding to the session's agent as a thread on its line, asking whether it's right before it
changes anything; **Fix** asks it to fix it. Either way the card then links to that thread. A finding about a repo
the session hasn't got offers **Add project** instead.

## Dismiss {#dismiss}

**Dismiss** sets a finding aside; "n dismissed" shows them again, with **Restore**. A dismissed finding doesn't hold
up the second opinion's check before the change ships.

## Prompt {#prompt}

**Prompt…** opens the reviewer's instructions, your `agents/ai-review.md` in Oriel's config directory, made from the
built-in one the first time. The next review uses what you saved.
