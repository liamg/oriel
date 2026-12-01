package core

import "testing"

// A pane's fold and width are kept per session, and a sync of the session leaves them as they are.
func TestPaneSetIsKeptPerSession(t *testing.T) {
	s := &State{Sessions: []SessionState{{ID: "a"}, {ID: "b"}}}
	if err := (PaneSet{ID: "a", Name: "diff.right", Pane: Pane{Folded: true, Width: 420}}).Apply(s); err != nil {
		t.Fatal(err)
	}
	if p := s.session("a").Pane("diff.right"); !p.Folded || p.Width != 420 {
		t.Errorf("session a's pane: %+v", p)
	}
	if p := s.session("b").Pane("diff.right"); p != (Pane{}) {
		t.Errorf("session b's pane changed with a's: %+v", p)
	}
	if err := (SessionSynced{Session: SessionState{ID: "a", Name: "synced"}}).Apply(s); err != nil {
		t.Fatal(err)
	}
	if p := s.session("a").Pane("diff.right"); !p.Folded || p.Width != 420 {
		t.Errorf("a sync dropped the pane: %+v", p)
	}
	if err := (PaneSet{ID: "x", Name: "diff.right"}).Apply(s); err == nil {
		t.Error("a pane set on no session")
	}
}
