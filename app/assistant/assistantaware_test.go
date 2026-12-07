package assistant_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
)

// "What did I miss?": Ori reads a session's conversation, the comment threads, the notifications and the watcher's
// moments, which come from what happens in the sessions.
func TestAssistantSeesWhatsGoingOn(t *testing.T) {
	s, _, ua, agents := twoSessionsWith(t)
	st := s.Store().State()
	first := apptest.Named(st, "first")
	at := s.Now()

	apply := func(ev core.Event) {
		t.Helper()
		if err := s.Store().Apply(ev); err != nil {
			t.Fatal(err)
		}
	}
	apply(core.TranscriptAppended{Session: first, Items: []core.Item{
		{ID: "u1", Kind: core.ItemUser, Text: "Cache the price lookups", Time: at},
		{ID: "t1", Kind: core.ItemTool, Tool: "Read", Time: at},
		{ID: "k1", Kind: core.ItemThinking, Text: "hmm", Time: at},
		{ID: "a1", Kind: core.ItemAssistant, Text: "Added a cache in front of the lookups. " + strings.Repeat("x", 900), Time: at},
	}})
	apply(core.ThreadUpdated{Session: first, Thread: core.Thread{ID: "th1", Status: core.ThreadOpen, Updated: at,
		Anchor:   &core.Anchor{File: "price.go", Line: 12},
		Comments: []core.Comment{{ID: "c1", Author: core.AuthorYou, Body: "should this expire?", Time: at}, {ID: "c2", Author: core.AuthorAgent, Body: "Yes, after 5 minutes. Want it shorter?", Time: at}}}})
	apply(core.Notified{Notice: core.Notice{ID: "lsp.crashed", Severity: core.SevError, Source: "lsp", Title: "gopls crashed", Text: "it restarted", Time: at}})

	var conv []struct{ Role, Text string }
	if out := ua.ok("conversation", map[string]any{"session": "first"}); json.Unmarshal([]byte(out), &conv) != nil || len(conv) != 2 ||
		conv[0].Role != "user" || conv[0].Text != "Cache the price lookups" || conv[1].Role != "assistant" ||
		!strings.HasPrefix(conv[1].Text, "Added a cache") || len(conv[1].Text) > 610 {
		t.Fatalf("conversation: %s", out)
	}
	if out := ua.ok("conversation", map[string]any{"session": "first", "limit": 1}); json.Unmarshal([]byte(out), &conv) != nil || len(conv) != 1 || conv[0].Role != "assistant" {
		t.Fatalf("the last one: %s", out)
	}

	var threads []struct {
		Session, Where, Last string
		WaitsOn              string `json:"waits_on"`
	}
	if out := ua.ok("threads", map[string]any{"open": true}); json.Unmarshal([]byte(out), &threads) != nil || len(threads) != 1 ||
		threads[0].Where != "price.go:12" || threads[0].Last != "Yes, after 5 minutes. Want it shorter?" {
		t.Fatalf("threads: %s", out)
	}
	if json.Unmarshal([]byte(ua.ok("threads", map[string]any{})), &threads) != nil || len(threads) != 1 || threads[0].WaitsOn != "you" {
		t.Errorf("the thread doesn't say it waits on the user: %+v", threads)
	}

	var notes []struct{ Title, Severity string }
	if out := ua.ok("notifications", map[string]any{"unread": true}); json.Unmarshal([]byte(out), &notes) != nil || len(notes) == 0 ||
		notes[0].Title != "gopls crashed" || notes[0].Severity != "error" {
		t.Fatalf("notifications: %s", out)
	}

	// A permission makes the session need you: a notable moment, after what was said.
	agents["first"].Ask(agent.Permission{ID: "p1", Tool: "Bash", Summary: "make e2e"})
	s.UntilState("first needs you", func(st core.State) bool { se, _ := st.Session(first); return se.Status() == core.StatusPermission })
	var out string
	s.Until("the moment", func() bool { out = ua.ok("activity", map[string]any{}); return strings.Contains(out, "needs you") })
	var moments []struct {
		Kind, Session, Text string
		Notable             bool
	}
	if json.Unmarshal([]byte(out), &moments) != nil {
		t.Fatalf("activity: %s", out)
	}
	kinds := map[string]bool{}
	for _, m := range moments {
		kinds[m.Kind] = true
		if m.Kind == "needs you" && (!m.Notable || m.Session != string(first) || !strings.Contains(m.Text, "first needs you")) {
			t.Errorf("the needs-you moment: %+v", m)
		}
	}
	for _, want := range []string{"you said", "agent said", "notified", "needs you"} {
		if !kinds[want] {
			t.Errorf("no %q moment in %s", want, out)
		}
	}
}

// Ori reads code but never what git ignores, what looks like a secret, or outside the root.
func TestAssistantReadsCode(t *testing.T) {
	s, _, ua := twoSessions(t)
	se, _ := s.Store().State().Session(apptest.Named(s.Store().State(), "second"))
	dir := se.Projects()[0].Dir
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("cache.go", "package pricing\n\n// lookupCache keeps prices.\nvar lookupCache = map[string]int{}\n")
	write(".env", "TOKEN=lookupCache\n")
	write(".gitignore", "build/\n")
	if err := os.MkdirAll(filepath.Join(dir, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	write("build/out.go", "lookupCache\n")

	var hits []struct {
		Path string
		Line int
	}
	if out := ua.ok("code_search", map[string]any{"query": "lookupCache"}); json.Unmarshal([]byte(out), &hits) != nil || len(hits) != 2 ||
		hits[0].Path != "cache.go" {
		t.Fatalf("code_search: %s", out)
	}
	var read struct {
		From, To, Total int
		Text            string
	}
	if out := ua.ok("code_read", map[string]any{"path": "cache.go", "from": 3, "lines": 1}); json.Unmarshal([]byte(out), &read) != nil ||
		read.From != 3 || read.To != 3 || read.Total != 4 || read.Text != "3\t// lookupCache keeps prices.\n" {
		t.Fatalf("code_read: %s", out)
	}
	ua.fails("code_read", map[string]any{"path": ".env"}, "looks like a secret")
	ua.fails("code_read", map[string]any{"path": "build/out.go"}, "git ignores it")
	ua.fails("code_read", map[string]any{"path": "../../etc/passwd"}, "isn't under the root")
	if out := ua.ok("code_files", map[string]any{"glob": "*.go"}); !strings.Contains(out, `"cache.go"`) || strings.Contains(out, "build/") {
		t.Fatalf("code_files: %s", out)
	}
	if strings.Contains(ua.ok("code_files", map[string]any{}), ".env") {
		t.Error("code_files lists the secret")
	}
}
