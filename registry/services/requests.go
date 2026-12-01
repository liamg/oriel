package services

import (
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// RequestsService is the requests view as other features see it.
const RequestsService = "requests"

// Requests says which request the main area shows: what a work session's Changes follows.
type Requests interface {
	// InFront is the request session id's main area shows, if it shows one.
	InFront(session core.SessionID) (core.ThreadID, bool)
}

// RequestInFront is the request session id's main area shows; false with none, or no requests view.
func RequestInFront(r registry.Contributions, session core.SessionID) (core.ThreadID, bool) {
	x, ok := registry.ServiceOf[Requests](r, RequestsService)
	if !ok {
		return "", false
	}
	var id core.ThreadID
	registry.IgnorePanic(func() { id, ok = x.InFront(session) })
	return id, ok
}
