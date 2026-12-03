package kit

import (
	"slices"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry/uireg"
)

// SessionSubject is what a session's row stands for: "session:" then its id.
const SessionSubject = "session:"

// PathSubject is what a file's or folder's row stands for: "path:" then its absolute path, a folder's ending in the
// path separator.
const PathSubject = "path:"

// HomeSectionSubject is what a Home section's row in Home's column stands for: "home.section:" then its name.
const HomeSectionSubject = "home.section:"

// HomePinnedSubject is what a Home section's tab stands for, once it's pinned: "home.pinned:" then its name.
const HomePinnedSubject = "home.pinned:"

// ThreadSubject is what a thread stands for: "thread:" then its session's id, "/" and its own.
func ThreadSubject(session core.SessionID, thread core.ThreadID) string {
	return "thread:" + string(session) + "/" + string(thread)
}

// OnScreen says a view on screen shows subject (uireg.Showing). Under Home, the main area's views aren't seen.
func OnScreen(h plugin.Host, subject string) bool {
	l := h.Layout()
	refs := l.Visible()
	if h.State().Home {
		refs = refs[len(l.Shown()):]
	}
	for _, ref := range refs {
		v, ok := h.ViewByID(ref.ID)
		if !ok {
			continue
		}
		if s, ok := uireg.As[uireg.Showing](v); ok && slices.Contains(s.Showing(ref.Instance), subject) {
			return true
		}
	}
	return false
}
