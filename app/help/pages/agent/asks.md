---
id: agent/asks
related: [agent/console, plugins/hooks]
---

# Waiting on you

When an agent wants something only you can give, it waits for a card's answer. Cards show in the agent console where
they arose, a [question](#question) in its thread, and every one in the [queue of what needs you](shell/needs) for
any session (with its name), whatever view is in front: `⌘J` goes to the oldest, and a security key's touch shows on
its own at the top of the window. What holds the agent until you answer it (a permission, a gateway's call such as a push or leaving
the sandbox, a connection the sandbox holds, a question, a dialog on its terminal) is a prompt in the middle of the
window instead, for the session in
front only, once you've stopped typing for a few seconds; a session behind calls for you from its tab
([Prompts](shell/needs#prompts)). A card that
comes while you're typing in a text field waits until you've stopped for a moment, so it doesn't cover what you're
writing or catch a key meant for it. A card at the top takes the keys as it shows, so its keys (`y`, `n`…) answer
it whatever had focus; for a moment as it appears they do nothing, and once it's answered the keys go back where they
were. A view opened after it takes them from it. A session's tab counts the cards waiting on it. A `Permission` hook can answer
before a card shows. A card's **Console** (`g`, `agent.console.open`), away from its session, brings it to the front with
the agent console open, so you can read what led to the ask before you answer it; a prompt steps aside
for it, and waits there to be answered.

## The prompt {#prompt}

A prompt says whose it is and its place in that session's queue (`2 OF 3`, counting those answered since none
waited), what the agent wants and where (the session, its branch, the working directory or the lines an edit
touches), and **WHY**: what the agent said last before it asked, three lines of it until you open **more**. Below
that is what it's about: a command in full, wrapped and never cut; an edit's diff; a tool's arguments, a line each,
long and nested values indented under their name; a gateway's call. However long, it scrolls inside its own box, no
taller than 40% of the window, so the answers always show: the wheel, `⇧↑`/`⇧↓` and `PgUp`/`PgDn` scroll it, and
it says how much is below. The answers are a list: `↑`/`↓` move the highlight and `↵` picks it, each answer's key
picks it at once, and a click picks a row. Each says at the right the rule it makes. A long answer wraps, never
cut, and answers that don't fit the window scroll inside their list, `↑`/`↓` bringing the highlighted one into
view. **Console** (`g`) takes you to
the session's console, where the ask waits with what led to it.

## Permission

The agent wants to run a command, edit a file or use a tool (an MCP server's, or a claude.ai connector's, which acts
as you). **Allow once** (`y`) lets this call through. **Allow for this session** (`a`) also makes the rule shown, so
the same kind of call goes through in this session from now on, after a restart too: `Bash(go test:*)` for commands
starting `go test` (one alone: chained, piped, redirected or with a `$(…)` in it, it asks again), `Edit` for edits, a tool's name for its calls. **Allow for all sessions** (`⇧A`) makes it a
rule for every session ([For all sessions](#all-sessions)). In a session that runs on this machine, not sandboxed, a
command's prompt also has **Allow ALL commands in this session** (`!`), in red: it makes the rule `Bash`, so every
command the agent runs in this session from now on goes through without asking, whatever it does, for the rest of
the session (it's listed under [Rules in force](agent/console#rules)). **Deny** (`n`) refuses it, and the agent reads that as the tool's result. Whatever the agent, an edit of your own checkout is refused before you're asked.

### MCP calls {#mcp}

Claude's every call to an MCP tool comes to Oriel, whatever mode it's in, sandboxed and in bypass too: a claude.ai
connector's (`mcp__claude_ai_…`) or one of your own servers'. Your rules and `Permission` hooks answer first, then
this prompt; **Allow for this session** or **for all sessions** makes a rule for that one tool. Oriel's own tools never ask, nor do the sandbox gateway's,
which holds its own calls ([Gateway](#gateway)). If Oriel can't be asked about a call, it's refused, never left to
Claude's mode. A tool your Claude settings deny is never offered, and on the host
one they allow goes through. An agent nobody watches, such as the [assistant](agent/assistant), asks nothing: what it
was allowed goes through and the rest is refused at once. Codex and other agents ask about an MCP call only when
their own gate does.

## Deny with a note

`⇧N` asks for a note before denying: why not, and what to do instead. The agent gets it with the denial.

## Network

The agent is trying to connect to a host, and the connection waits until you answer. Above the answers, choose what they apply to: the host
(`proxy.golang.org`), or every host under its domain (`*.golang.org`), with a click or `←`/`→`. **Once** (`o`) lets
this connection through; **Allow for this session** (`a`) allows what you chose for the rest of the session;
**Allow for all sessions** (`⇧A`) for every session; **Deny** (`n`) refuses it, and the agent sees a refused
connection.

## Gateway {#gateway}

The sandbox's gateway holds a call that leaves it, such as a push or opening a PR, until you allow or deny it. Its
answers are a permission's, the rule being the gateway's tool.

## For all sessions {#all-sessions}

**Allow for all sessions** makes a rule that every session meets before a prompt, after a restart too: a
permission's (`Bash(go test:*)`, `Edit`, a tool's name), a gateway's tool, or a host or domain
(`net(*.golang.org:443)`). They're kept in `~/.oriel/rules.json` and listed in Settings › rules, each with what it
answers and when it was made; **Remove** there, or `rules.remove {rule}`, makes what it let through ask again, and
`rules.add {kind} {rule}` makes one. A session's own rules are met first. From Lua or a plugin, `ask.answer` with
`decision = "always"` and `for = "all"` answers as `⇧A` does. Utility agents, such as Ori, never meet these rules:
they only do what they're allowed ahead.

## Question

The agent asks something with options: click one to answer. Where it takes several, pick them and press
**Answer**; or type your own answer and press `⏎`.

A question holds the agent until you answer it, so it comes up as a [prompt](shell/needs#prompts) in the middle of
the window, its options numbered (`1`, `2`… pick one) over a field for an answer of your own, unless the agent console
in front, or its thread open in Requests, shows it already: then it comes up once you leave. Put off, it waits in the [bar under the strip](shell/needs#waiting) until it's answered.
It's asked in a thread, and waits there too: at the foot of the thread's card,
between the editor's or the diff's lines and in Requests, as well as in the agent console. The agent says which thread
with `mcp__oriel__ask`; a question tool of its own that names none (Claude's) asks in the thread it's on (the one it's
working on, else one it was handed), else in the session's request, else in a general thread opened for it, which
keeps your answer and is resolved once you give it. The queue and the session's tab count it, and choosing it in the
queue (or `⌘J`) opens its thread. It stays in its thread until it's answered, wherever you answer it, or the agent
withdraws it: resolving the thread meanwhile leaves it there. From its field, `⇧⇥` moves back onto its options and
`Space` picks one.

Once answered, the question and your answer stay in the thread as its last two comments, marked **question** and
**answered**, so the conversation reads back whole.

## Login

The agent's login stopped working: an expired or revoked login, or none. Every session with that provider waits on
this card, and a notice says what to do. For a provider that signs in from Oriel (Codex), **Log in** (`l`) opens its
sign-in in your browser. Otherwise it opens the agent's own terminal with its login command typed (`/login` for
Claude); finish signing in there. A sandboxed agent never signs in in its own terminal, as its sign-in is a copy of
this machine's: its card's **Log in on this machine** opens a terminal on this machine (not in the sandbox) running
the provider's sign-in (`claude auth login`, `codex login`), and the sandboxes pick it up. Before asking, a sandboxed
agent is started once again with this machine's sign-in handed over afresh, as its copy may be one the machine has
renewed since. An agent with no way to sign in from here says what to run in a terminal. Once you're signed in the
cards go by themselves, and the sessions carry on: Oriel looks again each minute, and **Check again** (`c`) looks now.
A login that has only run out (Claude's, renewed only when claude runs) is renewed as it looks, the way starting Oriel
again renews it. To look, Oriel asks the provider whether this machine's sign-in works (Claude's usage API, which asks
no model), so a sign-in renewed by claude elsewhere counts though nothing on disk changed; each agent that lost its
login is then started again on this machine's sign-in, in the same conversation, with no need to restart Oriel.

## Terminal

The agent's own terminal shows a dialog that no hook passes on to Oriel, such as Claude's "Allow external CLAUDE.md
file imports?", and the agent waits until someone answers it there. A question or permission left unanswered until
the agent stops waiting on Oriel (Claude's hooks give up after ten minutes) goes the same way: its card goes, and the
agent asks again in its terminal (its question's choices, the plan's approval, a tool's permission), which this card
then shows. It comes up as a [prompt](shell/needs#prompts), and waits in the [bar under the
strip](shell/needs#waiting) until it's answered. It shows what the dialog asks. **Go to terminal** (`t`) opens the agent's raw terminal: answer the
dialog with the arrow keys and `⏎`, or `Esc`. The card goes once you do.

## Security key {#key}

A commit, push, fetch or rebase has waited five seconds: it's most likely waiting for a touch of your security key,
to sign or to reach the remote over ssh. Touch the key and the card goes once the operation finishes. **Cancel**
(`c`) stops the operation instead.

{{keys "ask.*"}}
