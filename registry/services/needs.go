package services

import "github.com/liamg/oriel/registry"

// NeedsService is the queue of what waits on you: every NeedsSource's items, oldest first, as the needs plugin keeps
// them.
const NeedsService = "needs"

// Needs is what the queue says about each session, for its tab and its strip.
type Needs interface {
	// Count is how many items wait on you in session, snoozed ones left out, and the tone of the first: its tab's badge.
	Count(session string) (n int, tone string)
	// Waiting is how many items wait on you in every session and none: the pill's count.
	Waiting() int
	// Outside is how many items wait on you in none of sessions, snoozed ones left out: those with no session, and
	// those for a session not listed. Home's tab counts them, given the sessions with a tab.
	Outside(sessions []string) int
	// Calling says a Prompt item waits in session while another session is in front: the newest's key (a new one
	// calls again) and tone. Its tab calls for you.
	Calling(session string) (key, tone string, ok bool)
	// Next is the first item waiting on you outside session: the session it's in ("" for none) and its title. ⌘J goes
	// there.
	Next(except string) (session, title string, ok bool)
}

// NeedsOf is the window's queue, if a plugin keeps one.
func NeedsOf(r registry.Contributions) (Needs, bool) {
	return registry.ServiceOf[Needs](r, NeedsService)
}

// HomeService is Home, the window's place for what no session owns, as the shell keeps it.
const HomeService = "home"

// Home says which of Home's sections the window shows.
type Home interface {
	// Showing is the section Home shows while it's what the window shows (in front, or with no session), by name;
	// "" while a session is in front.
	Showing() string
}

// HomeShowing is the section Home shows now, by name; "" while a session is in front, or with no Home.
func HomeShowing(r registry.Contributions) string {
	if h, ok := registry.ServiceOf[Home](r, HomeService); ok {
		out := ""
		registry.IgnorePanic(func() { out = h.Showing() })
		return out
	}
	return ""
}
