---
id: agent/assistant
covers: [assistant.toggle, assistant.open, assistant.close, assistant.say, assistant.send, assistant.new, assistant.stop, assistant.answer, assistant.pick, assistant.undo, assistant.result.open, assistant.talk.toggle, assistant.talk.cancel, app.overlay.assistant]
related: [agent/voice, agent/launcher, agent/jobs, agent/prompts]
---

# Ori, the assistant

Ori is Oriel's assistant: the logo's O come to life as a little matte orb, with two caret eyes and two floating
hands, sitting in a corner of the window. Click it, or press `⌘/`, and its window floats over whatever you're doing;
it stays on top until you minimise it with **–** or `esc`, and the conversation waits for you. A number on Ori's dot
counts what came in while its window was away. Drag the window by its title bar, resize it by its edges or bottom corners; it opens where you left it. It
doesn't take the keyboard: click the editor under it and type there.

Ask it "what needs me?", "review github.com/acme/api/pull/4410", "stop the rounding session", "run the deps sweep",
"where's that test I was working on?", "switch to the web project" or "how do I split the editor?". It reads before
it answers: your sessions and why each waits on you, what you changed and where you are, your pull requests and the
reviews waiting on you, your jobs, repos, plan usage and machines, these help pages, and whatever a plugin adds
(Linear tickets, say). It can search the web for news and the like (`assistant.web`).

It never waits on its own permission prompts or questions: nobody sees its agent's terminal. Its agent starts in a
mode that never asks (Claude Code's "don't ask"; Codex never asking, in a read-only sandbox; other agents' asks
refused as they come). It may use its Oriel tools and, with `assistant.web` on, the web search and fetch tools;
anything else it tries (a shell command, an edit, an MCP server's tool) is refused at once with a reason, and so is a question it would put
to you, so it carries on and says in its answer what you should do. A dialog its agent's terminal opens is cancelled.
The only thing it waits for is your yes on a confirmation card, and only for two minutes.

## The desk buddy {#buddy}

Ori sits in the bottom right of the window, just above the status line. Drag it anywhere: it keeps its distance from
the nearest corner, moves in only while the window is too small for that, and goes back when it grows. It fades a little while the pointer is over it, so it never hides
what's under it, and never takes the keyboard. Its eyes follow the pointer over it, and rubbing it, moving the
pointer back and forth across it, makes it laugh; rub on and it laughs harder. Left alone, every minute or two it
does something of its own: looks around, dances, stretches, yawns, nods off, juggles, sneezes, plays peekaboo and
more, never quite the same way twice. That stops while the pointer is over it, with reduced motion, and with
`assistant.personality` off.

Its face says what's going on. When something happens in a session it turns toward that session's tab and points at
it; its eyes go amber while a session needs you; it smiles `^ ^` and cheers when a pull request merges or a plan
finishes. Clicking it opens the window on the thread of the bubble that's up (a musing starts one of its own), or
with no bubble up on a new thread, ready to type in; clicked again, the window closes.
Right-click it and choose **Hide Ori**
to put it away (`assistant.buddy`); `⌘/` still opens its window.

Its resting face says how things stand: a broader smile while nothing waits on you, narrower eyes and a flatter
mouth while two sessions need you or CI is red on your pull request.

Now and then, about one turn in fifteen and never twice in an hour, Ori tucks a grim, true fact about the world into
an ordinary reply, and moves straight on. Never in a spoken turn, an urgent one, or when you sound fed up. What it may
say is the **Assistant asides** prompt on the Prompts page; `assistant.asides` turns them off.

## Push-to-talk {#talk}

Press `⌥Space` anywhere and Ori listens without opening its window: a bubble beside the buddy shows what it has
heard, and its face looks up at you, its head lifting as you speak. Pause, or press `⌥Space` again, and it's sent as a
spoken turn; `esc` drops it. The answer comes as a bubble, spoken when speech is on. It uses the same dictation as
the mic in text fields (`voice.dictation`).

To start a thread by voice instead, `⌘`-click the buddy (`Ctrl`-click on Linux). It listens the same way; pause,
or click the buddy again, and what you said starts a new thread with Ori's window open on it. `esc` drops it.

## Remarks {#remarks}

Now and then Ori speaks up by itself, when something notable happens: one of your pull requests merges or its checks fail, a plan's work finishes, or a plan window passes 80% of its usage (95% comes at once, with an
offer to stop the least urgent session). When a session's plan docs change, or its Start work is pressed, and another live
session on the same repo has a plan naming the same files or packages, Ori reads both and speaks up only if they
truly contradict, offering to open each. When a review is newly asked of you, Ori prepares a read of it (Ori sees the reviews the Reviews page lists,
with its filters, such as `reviews.max_age`): what it changes,
why, where to look first, and anything that looks off, with a link to review it (at most 5 a day; ask for more, "prep
#4421"; `assistant.prep` turns it off). When reviews wait on you and none of yours has gone in for an hour, Ori names
the one to do first (asked of you directly, then asked again, then the longest waiting), who asked, and how many wait
in all, with a button to review it; it's written from the Reviews page's list, with no turn, and comes at most once an
hour (`assistant.reviews.nudge` sets the minutes; 0 turns it off). It says why the moment matters, such as which plan the merge
finishes or what it unblocks, in a bubble beside the buddy.

What Oriel already shows you, Ori leaves alone: a session waiting on you (a question, a permission, a sign-in, an
agent's reply), and the notifications Oriel raises. Its face turns to the session and its eyes go amber, but it runs
no turn about it.

### When bubbles come {#bubbles}

What Ori says by itself, and answers that come while its window is shut, wait in a queue, most pressing first: what
needs you (CI broken, a plan window at 95%, an answer to you), then what
happened (merges, finished plans, clashes, review prep), then what's only of interest (reads, the morning brief, the
retro). One comes up at a time, in a lull: you're at Oriel, not typing, and no session has just come to need you (a permission prompt or question in the last 3 minutes; one that's waited longer on you holds nothing). With an agent
working, 20 seconds since your last key is a lull; with none, 2 minutes. After a bubble goes, the next waits at least
2 minutes more, so they never come in a row. What needs you comes at once, 3 seconds after your last key.

A bubble stays 12 seconds, or while the pointer is on it. One that goes unread stays in the queue and doesn't come up
again by itself. While anything waits, the top of the thread rail lists it under
**Unread**, in the order it would come: click a row to open its thread, or **Mark all read**. Opening a thread reads
what waits from it. What waits too long is let go (2 hours for reads, the brief and the retro; 8 for what happened),
and stays in its thread.

Each bubble offers what you'd do next. A button for a session you're not in takes you there; for the session in front,
it's that session's next step instead, such as **Start work** on a finished plan. **Discuss**, or clicking the text,
opens the remark's thread in Ori's window, and **✕** dismisses the bubble; it stays in its thread.

Something that needs you comes at once. Other moments wait for `assistant.remarks.gap` minutes since the last
remark, and the ones that pile up become one remark. Nothing comes while Oriel's window is behind another app, while
Ori is answering you or waiting on a card. It all waits until you're back. A remark is spoken only when speech is on
and you last talked to Ori by voice.

Say "quiet till 3" or "quiet for an hour", or choose **Quiet for an hour** on the buddy's right-click menu, and Ori
says nothing by itself until then. A small moon sits on the buddy, and it turns amber when something urgent is
waiting. `assistant.remarks` turns remarks off, and `assistant.personality` turns off everything Ori does by itself.
Its face still reacts either way.

## Musings {#musings}

Now and then, in a lull with nothing else to say, Ori says a passing thought: a musing. It comes in a bubble with no
thread, no buttons and no place in **Unread**; once it goes, it's gone. Most are written from your day, such as how
many agents are working, the merges so far or the hour, and cost nothing. A couple a day are thought up by the
provider's small model: about half wonder about being Ori, each from one of about twenty angles (is it alive, where
does it go when the window closes), never one used in its last 40 musings, which it keeps across restarts; the rest pass on a story from Hacker News' front page with a thought about it. To answer one, click its text: a
thread starts from it, and Ori knows what you're answering.

To hear one now, right-click the buddy and choose **Tell me a thought**. It comes at once, of either kind, and
doesn't count toward the day's musings.

They come only while `assistant.personality` is on, never sooner than 20 minutes after Oriel starts, at least 40
minutes apart, and at most `assistant.musings` a day (4; 0 for none), of which at most `assistant.musings.thought` (2)
are thought up. What the small model is told is the prompt **Ori's musings** in the settings.

## The morning brief {#brief}

The first time you're back at the window after 05:00, having been away six hours or more, Ori gives the morning brief:
a line on how things stand, then up to five rows (what merged, what waits on you, CI that broke, gaps, notes that came
due), each opening its session or pull request. It comes once a day, as a bubble and a **Morning brief** topic, and
takes in whatever was held for remarks while you were away. `assistant.brief` turns it off.

## Catch-up {#catch-up}

When you come back to a session you last had in front 30 minutes ago or more, and it has 3 or more new turns since,
its strip offers **Catch up · 14 turns since 09:12** for a minute. Click it and Ori recaps what the agent did and
decided and what it waits on, in a topic of its own where you can ask more. Nothing is generated until you click.
`assistant.catchup` turns it off.

## The Friday retro {#retro}

On Fridays from 12:00, the first time the window has focus, Ori looks back on your week: how much shipped and what
stood out, what kept blocking you, and which sessions took longest. It comes as a bubble and a **Friday retro** topic,
and is kept as a note (`retro-2026-w50`) so later conversations can refer to it. `assistant.retro` turns it off.

## Topics {#topics}

Each thing Ori raises by itself opens a topic of its own, named for what it's about and what happened:
`#4410 · merged`, `#4415 · CI red`, a gap's own words, or `Read · ` and what a read found.
Later moments about the same session, pull request or ticket that day join its topic, which takes the latest name
and moves to the top. Click a bubble to open its topic; what you say there is about it, and Ori knows which.

A question you ask outside a topic starts a thread of its own, named from it, so each conversation with Ori keeps to
itself. Ori's window has a rail of them: **+ New chat** at the top for a fresh one, then **Today**'s threads and
topics, then **History**: one with no word for a day moves there, and goes after 30 days. A topic Ori started that you
never wrote in goes sooner, after `assistant.threads.expire` hours (24; 0 keeps them), unless it's open or still
waits in **Unread**. One with a bubble
waiting shows bright. **«** at the top of the rail hides it, for a smaller chat, and **»** in the title bar brings it back; then, or when the window is narrower than
440 pixels, a dropdown in the title bar named for the open thread switches between them, with a filter for long lists. A card waiting for
your yes shows whichever is open. They're kept in `ori/topics.json` under Oriel's state directory.

To delete a thread, right-click its row and choose **Delete thread**, click the **🗑** on its row (it shows on the open
thread and the last one the pointer was on), click **🗑** in the title bar for the open one, or type `/delete`. It
goes from the rail with its messages, and anything it had waiting goes from **Unread**.

## Memory {#memory}

Ori keeps track of what belongs together: which sessions, pull requests, tickets, repos and branches go with each
other. Oriel builds this from what it already knows, such as a session's ticket and projects, the ticket keys in a
branch or PR title, and your trackers' tickets, and keeps it in `ori/links.json` under Oriel's state directory.
Ori reads it with its `links` tool, so it can say what a merge means for the rest of the work.

Ori also keeps notes: short things worth remembering across conversations, such as a goal you told it or a decision.
Each is a markdown file in `ori/notes`, at most 200 of them. Every conversation starts with a line per note. The
**Memory** section, at the top of Ori's wide window's side, lists them, with ↗ to open one in the editor and ✕ to delete it. Notes never
leave this machine except in Ori's own prompts.

## Gaps {#gaps}

Ori points out what looks ready or forgotten as a tip: a bubble written in code, with what it can do about it. A
tip runs no agent turn and makes no thread; **Discuss**, or a click on its text, starts a thread from it.

- a pull request merged while its ticket is still open: **Move it to Done**, after you say yes (a ticket several
  merged PRs name, once);
- a ticket in progress and yours, with no session or PR for two days: **Start on it**;
- a session with its work pushed but no pull request: open it, or, when it's in front, its next step;
- a session whose tasks are all done, with work not yet committed or pushed: the same;
- a pull request approved, with no changes asked for since, and not merged: the same;
- two sessions changing the same files in one repo: open either;
- a pull request naming no ticket, while other open PRs in its repo do.

The same tip doesn't come up again for a day. **Not now** on its bubble stops it coming up again at all. A tip
waiting its turn goes once what it's about is no longer true: Ori reads your tickets every ten minutes, and again as
soon as a tip's action has run, so a ticket you've moved to Done, there or in its tracker, isn't asked about after.

## Reads {#reads}

When nothing has happened for a while, at most every `assistant.reads.every` hours, Ori looks for something recent
you may want to know: news about the orgs your repos belong to, the company your git email is at, its competitors,
and whatever you've told it you care about. It raises at most one, with why it matters to your work, or nothing.
Reads need `assistant.web` and remarks on; `assistant.reads` turns them off.

Every link that comes up between you and Ori, in a conversation or a remark, is kept in `ori/seen.json` under
Oriel's state directory with a few words of where it came up. Ori checks a link there before raising it, so it never
raises one twice, and it can tell you whether you've talked about one before and what was said.

## What it sees {#aware}

Ori sees what's going on across your sessions: each session's conversation (your prompts and its agent's replies),
the comment threads and whether each waits on you or the agent, Oriel's notifications, and what happened lately. Ask
"what did I miss?" and it tells you what matters since you last looked. It reads code too, but never changes it: a
registered repo as it is on disk, or a session's worktree with its agent's work in progress. It won't read what git
ignores or what looks like a secret (`.env`, keys). When you ask for a change, it offers to start a session that makes
it.

## Screenshots {#screenshot}

Ask "what does this mean?" with a diagram on screen and Ori takes a screenshot to see what you mean. It paints
Oriel's window again itself, so it sees only Oriel and needs no screen-recording permission. Its own window and the
buddy are left out, and a ring marks where your pointer is. With the picture comes a map of the panes and the file the
editor is on. Shots are never saved: they go to Ori's agent with the turn and nowhere else.

## Steering the window {#steering}

It can bring a session or a project to the front, and show a file at a line in the editor. Ask for "that test I was
working on" and it finds the tests changed most recently, shows the likeliest, and asks whether that's it, with the
others as rows to pick from. Ask how to do something in Oriel and it searches these pages, answers from them, and
opens the page when you want to read it.

## What it runs on {#model}

The assistant is an agent of its own, with no session: a hidden one, started the way any
session's is (Claude Code in its terminal with Oriel's mod; never `claude -p`), on the provider's default model
unless `assistant.provider` and `assistant.model` say otherwise (`small` runs it on Claude's Haiku, quicker and cheaper). The chip in its title bar says which. It can't
edit code, run commands or post anywhere: every tool it has is one of Oriel's. What it's told is the **Assistant**
prompt on the Prompts page.

## Conversations {#conversation}

One conversation at a time. **New** in its title bar starts afresh, and so does the next thing you say after
`assistant.idle` minutes of quiet. Turns you type and turns you speak are marked as such for it, with the time.

## Its tools {#tools}

The chips over an answer are the tools it used for it. **Permissions**, in Ori's panel, sets what it may do with
each (see below). **Sources** there are what its tools read, and how long ago it last read each.

## Ori's panel {#panel}

**⚙** in Ori's title bar shows its panel beside the conversation, and **»** at the panel's top hides it; Oriel
remembers which. Until you choose, it shows by itself when the window is 760px wide or more. Drag the line before
it to make it wider or narrower (a double click puts it back); a window too narrow for both shows the panel in the
conversation's place.

- **Memory**: what Ori keeps about you, to read or forget.
- **Permissions**: each of its tools. One that acts, such as starting or stopping a session, is **Ask** (a card
  asks you first), **Allow** (it just does it, and you can still undo it) or **Off**. One that reads is **On** or
  **Off**. A tool that's off isn't given to Ori at all: its next conversation goes without it. They're kept in
  `assistant.allow` and `assistant.deny`. Ori never edits code, runs commands or posts anywhere, whatever these say.
- **What it does by itself**: switches for its personality, remarks, news reads, the morning brief, review prep,
  the Friday retro, catch-up chips, asides and web search.
- **Sources** and **Recent actions**: what it reads, and what it did lately.

A plugin offers it tools of its own with an agent tool `for` the assistant.

## Rows {#rows}

When an answer is a list of things to act on, each is a row: `⌘1`–`⌘9`, or a click, opens a row's session, link or
file, or asks about it.

## Confirmation cards {#confirm}

Starting a session, a review or a job, stopping a session, or messaging someone waits for your yes on a card that says
exactly what will happen: `y` or **Yes** does it, `n` or **No** doesn't. A card nobody answers in two minutes does
nothing. It never asks you to confirm in words.

## Undo {#undo}

What it did shows with a ✓, **Open** for what it made, and **Undo** with a countdown while it can be taken back: a
session it started is deleted, a rename goes back, a stopped session resumes. **Recent actions** lists the last few.

## The composer {#composer}

Type and press `⏎`, or click the mic to dictate. While it's answering, **Stop** (`⌘.`) ends
its turn.

## Commands {#commands}

A message that starts with one of these runs it in Oriel; it never reaches Ori's agent. Type `/` in the composer for
the list, and click one to fill it in.

| Command | What it does |
|---|---|
| `/new` | Starts a new thread. |
| `/exit` | Ends the thread and puts Ori's window away. |
| `/rename name` | Renames the open thread. |
| `/delete` | Deletes the open thread. |
| `/quiet minutes` | Ori says nothing by itself for that long, an hour if you give no minutes; `/quiet off` ends it. |
| `/unread` | Opens the thread of the next thing waiting. |
| `/clear` | Marks everything waiting read. |
| `/help` | Lists these. |
