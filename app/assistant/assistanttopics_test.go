package assistant_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// A merge's remark opens a topic named for it; its bubble opens Ori on that topic, and a reply there is a turn about
// it that stays out of Chat. Wide, the rail lists Chat and today's topics.
func TestRemarksOpenTopics(t *testing.T) {
	state := t.TempDir()
	s, lw, _ := assistantSceneWith(t, nil, nil, nil, func(cfg *apptest.Config) { cfg.StateDir = state })
	s.Run("session.start", registry.Args{"kind": "work", "name": "rate-limit", "provider": "fake", "repos": []string{lw.Repo}})
	lw.Fake.WaitStarted(t)
	id := apptest.Named(s.Store().State(), "rate-limit")
	if err := s.Registry().Options().Set("assistant.remarks", registry.LayerUser, registry.At{}, true); err != nil {
		t.Fatal(err)
	}
	url := "https://github.com/acme/api/pull/4410"
	s.Registry().Fire(context.Background(), "PrMerged", url, &prui.PrMerged{Session: string(id), Project: "api", Number: 4410, URL: url,
		Title: "Rate-limit the search endpoint"})
	ua := lw.Fake.WaitStarted(t)
	if in := ua.WaitSent(t); !strings.Contains(in.Text, "merged") {
		t.Fatalf("the merge's remark: %q", in.Text)
	}
	ua.Emit(agent.TurnStart{})
	if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"text": "**#4410 merged**: the rate-limit plan is done."})); err != nil {
		t.Fatal(err)
	}
	ua.Emit(agent.TurnEnd{})
	s.Until("the bubble", func() bool { s.Frame(); return s.Has("the rate-limit plan is done.") })
	say := "**#4410 merged**: the rate-limit plan is done."
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(s.Node(say).Bounds)})
	s.Frame()
	s.ClickNode(say)
	s.Until("Ori on the topic", func() bool { s.Frame(); return assistantOf(s).Open() && s.Has("#4410 · merged") })

	s.TypeInto("Ask the assistant", "what's next for it?")
	s.Run("assistant.send", nil)
	in := ua.WaitSent(t)
	if !strings.Contains(in.Text, `about the topic "#4410 · merged"] what's next for it?`) {
		t.Fatalf("the reply in the topic: %q", in.Text)
	}
	ua.Emit(agent.TurnStart{})
	if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"text": "Shipping the api session."})); err != nil {
		t.Fatal(err)
	}
	ua.Emit(agent.TurnEnd{})
	s.Until("the answer in the topic", func() bool { s.Frame(); return s.Has("what's next for it?", "Shipping the api session.") })

	widenAssistant(t, s)
	s.WantFrame("+ New chat", "TODAY", "#4410 · merged")
	s.ClickNode("+ New chat")
	s.Until("a new chat", func() bool { s.Frame(); return !s.Has("Shipping the api session.") })
	if s.Has("the rate-limit plan is done.") {
		t.Error("the topic's remark shows in a new chat")
	}

	// A question asked outside a thread starts one of its own, named from it.
	s.TypeInto("Ask the assistant", "Which sessions are idle? And why.")
	s.Run("assistant.send", nil)
	if in := ua.WaitSent(t); !strings.HasSuffix(in.Text, "] Which sessions are idle? And why.") {
		t.Fatalf("the new chat's first turn: %q", in.Text)
	}
	s.Until("its thread on the rail", func() bool { s.Frame(); return assistantOf(s).Topics() != "" })
	if !strings.Contains(assistantOf(s).Topics(), "Which sessions are idle") {
		t.Errorf("the threads: %s", assistantOf(s).Topics())
	}
	s.ClickNode("#4410 · merged")
	s.Until("the topic again", func() bool { s.Frame(); return s.Has("the rate-limit plan is done.", "Shipping the api session.") })
	if b, err := os.ReadFile(filepath.Join(state, "ori", "topics.json")); err != nil || !strings.Contains(string(b), "Shipping the api session.") {
		t.Errorf("topics kept: %v %s", err, b)
	}
}
