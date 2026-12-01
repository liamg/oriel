package core

import "maps"

func init() {
	RegisterEvent[PaneSet]("PaneSet")
}

// Pane is how the window shows a pane of a session's views: folded away or not, and its width once resized (0 is
// the view's own default). The app keeps it; a sync of the session leaves it as it is.
type Pane struct {
	Folded bool    `json:"folded,omitempty"`
	Width  float32 `json:"width,omitempty"`
}

// Pane is the pane name's state; the zero Pane until it's set.
func (s SessionState) Pane(name string) Pane { return s.Panes[name] }

// PaneSet sets a pane's state in a session, by the name its view gives it ("diff.right").
type PaneSet struct {
	ID   SessionID `json:"id"`
	Name string    `json:"name"`
	Pane Pane      `json:"pane"`
}

func (e PaneSet) Scope() SessionID { return e.ID }

func (e PaneSet) Apply(s *State) error {
	se, err := s.mustSession(e.ID)
	if err != nil {
		return err
	}
	ps := maps.Clone(se.Panes)
	if ps == nil {
		ps = map[string]Pane{}
	}
	ps[e.Name] = e.Pane
	se.Panes = ps
	return nil
}
