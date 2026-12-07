// Package assistant is Ori, the window's own agent: its window, its face, the tools it's given and the commands that
// drive it, over the conversation package's conversation.
package assistant

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/liamg/oriel/app/kit/work"
	"github.com/liamg/oriel/internal/clock"

	"github.com/liamg/oriel/agent/prompts"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/sessionkit"
	"github.com/liamg/oriel/conversation"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host/hostapi"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/search"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// The assistant, Ori: a floating window you ask "what needs me?", "review
// this PR" or "where's that test I was working on?", minimised to its face on the rail with a count of what's unread.
// Its agent is a utility agent (Claude in its PTY with the mod, never claude -p),
// offered only the agent tools for "assistant": the built-ins here, and any another feature or a plugin adds (the
// tickets' my_tickets). An act waits for your yes on a confirmation card (registry.AgentOwner), and what its tools did
// can be undone for a few seconds.
const (
	AssistantView     = kit.OverlayPrefix + "assistant"
	BuddyView         = kit.OverlayPrefix + "assistant-buddy"
	AssistantKeyMode  = "assistant"
	assistantHelp     = "agent/assistant"
	assistantPromptID = "assistant.system"
)

//go:embed assistant.md
var assistantPrompt string

// Assistant is Ori, the window's own agent: its window, its tools and the commands that drive it.
type Assistant struct {
	kit.Disposer
	ConfigDir, StateDir string
	Tools               *search.Tools // the machine's search tools, for code_search
	h                   plugin.Host
	talk                talk
	topics              topics
	asides              asides
	brief               brief
	retroTimer          clock.Timer
	stuck               stuck
	catch               catchup
	clashSeen           map[string]bool // plan pairs checked, by their docs' versions
	shooting            bool            // a screenshot is being painted: Ori's own window and face stay out of it
	conv                *conversation.Conversation

	// On the loop.
	open       bool
	draft      string
	focus      bool            // the composer takes focus next frame
	focused    map[string]bool // the confirmations that have asked for focus once
	scroll     widget.Scroll
	sideScroll widget.Scroll
	spoken     int // the last reply said aloud
	seen       int // the last entry shown in the window: what's after it is unread
	win        widget.WindowState
	placed     render.Rect // where the window was last saved

	watcher   watcher   // on the loop, but for its moments, under mu
	face      face      // where the face looks, and its mood
	buddy     buddy     // the desk buddy, on the loop
	remarks   remarks   // moments waiting for a remark, on the loop
	bubbles   bubbles   // what Ori said by itself, beside the buddy
	links     linkMap   // what belongs together, on the loop
	memo      []note    // the notes, as the Memory section shows them
	linksSeen seenLinks // the links raised, and the reads' timer

	work   work.Work   // the agents' pumps
	places work.Writer // the window's place, saved

	mu  sync.Mutex
	ran string // what the conversation runs on: "claude · haiku"
}

func (x *Assistant) Manifest() plugin.Manifest { return plugin.Manifest{ID: "assistant"} }

func (x *Assistant) Activate(_ context.Context, h plugin.Host) error {
	x.h = h
	x.focused = map[string]bool{}
	if d, err := prompts.Prepare(prompts.Def{ID: assistantPromptID, Group: "Assistant", Label: "The assistant",
		Help:    "What the assistant is told as each conversation starts. A conversation already going keeps the text it started with.",
		Vars:    []prompts.Var{{Name: "date", Desc: "today, with the weekday, the time and the time zone"}},
		Default: strings.TrimSpace(assistantPrompt)}, kit.Prompts(h)...); err == nil {
		x.Add(h.Contribute(d))
	}
	if d, err := x.asidesDef(); err == nil {
		x.Add(h.Contribute(d))
	}
	for _, o := range []registry.OptionSpec{
		{Name: "assistant.provider", Type: registry.String, Choices: kit.ProviderChoices(h), Default: "auto",
			Help: "The agent the assistant runs on, by its provider's name; auto picks the first installed and signed in."},
		{Name: "assistant.model", Type: registry.String, Default: "default", Choices: func() []string { return []string{"default", "small"} },
			Help: "The assistant's model: default, the provider's default model; small, its small one (Claude's Haiku); or a model's name."},
		{Name: "assistant.web", Type: registry.Bool, Default: true,
			Help: "Let the assistant search the web, for news and anything happening in the world."},
		{Name: "assistant.buddy", Type: registry.Bool, Default: true,
			Help: "Show Ori as a desk buddy in a corner of the window; click it to open Ori, drag it anywhere."},
		{Name: "assistant.personality", Type: registry.Bool, Default: true,
			Help: "Let Ori speak up by itself and be playful: remarks, briefs, stories and its little moments. Off, it answers when asked and its face still reacts."},
		{Name: "assistant.idle", Type: registry.Int, Default: 15, Min: 1, Max: 24 * 60, Step: 5,
			Help: "Minutes of quiet after which a conversation ends; the next starts afresh."},
	} {
		o.Scopes = registry.ScopeUser
		x.Add(h.Option(o))
	}
	for _, o := range slices.Concat(x.remarkOptions(), x.readOptions()) {
		o.Scopes = registry.ScopeUser
		x.Add(h.Option(o))
	}
	x.watchOptions()
	x.Add(registry.DisposeFunc(x.stopTimers))
	x.conv = conversation.New(x.startAgent)
	x.conv.Preamble = func() string { return noteIndex(x.notes()) }
	x.conv.Progress = assistantProgress
	x.conv.Changed = func() { h.Do(x.changed) }
	x.setIdle()
	x.Add(h.Options().Watch("assistant.idle", func() { h.Do(x.setIdle) }))
	x.Add(registry.DisposeFunc(x.conv.Close))
	x.Add(&x.work)
	x.Add(registry.DisposeFunc(x.places.Wait))
	x.Add(h.Contribute(registry.Busy{Name: "assistant", Busy: x.places.Busy}))
	x.Add(h.Contribute(x.catchPart()))
	x.Add(h.Contribute(registry.AgentOwner{Agent: kit.AssistantAgent, Confirm: x.confirm, Acted: x.acted}))
	x.Add(h.Contribute(uireg.NeedsSource{Name: kit.AssistantAgent, Items: x.needsItems}))
	for _, t := range slices.Concat(x.tools(), x.awareTools(), x.codeTools(), x.remarkTools(), x.linkTools(), x.noteTools(), x.agentTools(), x.readTools(), []registry.AgentTool{x.shotTool()}) {
		t.For, t.Source = []string{kit.AssistantAgent}, "builtin:assistant"
		x.Add(h.Contribute(t))
	}
	tell := x.tellTool()
	tell.Source = "builtin:assistant"
	x.Add(h.Contribute(tell))
	for _, c := range slices.Concat(x.commands(), x.talkCommands()) {
		x.Add(h.Command(c))
	}
	for _, k := range x.talkKeys() {
		x.Add(h.Keymap(k))
	}
	x.Add(h.Contribute(registry.KeyLayer{Name: "assistant.talking", Mode: TalkKeyMode, Active: func() bool { return x.talk.on }}))
	x.Add(h.Keymap(registry.Keymap{Mode: "global", Keys: "<D-/>", Command: "assistant.toggle", Desc: "Ori"}))
	x.Add(h.Keymap(registry.Keymap{Mode: AssistantKeyMode, Keys: "<Esc>", Command: "assistant.close", Desc: "Minimise"}))
	x.Add(h.Keymap(registry.Keymap{Mode: AssistantKeyMode, Keys: "<D-.>", Command: "assistant.stop", Desc: "Stop its turn"}))
	for n := 1; n <= 9; n++ {
		x.Add(h.Keymap(registry.Keymap{Mode: AssistantKeyMode, Keys: fmt.Sprintf("<D-%d>", n), Command: "assistant.pick",
			Args: registry.Args{"n": n}, Desc: fmt.Sprintf("Pick row %d", n)}))
	}
	x.Add(h.View(BuddyView, uireg.ViewFunc(func(uireg.ViewCtx) ui.Node {
		return &ui.Func{Key: "ori-buddy", Fn: func(c *ui.Ctx) {
			if !x.shooting {
				x.talkFrame(c)
				x.trackFocus(c)
				x.buddyView(c)
				x.bubbleView(c)
			}
		}}
	})))
	x.loadBuddy()
	x.watch()
	x.loadLinks()
	x.loadTopics()
	x.loadBrief()
	x.retroSoon()
	x.pollElsewhere()
	x.reloadNotes()
	x.readSoon()
	x.win.Rect = x.loadPlace()
	x.placed = x.win.Rect
	x.Add(h.View(AssistantView, uireg.ViewFunc(func(uireg.ViewCtx) ui.Node { return &ui.Func{Key: "assistant", Fn: x.window} })))
	return nil
}

func (x *Assistant) commands() []registry.Command {
	isOpen := func(registry.Args) bool { return x.open }
	return []registry.Command{
		{ID: "assistant.toggle", Grant: registry.Open, Title: "Open Ori, the assistant, or minimise it", Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error {
			x.setOpen(!x.open)
			return nil
		}},
		{ID: "assistant.open", Grant: string(plugin.CapAgentPrompt), Title: "Open Ori, the assistant; with {text}, ask it that", Args: []registry.Arg{registry.StringArg("text")}, Run: func(_ registry.Ctx, a registry.Args) error {
			x.setOpen(true)
			x.conv.Say(a.String("text"), false)
			return nil
		}},
		{ID: "assistant.close", Grant: registry.Open, Title: "Minimise Ori, the assistant; the conversation waits", Available: isOpen,
			Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error { x.setOpen(false); return nil }},
		{ID: "assistant.say", Grant: string(plugin.CapAgentPrompt), Title: "Ask the assistant something: {text}; {voice} when it was spoken, so its answer is",
			Args: []registry.Arg{registry.StringArg("text"), registry.BoolArg("voice")}, Run: func(_ registry.Ctx, a registry.Args) error {
				if strings.TrimSpace(a.String("text")) == "" {
					return errors.New("nothing to say")
				}
				x.sayIn("", a.String("text"), a.Bool("voice"))
				return nil
			}},
		{ID: "assistant.send", Grant: string(plugin.CapAgentPrompt), Title: "Send what's in the assistant's composer", Available: isOpen, Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error {
			x.send()
			return nil
		}},
		{ID: "assistant.new", Grant: registry.Open, Title: "Start a new conversation with the assistant", Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error {
			x.conv.Clear()
			x.openTopic("")
			return nil
		}},
		{ID: "assistant.stop", Grant: string(plugin.CapSessionControl), Title: "Stop the assistant's turn", Available: func(registry.Args) bool { return x.conv.Busy() },
			Args: registry.NoArgs, Run: func(ctx registry.Ctx, _ registry.Args) error { return x.conv.Interrupt(ctx) }},
		{ID: "assistant.answer", Grant: string(plugin.CapGate), Title: "Answer the assistant's confirmation: {yes} or not; {id}, else the oldest waiting",
			Available: func(registry.Args) bool { return len(x.conv.Waiting()) > 0 },
			Args:      []registry.Arg{registry.StringArg("id"), registry.BoolArg("yes")},
			Run:       func(_ registry.Ctx, a registry.Args) error { return x.answer(a.String("id"), a.Bool("yes")) }},
		{ID: "assistant.pick", Grant: string(plugin.CapAgentPrompt), Title: "Pick row {n} of the assistant's last answer: open its session or link, or ask about it",
			Args: []registry.Arg{registry.IntArg("n")}, Run: func(_ registry.Ctx, a registry.Args) error { return x.pick(a.Int("n")) }},
		{ID: "assistant.undo", Grant: registry.Open, Title: "Undo what the assistant did: {id}, else the latest it can undo",
			Args: []registry.Arg{registry.StringArg("id")}, Run: func(_ registry.Ctx, a registry.Args) error { return x.undo(a.String("id")) }},
		{ID: "assistant.result.open", Grant: registry.Open, Title: "Open what the assistant's action made: {id}, else the latest",
			Args: []registry.Arg{registry.StringArg("id")}, Run: func(ctx registry.Ctx, a registry.Args) error { return x.show(ctx, a.String("id")) }},
	}
}

func (x *Assistant) str(name string) string {
	s, _ := registry.Option[string](x.h.Options(), name, registry.At{})
	return s
}

func (x *Assistant) bool(name string) bool {
	b, _ := registry.Option[bool](x.h.Options(), name, registry.At{})
	return b
}

func (x *Assistant) setOpen(open bool) {
	x.open = open
	if open {
		if log, _ := x.conv.Log(); len(log) > 0 {
			x.seen = max(x.seen, log[len(log)-1].Seq)
		}
		x.clearBubbles()
		x.focus = true
		x.scroll.Follow = true
	}
}

// unread is how many of its messages you haven't seen: the bubbles waiting, and the answers, questions and failures
// that came while the window was closed and didn't become bubbles.
func (x *Assistant) unread() int {
	log, _ := x.conv.Log()
	n := len(x.bubbles.stack)
	for _, e := range log {
		if e.Seq > x.seen && !x.bubbles.took[e.Seq] && (e.Kind == conversation.KindReply || e.Kind == conversation.KindConfirm || e.Kind == conversation.KindError) {
			n++
		}
	}
	return n
}

// send says what's in the composer.
func (x *Assistant) send() {
	if strings.TrimSpace(x.draft) == "" {
		return
	}
	x.sayIn(x.topics.open, x.draft, false)
	x.draft = ""
	x.talk.after, x.talk.sent = 0, false
	x.scroll.Follow = true
}

// sayIn says text in a topic ("" is Chat), the agent told which.
func (x *Assistant) sayIn(id, text string, voice bool) {
	fresh := id == ""
	if fresh {
		id = x.chatTopic(text)
		x.openTopic(id)
	}
	x.topics.sayIn = id
	var notes []string
	if tp := x.topic(id); tp != nil && !fresh {
		notes = append(notes, fmt.Sprintf("about the topic %q", tp.Name))
	}
	if x.asideAllowed(text, voice) {
		notes = append(notes, asideNote)
	}
	x.conv.SayNoted(text, voice, strings.Join(notes, ", "))
}

// watchOptions has the timed work follow the options that turn it on and off.
func (x *Assistant) watchOptions() {
	for _, name := range []string{"assistant.personality", "assistant.remarks", "assistant.reads", "assistant.reads.every", "assistant.web", "assistant.retro"} {
		x.Add(x.h.Options().Watch(name, func() {
			x.h.Do(func() {
				x.readSoon()
				x.retroSoon()
				x.stuckSoon()
				x.pollElsewhere()
				if !x.remarking() {
					x.remarks.queue = nil
					x.clearBubbles()
				}
			})
		}))
	}
}

// stopTimers stops the timed work.
func (x *Assistant) stopTimers() {
	if x.linksSeen.timer != nil {
		x.linksSeen.timer.Stop()
	}
	if x.links.timer != nil {
		x.links.timer.Stop()
	}
	if x.remarks.timer != nil {
		x.remarks.timer.Stop()
	}
	if x.retroTimer != nil {
		x.retroTimer.Stop()
	}
	if x.stuck.timer != nil {
		x.stuck.timer.Stop()
	}
	if x.catch.timer != nil {
		x.catch.timer.Stop()
	}
}

// setIdle has the conversation's quiet end it after assistant.idle, re-arming one waiting now.
func (x *Assistant) setIdle() {
	x.conv.SetIdle(time.Duration(max(1, x.optInt("assistant.idle"))) * time.Minute)
}

// changed is the log changing: it's redrawn, a spoken turn's answer is said, what Ori said by itself bubbles up, and
// a remark held by the turn may go.
func (x *Assistant) changed() {
	log, _ := x.conv.Log()
	x.fileEntries(log)
	x.bubbleUp(log)
	x.noteLinks(log)
	x.remarkSoon()
	for _, e := range log {
		if e.Seq <= x.spoken || e.Kind != conversation.KindReply || e.How != "" {
			continue
		}
		x.spoken = e.Seq
		if e.Voice && e.Text != "" && x.h.Available("voice.speak", nil) {
			kit.RunOrNotify(x.h, "assistant", "voice.speak", registry.Args{"text": e.Text})
		}
	}
	x.h.Redraw()
}

func (x *Assistant) optInt(name string) int {
	n, _ := registry.Option[int](x.h.Options(), name, registry.At{})
	return n
}

// Prompt is what the assistant is told as a conversation starts: the user's version of it, filled in.
func (x *Assistant) Prompt() string {
	registered := kit.Prompts(x.h)
	o := prompts.Store{Dir: x.ConfigDir, Registered: registered}.Load()
	p := o.Render(assistantPromptID, map[string]string{
		"date": x.h.Clock().Now().Format("Monday 2 January 2006, 15:04 MST"),
	}, registered...)
	if x.bool("assistant.personality") {
		p += "\n\n" + o.Render(asidesPromptID, nil, registered...)
	}
	return p
}

// startAgent starts the conversation's agent: a utility agent.
func (x *Assistant) startAgent(ctx context.Context, first string) (conversation.Agent, error) {
	c, err := sessionkit.SessionCalls(x.h)
	if err != nil {
		return nil, err
	}
	spec := hostapi.UtilitySpec{Name: kit.AssistantAgent, Provider: kit.BlankIfDefault(x.str("assistant.provider"), "auto"), Model: x.str("assistant.model"),
		Pack: x.Prompt(), Prompt: first, Web: x.bool("assistant.web")}
	u, err := c.StartUtility(context.Background(), spec)
	if err != nil {
		return nil, err
	}
	ready := u.Ready()
	x.mu.Lock()
	x.ran = strings.Trim(ready.Provider+" · "+ready.Model, " ·")
	x.mu.Unlock()
	a := &utilityAgent{u: u, sig: make(chan conversation.Signal, 64)}
	if !x.work.Loop(a.pump) {
		close(a.sig)
	}
	return a, nil
}

// runsOn is what the conversation runs on, as the drawer's chip says: the model, else the option's.
func (x *Assistant) runsOn() string {
	x.mu.Lock()
	defer x.mu.Unlock()
	if _, model, ok := strings.Cut(x.ran, " · "); ok && model != "" {
		return model
	}
	return cmp.Or(x.str("assistant.model"), cmp.Or(x.ran, "default model"))
}

// utilityAgent is a utility agent as the conversation drives it.
type utilityAgent struct {
	u   hostapi.Utility
	sig chan conversation.Signal
}

func (a *utilityAgent) Send(ctx context.Context, text string) error { return a.u.Send(ctx, text) }
func (a *utilityAgent) Interrupt(ctx context.Context) error         { return a.u.Interrupt(ctx) }
func (a *utilityAgent) Signals() <-chan conversation.Signal         { return a.sig }
func (a *utilityAgent) Close() error                                { return a.u.Close() }

func (a *utilityAgent) pump(ctx context.Context) {
	defer close(a.sig)
	for {
		var ev hostapi.UtilityEvent
		select {
		case <-ctx.Done():
			return
		case e, ok := <-a.u.Events():
			if !ok {
				return
			}
			ev = e
		}
		var s conversation.Signal
		switch ev.Type {
		case "turn-start":
			s = conversation.Signal{Kind: conversation.TurnStarted}
		case "message":
			s = conversation.Signal{Kind: conversation.Said, Text: ev.Text}
		case "tool-call":
			s = conversation.Signal{Kind: conversation.UsedTool, Tool: ev.Tool}
		case "turn-end":
			s = conversation.Signal{Kind: conversation.TurnEnded}
		case "failure":
			s = conversation.Signal{Kind: conversation.Failed, Text: ev.Text}
		case "exited":
			s = conversation.Signal{Kind: conversation.Exited, Text: ev.Text}
		default:
			continue
		}
		select {
		case a.sig <- s:
		case <-ctx.Done():
			return
		}
	}
}

// confirm is the assistant's owner asking you about an act: its card is in the drawer, and in the queue of what needs
// you; the act waits for your answer.
func (x *Assistant) confirm(ctx registry.Ctx, tool string, c registry.Confirmation) (bool, error) {
	x.h.Redraw()
	switch x.conv.Confirm(ctx, tool, c.Line, c) {
	case conversation.Yes:
		return true, nil
	case conversation.No:
		return false, errors.New("the user said no, so nothing was done")
	case conversation.NoAnswer:
		return false, fmt.Errorf("the user didn't answer within %s, so nothing was done", x.conv.ConfirmWait.Round(time.Second))
	}
	return false, registry.ErrNotConfirmed
}

// acted is what a tool did, kept in the log with its undo.
func (x *Assistant) acted(_ registry.Ctx, tool string, a registry.Acted) {
	act := conversation.Act{Tool: tool, Line: a.Line, Detail: a.Detail, Open: a.Open, OpenArgs: a.OpenArgs}
	if a.Undo != nil {
		act.Undo = func(ctx context.Context) error { return a.Undo(ctx) }
	}
	x.conv.Acted(act)
}

func (x *Assistant) answer(id string, yes bool) error {
	if id == "" {
		w := x.conv.Waiting()
		if len(w) == 0 {
			return errors.New("nothing is waiting for an answer")
		}
		id = w[0].ID
	}
	if !x.conv.Answered(id, yes) {
		return errors.New("that's no longer waiting for an answer")
	}
	x.focus = true
	return nil
}

// lastItems are the rows of the latest reply that offers some.
func (x *Assistant) lastItems() []conversation.Item {
	log, _ := x.conv.Log()
	for _, e := range slices.Backward(log) {
		if e.Kind == conversation.KindReply && len(e.Items) > 0 {
			return e.Items
		}
	}
	return nil
}

// pick does what row n of the latest answer offers: opens its session or link, else asks about it.
func (x *Assistant) pick(n int) error {
	items := x.lastItems()
	if n < 1 || n > len(items) {
		return fmt.Errorf("there's no row %d", n)
	}
	return x.pickItem(items[n-1])
}

// pickItem does what a row offers: opens its session, link or file, calls its tool, else asks about it.
func (x *Assistant) pickItem(it conversation.Item) error {
	switch {
	case it.Session != "":
		return x.h.Run(context.Background(), "session.open", registry.Args{"id": it.Session})
	case it.URL != "":
		return kit.OpenURL(x.h, it.URL)
	case it.Tool != "":
		return x.runItem(it)
	case it.File != "":
		args := map[string]any{"path": it.File, "line": float64(it.Line), "project": it.Project}
		plugin.Go(x.h, "the assistant's row's file", func() {
			if _, err := x.toolFocusFile(context.Background(), args); err != nil {
				x.h.Do(func() { x.report(err) })
			}
		})
		return nil
	}
	x.conv.Say("Tell me more about "+it.Title, false)
	return nil
}

// action is the action {id}, else the latest that offers what's asked.
func (x *Assistant) action(id string, ok func(conversation.Entry) bool) (conversation.Entry, error) {
	log, _ := x.conv.Log()
	for _, e := range slices.Backward(log) {
		if e.Kind == conversation.KindAction && (id == e.ID || id == "" && ok(e)) {
			return e, nil
		}
	}
	return conversation.Entry{}, errors.New("no such action")
}

// undo takes an action back, off the loop: what undoes it may wait on the loop.
func (x *Assistant) undo(id string) error {
	e, err := x.action(id, func(e conversation.Entry) bool {
		return !e.Until.IsZero() && !e.Undone && clock.Or(x.conv.Clock).Now().Before(e.Until)
	})
	if err != nil {
		return errors.New("nothing to undo")
	}
	plugin.Go(x.h, "the assistant's undo", func() {
		if err := x.conv.Undo(context.Background(), e.ID); err != nil {
			x.h.Notify(core.Notice{ID: "assistant.undo", Severity: core.SevError, AutoClear: true, Text: "Couldn't undo it: " + err.Error()})
		}
	})
	return nil
}

func (x *Assistant) show(ctx context.Context, id string) error {
	e, err := x.action(id, func(e conversation.Entry) bool { return e.Open != "" && !e.Undone })
	if err != nil || e.Open == "" {
		return errors.New("nothing to open")
	}
	return x.h.Run(ctx, e.Open, registry.Args(e.OpenArgs))
}

// assistantProgress is the line the drawer shows while a tool runs.
func assistantProgress(tool string) string {
	switch tool {
	case "sessions":
		return "checking your sessions…"
	case "past_sessions":
		return "looking through finished sessions…"
	case "my_tickets":
		return "checking your tickets…"
	case "my_prs":
		return "checking your PRs…"
	case "review_requests":
		return "checking your reviews…"
	case "jobs":
		return "checking your jobs…"
	case "usage":
		return "checking your usage…"
	case "changed_files":
		return "looking at what you changed…"
	case "focus_file":
		return "bringing it up…"
	case "open_project":
		return "switching project…"
	case "help_search", "help_read":
		return "looking it up in the help…"
	case "WebSearch", "WebFetch":
		return "looking it up…"
	}
	return ""
}

// needsItems are the assistant's confirmations waiting on you, in the queue: with the drawer away, each comes up in
// the middle of the window, as an agent's permission does, for it holds the assistant until it's answered.
func (x *Assistant) needsItems() []uireg.NeedsItem {
	log, _ := x.conv.Log()
	waiting := map[string]bool{}
	for _, e := range x.conv.Waiting() {
		waiting[e.ID] = true
	}
	var out []uireg.NeedsItem
	for _, e := range log {
		if e.Kind != conversation.KindConfirm || !waiting[e.ID] {
			continue
		}
		cf, _ := e.Card.(registry.Confirmation)
		id := e.ID
		out = append(out, uireg.NeedsItem{ID: id, Type: "assistant-confirm", Group: uireg.GroupAgents, Mine: true, Icon: "◇",
			Tone: "assistant.asks", Title: cmp.Or(cf.Title, "Confirm"), Sub: "assistant · " + e.Text, Created: e.At, Expires: e.Until,
			Kicker: "Assistant · " + e.Tool, Detail: cf.Lead, Note: cf.Note, Prompt: !x.open, Code: confirmText(cf),
			Body: func(c *ui.Ctx) { confirmBody(c, x, cf) },
			Go:   func() { kit.RunOrNotify(x.h, "assistant", "assistant.open", nil) },
			Actions: []uireg.NeedsAction{{Label: "Yes", Key: "y", Primary: true, Run: func() { x.report(x.answer(id, true)) }},
				{Label: "No", Key: "n", Run: func() { x.report(x.answer(id, false)) }}}})
	}
	return out
}

// runItem calls the tool a row offers, as Ori would: an act asks first.
func (x *Assistant) runItem(it conversation.Item) error {
	var t registry.AgentTool
	for _, o := range registry.AgentToolsFor(x.h, kit.AssistantAgent, true) {
		if o.Name == it.Tool {
			t = o
		}
	}
	if t.Name == "" {
		return fmt.Errorf("there's no tool %s", it.Tool)
	}
	args := map[string]any{}
	if it.Args != "" {
		if err := json.Unmarshal([]byte(it.Args), &args); err != nil {
			return fmt.Errorf("%s's arguments: %w", it.Tool, err)
		}
	}
	plugin.Go(x.h, "the assistant's row's "+it.Tool, func() {
		ctx := registry.WithAgent(context.Background(), kit.AssistantAgent)
		if _, err := registry.CallAgentTool(ctx, x.h, t, args); err != nil && !errors.Is(err, registry.ErrNotConfirmed) {
			x.h.Do(func() { x.report(err) })
		}
	})
	return nil
}

// confirmText is a confirmation's facts and block as lines: what a prompt shows of it.
func confirmText(cf registry.Confirmation) string {
	var ls []string
	for _, r := range cf.Rows {
		if r.Value != "" {
			ls = append(ls, r.Key+": "+r.Value)
		}
	}
	if b := cf.Block; b != nil {
		ls = append(ls, b.Label+":")
		if b.Text != "" {
			ls = append(ls, strings.Split(b.Text, "\n")...)
		}
		for _, it := range b.Items {
			ls = append(ls, "- "+it)
		}
	}
	return strings.Join(ls, "\n")
}
