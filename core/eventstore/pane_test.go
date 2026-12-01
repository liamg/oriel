package eventstore

import (
	"bytes"
	"testing"

	"github.com/liamg/oriel/core"
)

// A pane's fold and width replay from the log, as they do when the app starts again, and a sync of the session
// leaves them be.
func TestPaneSetReplays(t *testing.T) {
	var log bytes.Buffer
	a := New()
	a.Subscribe(core.Filter{}, core.NewRecorder(&log).Record)
	for _, ev := range []core.Event{
		core.SessionSynced{Session: core.SessionState{ID: "inf", Kind: core.KindWork}},
		core.PaneSet{ID: "inf", Name: "diff.right", Pane: core.Pane{Width: 460}},
		core.PaneSet{ID: "inf", Name: "diff.right", Pane: core.Pane{Folded: true, Width: 460}},
		core.SessionSynced{Session: core.SessionState{ID: "inf", Kind: core.KindWork, Branch: "eng-2310"}},
	} {
		if err := a.Apply(ev); err != nil {
			t.Fatalf("%T: %v", ev, err)
		}
	}
	b := New()
	if err := core.Replay(bytes.NewReader(log.Bytes()), b); err != nil {
		t.Fatal(err)
	}
	se, _ := b.State().Session("inf")
	if p := se.Snapshot().Pane("diff.right"); p != (core.Pane{Folded: true, Width: 460}) {
		t.Errorf("replayed pane: %+v", p)
	}
	if sa, sb := snapshot(t, a), snapshot(t, b); !bytes.Equal(sa, sb) {
		t.Errorf("replayed:\n%s\nwant:\n%s", sb, sa)
	}
}
