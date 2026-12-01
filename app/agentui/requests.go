package agentui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/internal/pathx"
	"github.com/liamg/oriel/internal/words"
	"github.com/liamg/oriel/registry/services"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/sessionkit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host/hostapi"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/text"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/layout/panes"
	"github.com/liamg/oriel/ui/widget"
)

// SummaryView is the requests' summary at the right of the list and a request's conversation (kit.RequestsView,
// kit.RequestView).
const SummaryView = "requests-summary"

// Their key modes: the list and the conversation, and the composer.
const (
	RequestsKeyMode        = "requests"
	RequestComposerKeyMode = "request.composer"
	ThreadComposerKeyMode  = "thread.composer" // a new thread's field, between a file's lines
)

var (
	tReqRowOn     = theme.Declare("requests.row.selected", "accent.bg")
	tReqRowEdge   = theme.Declare("requests.row.selected.edge", "accent")
	tReqAvatarYou = theme.Declare("requests.avatar.you", "amber")
	tReqAvatarAI  = theme.Declare("requests.avatar.agent", "brand")
	tReqAnchorOn  = theme.DeclareOn("requests.anchor.line", "alpha(accent, 8%)", "bg.surface")
	tReqUnbacked  = theme.Declare("requests.unbacked", "warn")
	tReqThreadBg  = theme.Declare("requests.inline.bg", "bg.surface")
	tReqThreadBd  = theme.Declare("requests.inline.border", "line.strong")
	tReqDraftBg   = theme.Declare("requests.draft.bg", "alpha(violet, 4%)")
	tReqDraftBd   = theme.Declare("requests.draft.border", "alpha(violet, 35%)")
)

var groupNames = []string{"Working", "Needs you", "Open", "Resolved"}

var groupTokens = []theme.TokenID{theme.StatusWorking, theme.StatusNeedsYou, theme.FgFaint, theme.StatusQuiet}

// Requests is the Requests view, a request's conversation and composer, threads between the editor's lines,
// the threads picker, the summary at the IDE's right, and the request.* commands they all run.
type Requests struct {
	md mdViewer // comment.markdown.open's dialog
	kit.Disposer
	h  plugin.Host
	by map[core.SessionID]*requestsState

	anchors map[threadAnchor]text.AnchorID

	shown      map[string]threadsShown          // windows that showed or hid their threads
	bubbles    map[string]map[int]core.ThreadID // each window's speech bubbles, by line, as last decorated
	lineNow    map[core.ThreadID]int            // where each thread was last decorated, 0-based
	reveal     core.ThreadID                    // a thread to bring into view
	focusReply core.ThreadID                    // a thread whose reply field takes focus
	unfolded   map[core.ThreadID]bool           // closed threads opened to read in a presentation's margin
	expanded   map[core.ThreadID]bool           // long threads showing all their comments
	turns      map[string]bool                  // the agent's replies whose turn's work is unfolded, by comment

	hostFiles hostFiles // request.file.*: attaching a file on this machine, and saving one attached

	edits map[string]*agentEdit // the agent's latest edit to each file decorated, by path
	files kit.FileTexts         // the anchored files' text, by path
}

// draft is what's being written to a request: its text, how it goes, and what's attached.
type draft struct {
	text          string
	urgent, btw   bool
	attach        []attachment
	compose, done bool   // focus its input next frame; it was just sent
	editing       string // the queued comment it stands in for, while one is being edited
}

// attachment is context given to a request: a place in a file, or text (a terminal's output, a failure).
type attachment struct {
	path  string
	line  int
	title string
	text  string
}

func (a attachment) label() string {
	if a.path != "" {
		if a.line > 0 {
			return fmt.Sprintf("@%s:%d", a.path, a.line)
		}
		return "@" + a.path
	}
	return cmp.Or(a.title, "attached text")
}

// newKey is the draft of a request not yet sent.
const newKey = ""

// requestsState is one session's requests: what's selected, searched for and being written.
type requestsState struct {
	sel       core.ThreadID
	writing   bool // the new request's composer is showing, not a thread
	newAnchor *core.Anchor
	query     string
	drafts    map[core.ThreadID]*draft
	awaiting  string // a new request's body, sent, to select once its thread arrives
	list      widget.Scroll
	convo     widget.Scroll
	blocks    convoBlocks // the selected request's conversation, laid out
	focusList bool
	inline    *inlineNew
	rename    widget.Rename // the selected request's name, being edited in its header
}

func (x *Requests) Manifest() plugin.Manifest { return plugin.Manifest{ID: "requests"} }

func (x *Requests) Activate(_ context.Context, h plugin.Host) error {
	x.h = h
	x.by = map[core.SessionID]*requestsState{}
	x.anchors = map[threadAnchor]text.AnchorID{}
	x.shown, x.bubbles, x.lineNow = map[string]threadsShown{}, map[string]map[int]core.ThreadID{}, map[core.ThreadID]int{}
	x.unfolded = map[core.ThreadID]bool{}
	x.expanded = map[core.ThreadID]bool{}
	x.turns = map[string]bool{}
	x.hostFiles = hostFiles{x: x}
	for _, c := range append(append(x.commands(), x.proposalCommand()), x.hostFiles.commands()...) {
		x.Add(h.Command(c))
	}
	x.Add(h.Picker(x.hostFiles.attachSource()))
	x.Add(h.Picker(x.hostFiles.saveSource()))
	x.Add(h.Contribute(uireg.NavSection{Name: "requests", Title: "Requests", Icon: "requests", Order: 10, View: kit.RequestsView, Grow: true,
		When: func(se core.SessionState) bool { return se.ID != "" }, Count: x.waiting}))
	x.Add(registry.DisposeFunc(x.hostFiles.chooser.Stop))
	x.Add(h.Contribute(registry.Service{Name: services.RequestsService, Impl: requestsInFront{x}}))
	x.Add(h.Contribute(uireg.ThreadFoot{Name: "proposal", Draw: x.proposalFoot}))
	x.Add(h.Contribute(uireg.NeedsSource{Name: "requests", Items: x.replyItems}))
	x.Add(h.View(kit.OverlayPrefix+"comment-markdown", x.mdViewer()))
	x.Add(h.Contribute(registry.MenuItem{Name: "request.rename", Label: "Rename…", Group: "pane", Order: 80,
		When: registry.MenuWhen{View: kit.RequestView, Help: panes.HelpTab}, Command: "request.rename"}))
	x.Add(h.Contribute(registry.MenuItem{Name: "request.ask", Label: "Ask about this…", Group: "agent", Order: 10, When: registry.MenuWhen{View: kit.EditorView},
		Command: "thread.new"}))
	x.Add(h.Picker(x.threadsSource()))
	x.Add(h.Decoration("threads", uireg.KeyedDecorations{Key: x.threadsKey, Make: x.decorations}))
	x.Add(h.Decoration("threads.plus", uireg.KeyedDecorations{Key: x.threadsPlusKey, Make: x.threadsPlus}))
	x.Add(h.Decoration("agent.edits", uireg.KeyedDecorations{Key: func(uireg.DecorationCtx) any {
		se, ok := x.front()
		if !ok {
			return nil
		}
		return kit.TranscriptOf(se)
	}, Make: x.agentEdits}))
	for _, o := range threadsOptions() {
		x.Add(h.Option(o))
	}
	x.Add(h.Contribute(x.threadsAction()))
	x.Add(h.Contribute(x.resolvedAction()))
	x.Add(h.Contribute(x.commentBadge()))
	x.Add(h.Contribute(x.hiddenLayer()))
	for _, k := range x.keymaps() {
		x.Add(h.Keymap(k))
	}
	for id, v := range x.views() {
		x.Add(h.View(id, v))
	}
	return nil
}

func (x *Requests) commands() []registry.Command {
	h := x.h
	inFront := func(registry.Args) bool { return h.State().Focus != "" }
	selected := func(a registry.Args) registry.Args {
		out := registry.Args{}
		for k, v := range a {
			out[k] = v
		}
		if out.String("thread") == "" {
			if st := x.state(""); st != nil && !st.writing {
				out["thread"] = string(st.sel)
			}
		}
		return out
	}
	return []registry.Command{
		{ID: "request.comment", Grant: string(plugin.CapAgentPrompt), Title: "Comment on a request: {thread} of {id} (the session in front by default), or a new one about {file}:{line} ({col} through {end_line}:{end_col}, on the old file's lines when {side} is \"old\") or the whole change; {body}, {title}, {urgent} interrupts the turn, {btw} asks a fork on the side, {status} opens a new one resolved (a note the agent doesn't get); a new one rated {severity}, opened from the AI review's {finding}; {outgoing} a new one for a pull request's author, in the review you'll submit, not the agent's to answer",
			Available: inFront, Args: []registry.Arg{registry.StringArg("body"), registry.BoolArg("btw"), registry.IntArg("col"), registry.IntArg("end_col"), registry.IntArg("end_line"), registry.StringArg("file"), registry.StringArg("finding"), registry.StringArg("id"), registry.IntArg("line"), registry.BoolArg("outgoing"), registry.StringArg("severity"), registry.StringArg("side"), registry.StringArg("status"), registry.StringArg("text"), registry.StringArg("thread"), registry.StringArg("title"), registry.BoolArg("urgent")}, Run: func(ctx registry.Ctx, a registry.Args) error { return x.commentOn(ctx, a) }},
		{ID: "request.rename", Grant: string(plugin.CapAgentPrompt), Title: "Rename a request: {thread} of {id}, the one selected by default, to {name}; with no {name}, edit it in its header",
			Available: inFront, Args: []registry.Arg{registry.StringArg("id"), registry.StringArg("name"), registry.StringArg("thread")}, Run: func(ctx registry.Ctx, a registry.Args) error {
				a = selected(a)
				if a.String("thread") == "" {
					return errors.New("no request is selected")
				}
				if name := strings.TrimSpace(a.String("name")); name != "" {
					se, w, err := sessionkit.SessionArgs(x.h, a)
					if err != nil {
						return err
					}
					return w.SetThread(hostapi.ThreadReq{Session: se.ID, Thread: core.ThreadID(a.String("thread")), Title: name})
				}
				se, ok := x.front()
				if !ok {
					return errors.New("no session is in front")
				}
				st := x.state(se.ID)
				t, ok := se.Thread(core.ThreadID(a.String("thread")))
				if !ok {
					return fmt.Errorf("no request %q", a.String("thread"))
				}
				st.sel, st.writing = t.ID, false
				st.rename.Start(t.Heading())
				return x.h.Run(ctx, "view.open", registry.Args{"id": kit.RequestView, "place": "tab"})
			}},
		{ID: "request.queued.edit", Grant: string(plugin.CapAgentPrompt), Title: "Change a comment of yours the agent hasn't had yet: {comment} of {thread} to {body}, {urgent} interrupting the turn, {btw} asking a fork on the side instead; with no {body}, edit it in the composer",
			Available: inFront, Args: []registry.Arg{registry.StringArg("body"), registry.BoolArg("btw"), registry.StringArg("comment"), registry.StringArg("id"), registry.StringArg("thread"), registry.BoolArg("urgent")}, Run: func(ctx registry.Ctx, a registry.Args) error { return x.editQueued(ctx, a, false) }},
		{ID: "request.queued.delete", Grant: string(plugin.CapAgentPrompt), Title: "Delete a comment of yours the agent hasn't had yet: {comment} of {thread}; the ones after it stay",
			Available: inFront, Args: []registry.Arg{registry.StringArg("body"), registry.BoolArg("btw"), registry.StringArg("comment"), registry.StringArg("id"), registry.StringArg("thread"), registry.BoolArg("urgent")}, Run: func(ctx registry.Ctx, a registry.Args) error { return x.editQueued(ctx, a, true) }},
		{ID: "comment.markdown.open", Grant: registry.Open, Title: "Show a comment's markdown as written: {body}, headed {title}", Args: []registry.Arg{registry.StringArg("body"), registry.StringArg("title")}, Run: func(_ registry.Ctx, a registry.Args) error {
			x.md = mdViewer{title: a.String("title"), body: a.String("body"), open: true}
			return nil
		}},
		{ID: "request.resolve", Grant: string(plugin.CapAgentPrompt), Title: "Resolve a request: {thread} of {id}, the one selected by default; or set its {status}: open, resolved, deferred, dismissed",
			Available: inFront, Args: []registry.Arg{registry.StringArg("id"), registry.StringArg("status"), registry.StringArg("thread")}, Run: func(ctx registry.Ctx, a registry.Args) error {
				a = selected(a)
				if a.String("thread") == "" {
					return errors.New("no request is selected")
				}
				return x.setThread(a)
			}},
		{ID: "request.reopen", Grant: string(plugin.CapAgentPrompt), Title: "Reopen a resolved request: {thread}, the one selected by default", Available: inFront,
			Args: []registry.Arg{registry.StringArg("id"), registry.StringArg("status"), registry.StringArg("thread")}, Run: func(ctx registry.Ctx, a registry.Args) error {
				a = selected(a)
				a["status"] = string(core.ThreadOpen)
				return x.setThread(a)
			}},
		{ID: "request.new", Grant: string(plugin.CapAgentPrompt), Title: "Write a new request: {text} to start from, {context} attached, about {file}:{line} or the whole change", Available: inFront,
			Args: []registry.Arg{registry.StringArg("context"), registry.StringArg("file"), registry.IntArg("line"), registry.StringArg("text")}, Run: func(ctx registry.Ctx, a registry.Args) error { return x.newRequest(ctx, a) }},
		{ID: "request.open", Grant: registry.Open, Title: "Open a request: {thread}, the one selected by default, or with {first} the session's first, in the main area",
			Available: inFront, Args: []registry.Arg{registry.BoolArg("first"), registry.StringArg("thread")}, Run: func(ctx registry.Ctx, a registry.Args) error {
				st := x.state("")
				if t := a.String("thread"); t != "" {
					st.sel, st.writing = core.ThreadID(t), false
				} else if se, ok := x.front(); ok && a.Bool("first") && len(se.Threads) > 0 {
					st.sel, st.writing = se.Threads[0].ID, false
				}
				x.draftFor(st, x.target(st)).compose = true // its reply field, even when its tab was showing another
				return x.openRequest(ctx)
			}},
		{ID: "request.next", Grant: registry.Open, Title: "Requests: the next request", Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error { x.move(1); return nil }},
		{ID: "request.prev", Grant: registry.Open, Title: "Requests: the request before", Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error { x.move(-1); return nil }},
		{ID: "request.compose", Grant: registry.Open, Title: "Requests: write to the selected request", Available: inFront, Args: registry.NoArgs, Run: func(ctx registry.Ctx, _ registry.Args) error {
			st := x.state("")
			x.draftFor(st, x.target(st)).compose = true
			return x.openRequest(ctx)
		}},
		{ID: "request.anchor", Grant: registry.Open, Title: "Requests: open the selected request's anchor in the editor, where it is now, or at {line}", Available: inFront,
			Args: []registry.Arg{registry.IntArg("line")}, Run: func(ctx registry.Ctx, a registry.Args) error { return x.openAnchor(ctx, a.Int("line")) }},
		{ID: "request.send", Grant: string(plugin.CapAgentPrompt), Title: "Requests: send what's in the composer; {urgent} interrupts the turn", Available: inFront,
			Args: []registry.Arg{registry.BoolArg("urgent")}, Run: func(ctx registry.Ctx, a registry.Args) error {
				st := x.state("")
				return x.send(ctx, st, x.target(st), a.Bool("urgent"))
			}},
		{ID: "request.attach", Grant: registry.Open, Title: "Attach to the request being written: {items} ({path, line, text} each), or {text} with a {title}", Available: inFront,
			Args: []registry.Arg{registry.AnyArg("items"), registry.StringArg("text"), registry.StringArg("title")}, Run: func(ctx registry.Ctx, a registry.Args) error { return x.attach(ctx, a) }},
		{ID: "thread.new", Grant: string(plugin.CapAgentPrompt), Title: "Open a thread on {file}'s {line}:{col} through {end_line}:{end_col} (of the file before the change when {side} is \"old\": a diff's removed lines), or the selection, or the cursor's place, between the lines: {to} the agent, to ask it, or the author, a comment in the review you'll submit (a review session's default)",
			Available: inFront, Args: []registry.Arg{registry.IntArg("col"), registry.IntArg("end_col"), registry.IntArg("end_line"), registry.StringArg("file"), registry.IntArg("line"), registry.StringArg("side"), registry.StringArg("to"), registry.StringArg("window")}, Run: func(_ registry.Ctx, a registry.Args) error { return x.newInline(a) }},
		{ID: "thread.suggestion.add", Grant: registry.Open, Title: "Add a suggestion block to the comment for the author being written: the commented lines, to edit into the change",
			Available: func(registry.Args) bool { n := x.state("").inline; return n != nil && n.toAuthor && !n.old },
			Args:      registry.NoArgs, Run: func(registry.Ctx, registry.Args) error { return x.suggest() }},
		{ID: "threads.toggle", Grant: registry.Open, Title: "Show or hide the threads of the file in a {window}, the focused one by default",
			Args: []registry.Arg{registry.StringArg("window")}, Run: func(_ registry.Ctx, a registry.Args) error { return x.toggleThreads(a) }},
		{ID: "threads.resolved.toggle", Grant: registry.Open, Title: "Show or hide resolved threads in the diff and other presentations: {resolved} shown or hidden, or the other way (editor.resolved_threads)",
			Args: []registry.Arg{registry.StringArg("resolved")}, Run: func(ctx registry.Ctx, a registry.Args) error { return x.toggleResolved(ctx, a) }},
		{ID: "threads.open", Grant: registry.Open, Title: "Show the threads of the file in a {window}, at {thread} (the cursor line's by default) with its reply field ready",
			Args: []registry.Arg{registry.StringArg("thread"), registry.StringArg("window")}, Run: func(_ registry.Ctx, a registry.Args) error { return x.showThreads(a) }},
		{ID: "requests.summary.toggle", Grant: registry.Open, Title: "Show the session's summary at the right: its requests, tasks and stats, or hide it", Args: registry.NoArgs, Run: func(ctx registry.Ctx, _ registry.Args) error {
			return h.Run(ctx, "view.toggle", registry.Args{"id": SummaryView, "place": "dock", "edge": "right", "size": 380, "title": "Session"})
		}},
	}
}

func (x *Requests) keymaps() []registry.Keymap {
	var out []registry.Keymap
	for _, k := range []registry.Keymap{
		{Keys: "j", Command: "request.next", Desc: "Next request"},
		{Keys: "<Down>", Command: "request.next", Desc: "Next request"},
		{Keys: "k", Command: "request.prev", Desc: "Request before"},
		{Keys: "<Up>", Command: "request.prev", Desc: "Request before"},
		{Keys: "<CR>", Command: "request.compose", Desc: "Write to it"},
		{Keys: "o", Command: "request.anchor", Desc: "Open its anchor"},
		{Keys: "R", Command: "request.resolve", Desc: "Resolve it"},
		{Keys: "<D-n>", Command: "request.new", Desc: "New request"},
	} {
		k.Mode = RequestsKeyMode
		out = append(out, k)
	}
	return append(out, []registry.Keymap{
		{Mode: RequestComposerKeyMode, Keys: "<D-CR>", Command: "request.send", Args: registry.Args{"urgent": true},
			Desc: "Send now, interrupting the turn"},
		{Mode: "n", Keys: "<Leader>r", Command: "picker.open", Args: registry.Args{"source": "threads"}, Desc: "Threads"},
		{Mode: "n", Keys: "ga", Command: "thread.new", Args: registry.Args{"to": "agent"}, Desc: "Ask the agent about this line"},
		{Mode: ThreadComposerKeyMode, Keys: "<D-g>", Command: "thread.suggestion.add", Desc: "Suggest a change"},
		{Mode: "n", Keys: "<Leader>R", Command: "threads.toggle", Desc: "Show or hide the file's threads"},
		{Mode: kit.PresentKeyMode, Keys: "<Leader>R", Command: "threads.toggle", Desc: "Show or hide the file's threads"},
		{Mode: "n", Keys: "<Leader>H", Command: "threads.resolved.toggle", Desc: "Show or hide resolved threads"},
		{Mode: kit.PresentKeyMode, Keys: "<Leader>H", Command: "threads.resolved.toggle", Desc: "Show or hide resolved threads"},
		{Mode: kit.DiffKeyMode, Keys: "<Leader>H", Command: "threads.resolved.toggle", Desc: "Show or hide resolved threads"},
		{Mode: ThreadsHiddenKeyMode, Keys: "<CR>", Command: "threads.open", Desc: "Show the line's threads"},
	}...)
}

func (x *Requests) views() map[string]uireg.View {
	return map[string]uireg.View{kit.RequestsView: requestsList{x}, kit.RequestView: requestView{x}, SummaryView: summaryView{x}}
}

// front is the session in front.
func (x *Requests) front() (core.SessionState, bool) {
	st := x.h.State()
	if se, ok := st.Session(st.Focus); ok {
		return se.Snapshot(), true
	}
	return core.SessionState{}, false
}

// requestsInFront is the requests service: the request the request view shows, while it's showing.
type requestsInFront struct{ x *Requests }

func (r requestsInFront) InFront(session core.SessionID) (core.ThreadID, bool) {
	x := r.x
	if session != x.h.State().Focus || !kit.Showing(x.h, kit.RequestView, "") {
		return "", false
	}
	st := x.state(session)
	if st.writing || st.sel == "" {
		return "", false
	}
	return st.sel, true
}

// state is a session's requests state, the one in front's for "".
func (x *Requests) state(id core.SessionID) *requestsState {
	if id == "" {
		id = x.h.State().Focus
	}
	st := x.by[id]
	if st == nil {
		st = &requestsState{drafts: map[core.ThreadID]*draft{}, list: widget.Scroll{}, convo: widget.Scroll{Follow: true}}
		x.by[id] = st
	}
	return st
}

func (x *Requests) draftFor(st *requestsState, id core.ThreadID) *draft {
	d := st.drafts[id]
	if d == nil {
		d = &draft{}
		st.drafts[id] = d
	}
	return d
}

// target is the thread the composer writes to: the selected one, or newKey for a new request.
func (x *Requests) target(st *requestsState) core.ThreadID {
	if st.writing {
		return newKey
	}
	return st.sel
}

// visible are the session's requests in the list's order, as searched: by group, then the latest first.
func (x *Requests) visible(se core.SessionState, st *requestsState) []core.Thread {
	var out []core.Thread
	q := strings.ToLower(strings.TrimSpace(st.query))
	for _, t := range se.Threads {
		if q != "" && !strings.Contains(strings.ToLower(t.Heading()), q) && !slices.ContainsFunc(t.Comments, func(c core.Comment) bool {
			return strings.Contains(strings.ToLower(c.Body), q)
		}) {
			continue
		}
		out = append(out, t)
	}
	slices.SortStableFunc(out, func(a, b core.Thread) int {
		return cmp.Or(cmp.Compare(kit.GroupOf(a), kit.GroupOf(b)), b.Updated.Compare(a.Updated))
	})
	return out
}

// selection is the selected thread, following a new request to its thread once it arrives, and defaulting to the
// first in the list.
func (x *Requests) selection(se core.SessionState, st *requestsState) (core.Thread, bool) {
	if st.awaiting != "" {
		for _, t := range se.Threads {
			if c, ok := firstComment(t); ok && c.Body == st.awaiting {
				st.sel, st.writing, st.awaiting = t.ID, false, ""
			}
		}
	}
	if st.writing {
		return core.Thread{}, false
	}
	if t, ok := se.Thread(st.sel); ok {
		return t, true
	}
	if vs := x.visible(se, st); len(vs) > 0 {
		st.sel = vs[0].ID
		return vs[0], true
	}
	return core.Thread{}, false
}

func firstComment(t core.Thread) (core.Comment, bool) {
	if len(t.Comments) == 0 {
		return core.Comment{}, false
	}
	return t.Comments[0], true
}

func (x *Requests) move(d int) {
	se, ok := x.front()
	if !ok {
		return
	}
	st := x.state(se.ID)
	vs := x.visible(se, st)
	if len(vs) == 0 {
		return
	}
	i := slices.IndexFunc(vs, func(t core.Thread) bool { return t.ID == st.sel })
	switch {
	case i < 0 || st.writing:
		i = 0
	default:
		i = min(max(i+d, 0), len(vs)-1)
	}
	st.sel, st.writing = vs[i].ID, false
	st.list.Reveal = string(st.sel)
	st.convo.Follow = true
}

// openRequest shows the request view in the main area.
func (x *Requests) openRequest(ctx context.Context) error {
	for _, v := range x.h.Layout().Visible() {
		if v.ID == kit.RequestView {
			return nil
		}
	}
	return x.h.Run(ctx, "view.open", registry.Args{"id": kit.RequestView, "place": "tab"})
}

// newRequest starts writing a request that isn't a thread yet.
func (x *Requests) newRequest(ctx context.Context, a registry.Args) error {
	st := x.state("")
	st.writing = true
	st.newAnchor = nil
	d := x.draftFor(st, newKey)
	if t := a.String("text"); t != "" {
		d.text = t
	}
	if c := a.String("context"); c != "" {
		d.attach = append(d.attach, attachment{title: "context", text: c})
	}
	if f := a.String("file"); f != "" {
		st.newAnchor = &core.Anchor{File: f, Line: a.Int("line")}
	}
	d.compose = true
	return x.openRequest(ctx)
}

// attach adds the picker's items, or text, to the request being written, and opens it.
func (x *Requests) attach(ctx context.Context, a registry.Args) error {
	se, ok := x.front()
	if !ok {
		return errors.New("no session is in front")
	}
	st := x.state(se.ID)
	if _, ok := se.Thread(st.sel); !ok {
		st.writing = true
	}
	d := x.draftFor(st, x.target(st))
	items, _ := a["items"].([]any)
	if m, ok := a["items"].([]map[string]any); ok {
		for _, it := range m {
			items = append(items, it)
		}
	}
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		path, _ := m["path"].(string)
		txt, _ := m["text"].(string)
		if strings.HasSuffix(filepath.ToSlash(path), filepath.ToSlash(txt)) {
			txt = "" // a file's own name says nothing more
		}
		at := attachment{path: relTo(se, path), text: strings.TrimSpace(txt), line: registry.Args(m).Int("line")}
		d.attach = append(d.attach, at)
	}
	if t := a.String("text"); t != "" {
		d.attach = append(d.attach, attachment{title: a.String("title"), text: t})
	}
	d.compose = true
	return x.openRequest(ctx)
}

// relTo is path relative to the session's project it's in, as the agent reads it.
func relTo(se core.SessionState, path string) string {
	if !filepath.IsAbs(path) {
		return filepath.ToSlash(path)
	}
	for _, p := range se.Projects {
		if rel, ok := pathx.Rel(path, p.Dir); ok {
			return filepath.ToSlash(rel)
		}
	}
	return path
}

// body is what a draft sends: its text, then each attachment.
func (d *draft) body() string {
	var b strings.Builder
	b.WriteString(strings.TrimSpace(d.text))
	for _, a := range d.attach {
		b.WriteString("\n\n")
		switch {
		case a.path != "" && a.text != "":
			fmt.Fprintf(&b, "%s: %s", a.label(), a.text)
		case a.path != "":
			b.WriteString(a.label())
		default:
			fmt.Fprintf(&b, "%s:\n```\n%s\n```", cmp.Or(a.title, "attached"), strings.TrimRight(a.text, "\n"))
		}
	}
	return strings.TrimSpace(b.String())
}

// send sends the draft for id (newKey: a new request) through request.comment.
func (x *Requests) send(ctx context.Context, st *requestsState, id core.ThreadID, urgent bool) error {
	d := x.draftFor(st, id)
	body := d.body()
	if body == "" {
		return nil
	}
	if d.editing != "" {
		if err := x.h.Run(ctx, "request.queued.edit", registry.Args{"thread": string(id), "comment": d.editing, "body": body,
			"urgent": urgent || d.urgent, "btw": d.btw}); err != nil {
			return err
		}
		*d = draft{done: true}
		return nil
	}
	a := registry.Args{"body": body, "urgent": urgent || d.urgent, "btw": d.btw}
	if id != newKey {
		a["thread"] = string(id)
	} else if an := st.newAnchor; an != nil {
		a["file"], a["line"] = an.File, an.Line
	}
	if err := x.h.Run(ctx, "request.comment", a); err != nil {
		return err
	}
	*d = draft{done: true}
	if id == newKey {
		st.awaiting, st.newAnchor = body, nil
	}
	st.convo.Follow = true
	return nil
}

// openAnchor opens the selected request's anchor in the editor.
func (x *Requests) openAnchor(ctx context.Context, line int) error {
	se, ok := x.front()
	if !ok {
		return errors.New("no session is in front")
	}
	t, ok := x.selection(se, x.state(se.ID))
	if !ok || t.Anchor == nil {
		return errors.New("the request isn't anchored to a line")
	}
	path := kit.AnchorPath(se, t.Anchor)
	if line <= 0 {
		line = anchoredLine(x.fileLines(path), t.Anchor) + 1
	}
	if t.Open() {
		x.reveal = t.ID
	}
	if p, ok := uireg.AnchorPlaceFor(x.h, string(se.ID), path); ok {
		return p.Open(ctx, string(se.ID), path, line)
	}
	return x.h.Run(ctx, "editor.open", registry.Args{"path": path, "line": line})
}

// anchorLabel is what going to thread t's anchor is called: "Open in editor", or the place that shows it.
func (x *Requests) anchorLabel(se core.SessionState, t core.Thread) string {
	if t.Anchor != nil {
		if p, ok := uireg.AnchorPlaceFor(x.h, string(se.ID), kit.AnchorPath(se, t.Anchor)); ok && p.Label != "" {
			return p.Label
		}
	}
	return "Open in editor"
}

// run runs a command from a click, saying what went wrong in a notice.
func (x *Requests) run(id string, a registry.Args) {
	kit.RunOrNotify(x.h, "requests", id, a)
}

// threadsSource is the threads picker (␣t): every request of the session in front.
func (x *Requests) threadsSource() uireg.PickerSource {
	return uireg.PickerSource{ID: "threads", Title: "Threads", Order: 35,
		Items: func(registry.Ctx, string) []uireg.PickerItem {
			se, ok := x.front()
			if !ok {
				return nil
			}
			var out []uireg.PickerItem
			now := time.Now()
			for _, t := range x.visible(se, &requestsState{}) {
				g := kit.GroupOf(t)
				detail := threadPlace(t)
				if p := projectBadge(se, t); p != "" {
					detail = p + " · " + detail
				}
				it := uireg.PickerItem{ID: string(t.ID), Label: t.Heading(), Detail: detail, Note: widget.AgoLabel(now, t.Updated),
					IconStyle: groupTokens[g].Name(), Data: t}
				if g == kit.GroupNeedsYou {
					it.Boost = 30
				}
				out = append(out, it)
			}
			return out
		},
		Run: func(ctx registry.Ctx, it uireg.PickerItem) error {
			return x.h.Run(ctx, "request.open", registry.Args{"thread": it.ID})
		},
	}
}

// threadPlace is a thread's place as a list shows it: round.go:46, or the whole change.
func threadPlace(t core.Thread) string {
	if t.Anchor == nil {
		return "whole change"
	}
	return fmt.Sprintf("%s:%d", filepath.Base(t.Anchor.File), t.Anchor.Line)
}

// statusLabel is a request's chip: who has it and what it's doing.
func statusLabel(r registry.Contributions, se core.SessionState, t core.Thread) (string, theme.TokenID) {
	switch g := kit.GroupOf(t); g {
	case kit.GroupWorking:
		if !t.Active {
			return services.ProviderTitle(r, se.Agent.Provider) + " · has it", tQueued // handed it with others, not on it yet
		}
		return services.ProviderTitle(r, se.Agent.Provider) + " · working", theme.StatusWorking
	case kit.GroupNeedsYou:
		return "needs you", theme.StatusNeedsYou
	case kit.GroupResolved:
		return string(t.Status), theme.StatusQuiet
	}
	switch {
	case t.Btw:
		return "btw", theme.FgFaint
	case t.Outgoing:
		return "for the author", theme.Accent
	case len(t.Undelivered()) > 0:
		return queuedLabel(se), tQueued
	}
	return "open", theme.FgFaint
}

// queuedLabel is what a request waiting for the agent says: that the agent is starting, when it is.
func queuedLabel(se core.SessionState) string {
	if se.Agent.Starting != nil {
		return "queued · agent starting"
	}
	return "queued"
}

// preview is the list's second line for a request: the last word in it.
func preview(r registry.Contributions, se core.SessionState, t core.Thread) string {
	c, ok := t.Last()
	if !ok {
		return ""
	}
	switch {
	case t.Btw && c.Author == core.AuthorYou:
		return "side question · answered by a fork, not the session"
	case c.Author == core.AuthorYou && !c.Delivered && se.Agent.Working:
		return "queued · sends when the current turn ends"
	case c.Author == core.AuthorAgent:
		return services.ProviderTitle(r, cmp.Or(c.Name, se.Agent.Provider)) + ": " + core.Summary(c.Body)
	}
	return core.Summary(c.Body)
}

func msgs(n int) string { return fmt.Sprintf("%d %s", n, words.Plural(n, "msg", "msgs")) }

// avatar is a comment's author as a small square of initials.
func avatar(c *ui.Ctx, key any, cm core.Comment) {
	th := c.Theme()
	tone, label := th.C(tReqAvatarYou), cmp.Or(kit.Initials(cm.Name), "U")
	switch cm.Author {
	case core.AuthorAgent:
		tone, label = th.C(tReqAvatarAI), strings.ToUpper(kit.ProviderNameIn(c, cm.Name)[:1])
	case core.AuthorHost:
		tone, label = th.C(kit.TAvatarGitHub), cmp.Or(kit.Initials(strings.NewReplacer("-", " ", "_", " ", ".", " ").Replace(cm.Name)), "GH")
	}
	c.Box(key, ui.Style{W: ui.Px(28), H: ui.Px(28), Radius: 6, Fill: tone, Main: ui.Center, Cross: ui.Center}, func(c *ui.Ctx) {
		c.Text("t", label, ui.TextStyle{Font: widget.KickerFont(render.Color{}).Font, Color: th.C(theme.AccentInk)})
	})
}

// waiting is how many of a session's requests wait on you: in Needs you, or with an ask of the agent's in them.
func (x *Requests) waiting(id core.SessionID) (int, string) {
	ref, ok := x.h.Session(id)
	if !ok {
		return 0, ""
	}
	se, n := ref.Snapshot(), 0
	for _, t := range se.Threads {
		if kit.GroupOf(t) == kit.GroupNeedsYou || slices.ContainsFunc(se.Asks, func(a core.Ask) bool { return a.InThread() && a.Thread == t.ID }) {
			n++
		}
	}
	return n, "status.needs_you"
}

// requestsArgs are view.toggle's args for the Requests section, as its key runs it.
func requestsArgs() registry.Args {
	return kit.SidebarArgs("view.toggle", registry.Args{"id": kit.RequestsView, "place": "dock", "edge": "left", "title": "Requests"})
}

// setThread sets a thread's status: resolved by default.
func (x *Requests) setThread(a registry.Args) error {
	se, w, err := sessionkit.SessionArgs(x.h, a)
	if err != nil {
		return err
	}
	status := core.ThreadStatus(cmp.Or(a.String("status"), string(core.ThreadResolved)))
	return w.SetThread(hostapi.ThreadReq{Session: se.ID, Thread: core.ThreadID(a.String("thread")), Status: status})
}

// commentOn sends a comment through the CommentSend hooks to the session host, which hands it to the agent:
// on {thread}, or opening one about {file}:{line}, or the whole change.
func (x *Requests) commentOn(ctx registry.Ctx, a registry.Args) error {
	se, w, err := sessionkit.SessionArgs(x.h, a)
	if err != nil {
		return err
	}
	ev := &kit.CommentSend{Session: string(se.ID), Thread: a.String("thread"), File: a.String("file"), Line: a.Int("line"), Body: a.String("body"),
		Urgent: a.Bool("urgent"), Btw: a.Bool("btw")}
	if v, _ := x.h.Fire(ctx, "CommentSend", ev.File, ev); v.Veto {
		return fmt.Errorf("a CommentSend hook stopped it: %s", v.Reason)
	}
	if strings.TrimSpace(ev.Body) == "" {
		return errors.New("the comment is empty")
	}
	req := hostapi.CommentReq{Session: se.ID, Thread: core.ThreadID(ev.Thread), Title: a.String("title"), Body: ev.Body, Urgent: ev.Urgent, Btw: ev.Btw,
		Status: core.ThreadStatus(a.String("status")), Severity: a.String("severity"), Finding: a.String("finding"), Outgoing: a.Bool("outgoing"),
		Images: localImages(ev.Body)}
	if ev.Thread == "" && ev.File != "" {
		req.Anchor = anchorIn(se, ev.File, ev.Line, a.Int("end_line"), a.String("text"))
		req.Anchor.Col, req.Anchor.EndCol = a.Int("col"), a.Int("end_col")
		if a.String("side") == "old" {
			req.Anchor.Side = "old"
		}
	}
	_, err = w.Comment(ctx, req)
	return err
}

// anchorIn is a place in one of st's projects, from a path that may be absolute.
func anchorIn(st core.SessionState, file string, line, end int, text string) *core.Anchor {
	an := &core.Anchor{File: file, Line: max(line, 1), EndLine: end, Text: text}
	if p, ok := st.Primary(); ok {
		an.Project = p.Name
	}
	if !filepath.IsAbs(file) {
		return an
	}
	for _, p := range st.Projects {
		if pathx.InsideResolved(file, p.Dir) {
			rel, _ := filepath.Rel(p.Dir, file)
			an.Project, an.File = p.Name, filepath.ToSlash(rel)
			return an
		}
	}
	if pathx.InsideResolved(file, st.Dir) {
		rel, _ := filepath.Rel(st.Dir, file)
		an.Project, an.File = core.DocsProject, filepath.ToSlash(rel)
	}
	return an
}

// editQueued deletes a queued comment, changes it to {body}, or with no body puts it in the composer to edit.
func (x *Requests) editQueued(_ registry.Ctx, a registry.Args, del bool) error {
	se, w, err := sessionkit.SessionArgs(x.h, a)
	if err != nil {
		return err
	}
	r := hostapi.QueuedReq{Session: se.ID, Thread: core.ThreadID(a.String("thread")), Comment: a.String("comment"), Body: a.String("body"), Delete: del,
		Urgent: a.Bool("urgent"), Btw: a.Bool("btw")}
	if del || r.Body != "" {
		return w.EditQueued(r)
	}
	t, ok := se.Thread(r.Thread)
	if !ok {
		return fmt.Errorf("no request %q", r.Thread)
	}
	i := slices.IndexFunc(t.Comments, func(c core.Comment) bool { return c.ID == r.Comment })
	if i < 0 || t.Comments[i].Delivered {
		return errors.New("that comment isn't queued: the agent has it")
	}
	st := x.state(se.ID)
	st.sel, st.writing = t.ID, false
	d := x.draftFor(st, t.ID)
	*d = draft{text: t.Comments[i].Body, editing: r.Comment, compose: true, urgent: t.Urgent}
	return x.h.Run(context.Background(), "view.open", registry.Args{"id": kit.RequestView, "place": "tab"})
}

// lastQueued is the newest comment of yours in t the agent hasn't had, or "".
func lastQueued(t core.Thread) string {
	for i := len(t.Comments) - 1; i >= 0; i-- {
		if c := t.Comments[i]; c.Author == core.AuthorYou && !c.Delivered && !c.Btw {
			return c.ID
		}
	}
	return ""
}

// replyItems are the requests the agent has answered, from every session, waiting on you to read its reply: each is
// answered in its request. A question asked in a thread is its ask's item, not one of these.
func (x *Requests) replyItems() []uireg.NeedsItem {
	var out []uireg.NeedsItem
	for _, se := range x.h.State().Sessions {
		for _, t := range se.Threads {
			if kit.GroupOf(t) != kit.GroupNeedsYou || slices.ContainsFunc(se.Asks, func(a core.Ask) bool { return a.InThread() && a.Thread == t.ID }) {
				continue
			}
			id, tid := se.ID, t.ID
			out = append(out, uireg.NeedsItem{ID: string(se.ID) + "/" + string(t.ID), Type: "reply", Group: uireg.GroupAgents, Mine: true,
				Session: string(se.ID), Icon: "requests", Tone: theme.StatusNeedsYou.Name(), Title: t.Heading(),
				Sub: kit.JoinParts(services.ProviderTitle(x.h, se.Agent.Provider)+" answered", threadPlace(t), kit.Label(se)), Created: t.Updated,
				Go: func() { openThread(x.h, id, tid) }})
		}
	}
	return out
}
