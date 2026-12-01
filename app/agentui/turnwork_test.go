package agentui_test

import (
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// Under an agent's reply, one line says what its turn did: how long it worked, what it read and searched, what it
// edited and the tests it ran. A click unfolds it into the turn's calls.
func TestAReplyShowsTheWorkBehindIt(t *testing.T) {
	s := apptest.SessionScene(t, core.KindWork, apptest.SidebarProjects(t), apptest.MockupSize)
	se, _ := s.Store().State().Session("eng-2310")
	snap := se.Snapshot()
	at := s.Now().Add(-10 * time.Minute)
	snap.Threads[0].Comments = []core.Comment{
		{ID: "c1", Author: core.AuthorYou, Body: "Evict stale entries", Time: at, Delivered: true},
		{ID: "c2", Author: core.AuthorAgent, Name: "fake", Body: "Fixed: entries carry the index generation.", Time: at.Add(190 * time.Second)},
	}
	tool := func(id, name, title string, d time.Duration, diff *core.FileDiff) core.Item {
		return core.Item{ID: id, Kind: core.ItemTool, Tool: name, Title: title, Done: true, Time: at.Add(d), Diff: diff}
	}
	snap.Transcript = []core.Item{
		{ID: "u", Kind: core.ItemUser, Text: `<thread id="t1">Evict stale entries</thread>`, Time: at},
		tool("r1", "Read", "Read internal/api/handler.go", 10*time.Second, nil),
		tool("r2", "Read", "Read internal/cache/cache.go", 20*time.Second, nil),
		tool("g1", "Grep", "Grep Generation", 30*time.Second, nil),
		tool("e1", "Edit", "Edit internal/api/handler.go", 60*time.Second, &core.FileDiff{Path: "internal/api/handler.go", Added: 3, Removed: 1}),
		tool("b1", "Bash", "Bash go test ./internal/api/", 120*time.Second, nil),
		{ID: "re", Kind: core.ItemTool, Tool: "mcp__oriel__reply", Input: `{"thread":"t1","body":"Fixed"}`, Done: true, Time: at.Add(190 * time.Second)},
	}
	s.Apply(core.SessionSynced{Session: snap})
	s.Run("request.open", registry.Args{"thread": "t1"})
	s.Frame()
	line := "Worked 3m 10s · read 2 files · 1 search · edited handler.go +3 −1 · go test ✓"
	s.WantFrame("Fixed: entries carry the index generation.", "Worked 3m 10s · read 2 files · 1 search · edited handler.go +3 −1") // cut to fit
	s.ClickOn(line)
	s.Frame()
	s.WantFrame("Read internal/api/handler.go", "Grep Generation", "Edit internal/api/handler.go", "Bash go test ./internal/api/")
	if s.Has("mcp__oriel__reply") {
		t.Error("the reply's own call is listed as its work")
	}
}
