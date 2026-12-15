package assistant_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/assistant"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// A pull request whose title names ENG-212 merges while the ticket is still In Progress: the links map ties them,
// and once the tracker has been read again Ori points the gap out in a tip, a bubble written in code with no thread,
// offering to move the ticket to Done.
// Tapping that asks first, with the ticket's card, and a yes moves it.
func TestAMergeLeavesItsTicketOpen(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	var mu sync.Mutex
	done := ""
	s.Registry().Contribute(registry.TicketTracker{Name: "linear", Title: "Linear", Keys: regexp.MustCompile(`^ENG-\d+$`), Source: "test",
		Assigned: func(context.Context) ([]registry.Ticket, error) {
			mu.Lock()
			defer mu.Unlock()
			if done != "" {
				return nil, nil
			}
			return []registry.Ticket{{Key: "ENG-212", Title: "Rate-limit the search endpoint", State: "In Progress", Stage: registry.TicketStarted}}, nil
		},
		Lookup: func(_ context.Context, key string) (registry.Ticket, error) { return registry.Ticket{Key: key}, nil },
		Done: func(_ context.Context, key string) (registry.TicketMove, error) {
			mu.Lock()
			defer mu.Unlock()
			done = key
			return registry.TicketMove{Moved: true, State: "Done"}, nil
		}})
	s.Run("session.start", registry.Args{"kind": "work", "name": "rate-limit", "provider": "fake", "repos": []string{lw.Repo}})
	lw.Fake.WaitStarted(t)
	id := apptest.Named(s.Store().State(), "rate-limit")
	if err := s.Registry().Options().Set("assistant.remarks", registry.LayerUser, registry.At{}, true); err != nil {
		t.Fatal(err)
	}

	url := "https://github.com/acme/api/pull/4410"
	s.Registry().Fire(context.Background(), "PrMerged", url, &prui.PrMerged{Session: string(id), Project: "api", Number: 4410, URL: url,
		Title: "ENG-212: rate-limit the search endpoint"})
	ua := lw.Fake.WaitStarted(t)
	in := ua.WaitSent(t) // the merge's own remark
	if !strings.Contains(in.Text, "merged") {
		t.Fatalf("the merge's remark: %q", in.Text)
	}
	skip := func() {
		ua.Emit(agent.TurnStart{})
		if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"skip": true})); err != nil {
			t.Fatal(err)
		}
		ua.Emit(agent.TurnEnd{})
	}
	skip()
	out, err := settleCall(t, s, asstCall(ua, "links", map[string]any{"id": "acme/api#4410"}))
	if err != nil || !strings.Contains(out, `"ENG-212"`) || !strings.Contains(out, string(id)) {
		t.Fatalf("links of the PR: %v\n%s", err, out)
	}

	// The tracker's next read still lists it open: a gap, said as a tip in code, with no turn of Ori's.
	s.Advance(10 * time.Minute)
	tip := "acme/api#4410 merged, but its ticket ENG-212 is still In Progress."
	y := float32(10)
	s.Until("the tip", func() bool {
		s.Frame()
		if assistantOf(s).Bubble() == tip {
			return true
		}
		s.Advance(assistant.BubbleFor - time.Second)
		y++
		s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: render.Point{X: 10, Y: y}}) // you're there
		return false
	})
	select {
	case in := <-ua.Sent:
		t.Fatalf("the tip ran a turn: %q", in.Text)
	default:
	}
	if strings.Contains(assistantOf(s).Topics(), "ENG-212 is still") || strings.Contains(assistantOf(s).Topics(), "gap") {
		t.Errorf("the tip made a thread: %q", assistantOf(s).Topics())
	}
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(s.Node(tip).Bounds)})
	s.Frame()
	s.ClickTop("Move ENG-212 to Done")
	s.Until("the ticket's card", func() bool { s.Frame(); return s.Has("The assistant wants to move this ticket in Linear:") })
	mu.Lock()
	if done != "" {
		t.Error("it moved before the yes")
	}
	mu.Unlock()
	s.ClickTop("Yes")
	s.Until("the move", func() bool {
		s.Frame()
		mu.Lock()
		defer mu.Unlock()
		return done == "ENG-212"
	})

	// The same gap isn't raised again.
	s.Advance(10 * time.Minute)
	s.Quiet()
	select {
	case again := <-ua.Sent:
		if strings.Contains(again.Text, "ENG-212 is still") {
			t.Errorf("the gap came up again: %q", again.Text)
		}
	default:
	}
}

// Told something lasting, Ori keeps a note: it's a file under the state directory, the Memory section lists it, and
// the next conversation starts with its line.
func TestOriKeepsNotes(t *testing.T) {
	state := t.TempDir()
	s, lw, _ := assistantSceneWith(t, nil, nil, nil, func(cfg *apptest.Config) { cfg.StateDir = state })
	s.Run("assistant.say", registry.Args{"text": "the api work is blocked on the infra team"})
	ua := lw.Fake.WaitStarted(t)
	ua.Emit(agent.TurnStart{})
	out, err := settleCall(t, s, asstCall(ua, "remember", map[string]any{"about": "api, ENG-212", "name": "api-blocked",
		"text": "The api work is blocked on the infra team.\nAsked on 15 Oct."}))
	if err != nil || !strings.Contains(out, "api-blocked") {
		t.Fatalf("remember: %v %q", err, out)
	}
	notes := assistantOf(s).NotesDir()
	if b, err := os.ReadFile(filepath.Join(notes, "api-blocked.md")); err != nil || !strings.Contains(string(b), "about: [api, ENG-212]") {
		t.Fatalf("the note: %v\n%s", err, b)
	}
	if out, err := settleCall(t, s, asstCall(ua, "recall", map[string]any{"about": "eng-212"})); err != nil || !strings.Contains(out, "infra team") {
		t.Fatalf("recall: %v %q", err, out)
	}
	if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"text": "Noted."})); err != nil {
		t.Fatal(err)
	}
	ua.Emit(agent.TurnEnd{})
	s.Run("assistant.open", nil)
	s.Frame()
	widenAssistant(t, s)
	s.Until("the Memory section", func() bool {
		s.Frame()
		return s.Has("MEMORY", "api-blocked", "The api work is blocked on the infra team.")
	})

	s.Run("assistant.new", nil)
	s.Run("assistant.say", registry.Args{"text": "what's blocked?"})
	next := lw.Fake.WaitStarted(t)
	if !strings.Contains(next.Spec.Prompt, "- api-blocked [api, ENG-212]: The api work is blocked on the infra team.") {
		t.Fatalf("the next conversation's start: %q", next.Spec.Prompt)
	}
	s.ClickNode("Delete api-blocked")
	s.Until("the note gone", func() bool { s.Frame(); return s.Find("Delete api-blocked") == nil })
	s.QuietNow() // the file goes off the loop
	if _, err := os.Stat(filepath.Join(notes, "api-blocked.md")); !os.IsNotExist(err) {
		t.Errorf("the note's file: %v", err)
	}
}

// A session whose tasks are all done but whose work isn't pushed gets a tip: a bubble written in code, with no turn
// and no thread. Discuss starts a thread from it.
func TestOriTipsWhenWorkLooksReady(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	s.Run("session.start", registry.Args{"kind": "work", "name": "rate-limit", "provider": "fake", "repos": []string{lw.Repo}})
	lw.Fake.WaitStarted(t)
	id := apptest.Named(s.Store().State(), "rate-limit")
	if err := s.Registry().Options().Set("assistant.remarks", registry.LayerUser, registry.At{}, true); err != nil {
		t.Fatal(err)
	}
	s.Apply(core.TaskChanged{Session: id, Task: core.Task{ID: "1", Subject: "Rate-limit the search", Status: core.TaskCompleted}})
	for _, se := range s.Store().State().Sessions {
		if se.ID == id {
			if err := os.WriteFile(filepath.Join(se.Projects[0].Dir, "limit.go"), []byte("package api\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	tip := "rate-limit's tasks are all done, but its work isn't committed and pushed yet."
	y := float32(10)
	s.Until("the tip", func() bool {
		s.Frame()
		if assistantOf(s).Bubble() == tip {
			return true
		}
		s.Advance(assistant.BubbleFor - time.Second)
		y++
		s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: render.Point{X: 10, Y: y}}) // you're there
		return false
	})
	if len(lw.Fake.Started) != 0 {
		t.Errorf("the tip started Ori's agent")
	}
	if strings.Contains(assistantOf(s).Topics(), "tasks are all done") {
		t.Errorf("the tip made a thread: %q", assistantOf(s).Topics())
	}
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(s.Node(tip).Bounds)})
	s.Frame()
	s.ClickTop("Discuss")
	s.Until("a thread from the tip", func() bool {
		s.Frame()
		return assistantOf(s).Open() && strings.HasPrefix(assistantOf(s).Topics(), "rate-limit's ta…")
	})
}

// A plan being planned has only repos it reads, nothing of its own to ship: Ori never tips it as ready for a pull request.
func TestOriDoesntTipAPlanAsReadyForAPullRequest(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	s.Run("session.start", registry.Args{"kind": "plan", "name": "rate-limit", "provider": "fake", "repos": []string{lw.Repo}})
	lw.Fake.WaitStarted(t)
	id := apptest.Named(s.Store().State(), "rate-limit")
	if err := s.Registry().Options().Set("assistant.remarks", registry.LayerUser, registry.At{}, true); err != nil {
		t.Fatal(err)
	}
	s.Quiet() // its repos' ship state read
	s.Advance(time.Hour)
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: render.Point{X: 10, Y: 10}}) // you're there
	s.Apply(core.SessionStatusChanged{ID: id, Status: core.StatusQuiet})                           // Ori looks for gaps
	s.QuietNow()
	if b := assistantOf(s).Bubble(); strings.Contains(b, "ready for a pull request") {
		t.Errorf("Ori tips a plan being planned: %q", b)
	}
}

// A ticket two merged pull requests name is asked about once. A tip waiting to come up goes once the tracker no
// longer lists its ticket open: moved to Done elsewhere, it isn't asked about after.
func TestATipGoesOnceItsTicketIsDone(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	var mu sync.Mutex
	open := true
	s.Registry().Contribute(registry.TicketTracker{Name: "linear", Title: "Linear", Keys: regexp.MustCompile(`^ENG-\d+$`), Source: "test",
		Assigned: func(context.Context) ([]registry.Ticket, error) {
			mu.Lock()
			defer mu.Unlock()
			if !open {
				return nil, nil
			}
			return []registry.Ticket{{Key: "ENG-212", Title: "Rate-limit the search endpoint", State: "In Progress", Stage: registry.TicketStarted}}, nil
		},
		Lookup: func(_ context.Context, key string) (registry.Ticket, error) { return registry.Ticket{Key: key}, nil }})
	s.Run("session.start", registry.Args{"kind": "work", "name": "rate-limit", "provider": "fake", "repos": []string{lw.Repo}})
	lw.Fake.WaitStarted(t)
	id := apptest.Named(s.Store().State(), "rate-limit")
	if err := s.Registry().Options().Set("assistant.remarks", registry.LayerUser, registry.At{}, true); err != nil {
		t.Fatal(err)
	}
	s.Run("assistant.open", nil) // its window open, a tip waits in the queue
	for _, n := range []int{4410, 4411} {
		url := fmt.Sprintf("https://github.com/acme/api/pull/%d", n)
		s.Registry().Fire(context.Background(), "PrMerged", url, &prui.PrMerged{Session: string(id), Project: "api", Number: n, URL: url,
			Title: "ENG-212: rate-limit the search endpoint"})
	}
	s.Quiet()
	tips := func() []string {
		var out []string
		for _, q := range assistantOf(s).Queued() {
			if strings.Contains(q, "ENG-212 is still") {
				out = append(out, q)
			}
		}
		return out
	}
	s.Advance(10 * time.Minute) // the tracker's next read
	s.Until("the tip", func() bool { s.Frame(); return len(tips()) > 0 })
	s.Quiet()
	if got := tips(); len(got) != 1 {
		t.Fatalf("the tips about ENG-212: %q", got)
	}

	mu.Lock()
	open = false // moved to Done in Linear
	mu.Unlock()
	s.Advance(10 * time.Minute)
	s.Until("the tip gone", func() bool { s.Frame(); return len(tips()) == 0 })
}
