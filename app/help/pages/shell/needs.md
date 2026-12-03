---
id: shell/needs
covers: [app.overlay.needs, needs.*]
related: [agent/asks, shell/tabs, shell/strip, shell/hud, plugins/lua, plugins/agentbus]
---

# What needs you

One queue of everything waiting on you, from every session and every source, oldest first: an agent's question or
permission, a reply it left you in a request, a connection or gateway call the sandbox holds, a security-key touch, a
review request, failing checks on your pull request, a question from someone else's agent. Each waits until it's
answered, withdrawn or snoozed; seeing it doesn't make it go. What's in a session you've ended or deleted waits on no
one, and leaves the queue with it.

## The pill {#pill}

**● 3 need you** in the title bar counts the queue; a click (or `⌘⇧I`) opens it. Each session's tab counts its own, in
the colour of its first, and Home's tab counts only what no session's tab shows: items in no session (a review
request, failing checks on your pull request, a question from someone else's agent) and those in a session whose tab
you've closed. With none of those waiting, Home's tab shows no count.

## The queue {#queue}

The queue opens under the pill, oldest first. Each row says what it is, whose and where, and when: a reply reads
**Is half-even right for JPY?** over **you asked · Claude answered · pricing-rounding · pricing/round.go:46** (a
reviewer's name in place of **you** when they asked). An item answered somewhere of its own (a question in its thread,
a reply in its request, a review request on the Reviews page) takes you there when you choose its row, or press `⏎` on
it. Another opens under its row, to be answered right there with its buttons or their keys. `j` and `k` move.

A reply open under its row leads with what the agent said, with **Open** and **Resolve**: Resolve settles the request
from the queue, without going to it.

## Filters {#filters}

**All**, **Me** (for you by name), **Agents** (your own agents' asks), **Bus** (other people's agents), **PRs** (your
pull requests and review requests) and **Sandbox** (held connections and gateway calls), for a long queue.

## Snooze {#snooze}

What you're ignoring on purpose, you snooze: `z` (or its row's **z**) puts an item aside until it changes, and `⇧Z`
for an hour. A snoozed item leaves the queue and the counts, and folds to **1 snoozed** at the queue's foot, where
**Wake** brings it back; it comes back on its own once it says something new, or its time is up.

## Going to it {#switcher}

`⌘J` goes to the oldest thing that needs you, in any session, landing where it's answered: the thread with its
question in view, the prompt raised, the request with its reply. Back (`nav.back`) returns you.

Hold `⌘` and tap `J` for the switcher: each tap moves down the queue, `↑` and `↓` move, and the item picked shows at
the right, answerable there. Let go of `⌘` to go to it; `Esc` stays where you are.

{{keys "needs.*"}}

## Peek {#peek}

Rest the pointer on a session's tab and a card opens under it: that session's first item, answerable right there,
and what its agent did last. Answering it answers in that session, and you stay where you are; **Open** `⏎` goes there.

## The strip {#strip}

While something needs you in another session, the session strip says where `⌘J` goes next: **⌘J next: flaky e2e
sweep ›**.

## Items {#items}

An item answers with its buttons, or with their keys while it has focus. One with a time limit shows a ring counting
down to it.

## On Home {#home}

Home › Now lists the queue too, oldest first, as the queue's rows: a click on one goes where it's answered. An item
with only buttons has them on its row; one with more to say (a question's text, a diff) has it open under its row,
without its title again. The snoozed fold at its foot.

## The queue's foot {#foot}

Plugins put what goes with the queue at its foot: agentbus's presence, **ACTIVE**, **IDLE** and **DND**, and the bus
you're on.

## Notices {#notices}

A notice that asks you something (a question), any plugin's, waits in the queue until you answer it, and is a toast
meanwhile ([Toasts](errors#toasts)): an answer in either place takes it from both. A question vim asks, such as
"Swap it? (y/n)", goes once the next key answers it. Notices that only tell you something stay toasts, and are kept in
the log.

## Dialogs {#dialogs}

A question that confirms something you just did (**Merge into main…**, discarding changes) is a dialog in the middle
of the window. Its buttons answer it; Escape or a click outside cancels it. A notice asks this way when it sets
`Confirm`; an item when it sets `Dialog`.

## Banners {#banners}

A security-key touch comes on its own at the top of the window, over everything, while it waits, so it's seen.

## Prompts {#prompts}

What holds an agent until you answer it is a prompt: a permission, a gateway's call (a push, leaving the
sandbox), a connection the sandbox holds, a question it asks, and a dialog on its terminal. A question in the console
in front is answered where it shows, without a prompt. It comes up in the middle of the window over a dimmed background, holding
the keys, so its keys (`y`, `a`, `⇧A`, `n`…) answer it, and `↑`/`↓` and `↵` pick from its list of answers ([The
prompt](agent/asks#prompt)); it says its place in its session's queue, `2 OF 3`. It waits until no key has gone down
for three seconds (`needs.prompt_pause`), so it never takes a key meant for what you're typing; if you've already
stopped, it comes up at once. Prompts come one at a time, in the order they came: once one is answered, here or
anywhere else, or the agent withdraws it, the next comes up straight away. Only the session in front prompts. A prompt
in a session behind waits, and that session's tab calls for you: it pulses in the prompt's colour a few times, then
stays lit until you go to it ([Session tabs](shell/tabs)), and going to it brings the prompt up at once. Escape, its
✕ or a click outside puts a prompt off: it waits on in the queue and the agent console, and comes up again the next
time its session comes to the front. An item is a prompt when it sets `Prompt`; one without a drawing of its own shows
as this prompt, its code as the detail and its actions as the answers.

{{options "needs"}}

## Waiting on you {#waiting}

While something holds the agent of the session in front, a bar under the session strip says so: **WAITING ON YOU**,
what it is (**Claude asks: Which rounding do you want for halves?**), and how many more wait. That's any prompt (a
permission, a gateway's call, a held connection, a question, a dialog on its terminal) and any banner of its own (a
lost login, a security key's touch). It stays until each is answered, whether it's up or put off, so a session stuck
on you always says so. **Answer** brings it up again at once, those put off too (`needs.prompt.open`).

## Adding items {#plugins}

Items come from needs sources (`uireg.NeedsSource`): the asks of every session are one; a plugin adds its own with
`oriel.needs.add`, and takes them away with `oriel.needs.remove` once they're answered. An item's `body` holds what
its buttons can't: a field to type an answer in. One answered on a page of its own sets `go`
(`uireg.NeedsItem.Go`), which `⌘J` and its row run.
