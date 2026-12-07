package host

import (
	"github.com/liamg/oriel/host/hostapi"
)

// Attach keeps a file for a session's agent in the session's agent folder, which a sandboxed agent sees too, and
// returns where it is. With no session it waits in the host's own folder, for the prompt of a session yet to start.
func (w *Host) Attach(r hostapi.AttachReq) (_ string, err error) {
	defer w.env.Recover("Attach", &err)
	if r.Session != "" {
		if _, err := w.session(r.Session); err != nil {
			return "", err
		}
	}
	return w.env.Attach(r.Session, r.Name, r.Data, r.Path)
}
