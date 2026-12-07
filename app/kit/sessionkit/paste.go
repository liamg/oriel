package sessionkit

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host/hostapi"
	"github.com/liamg/oriel/internal/imagex"
	"github.com/liamg/oriel/internal/pathx"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/ui/widget"
)

// PastedFiles is what a field writing to session id's agent makes of pasted and dropped files and pictures
// (widget.InputOpts.Files): markdown the thread shows and the agent reads. A picture is an image; a file in one of the
// session's projects is a link to it; any other file is copied where the agent can read it (hostapi.Attach) first.
// With no id it's for a session yet to start, which takes the copies as it starts.
func PastedFiles(h plugin.Host, id core.SessionID) func(widget.Pasted) string {
	return func(p widget.Pasted) string {
		fail := func(err error) {
			kit.NotifyError(h, "paste.files", err, true)
		}
		if len(p.Image) > 0 {
			w, err := SessionCalls(h)
			if err != nil {
				return ""
			}
			path, err := w.Attach(hostapi.AttachReq{Session: id, Name: "pasted-" + h.Clock().Now().Format("150405") + ".png", Data: p.Image})
			if err != nil {
				fail(err)
				return ""
			}
			return "![image](" + path + ") "
		}
		var projects []core.Project
		if se, ok := h.Session(id); ok {
			projects = se.Projects()
		}
		var out []string
		for _, path := range p.Paths {
			md, err := AttachPath(h, id, projects, path)
			if err != nil {
				fail(err)
				continue
			}
			out = append(out, md)
		}
		if len(out) == 0 {
			return ""
		}
		return strings.Join(out, " ") + " "
	}
}

// AttachPath is markdown for a file given to session id's agent: a link to it where it is, in one of projects, else
// to a copy kept where the agent can read it (hostapi.Attach).
func AttachPath(h plugin.Host, id core.SessionID, projects []core.Project, path string) (string, error) {
	name := filepath.Base(path)
	if !slices.ContainsFunc(projects, func(p core.Project) bool { return pathx.Inside(path, p.Dir) }) {
		w, err := SessionCalls(h)
		if err != nil {
			return "", err
		}
		kept, err := w.Attach(hostapi.AttachReq{Session: id, Path: path})
		if err != nil {
			return "", fmt.Errorf("%s: %w", name, err)
		}
		path = kept
	}
	return mdFile(name, path), nil
}

// mdFile is a file as markdown: an image for a picture, else a link named name.
func mdFile(name, path string) string {
	if imagex.IsImage(path) {
		return "![" + name + "](" + mdDest(path) + ")"
	}
	return "[" + name + "](" + mdDest(path) + ")"
}

// mdDest is a path as a link's destination: in <…> when it has a space or a parenthesis.
func mdDest(path string) string {
	if strings.ContainsAny(path, " ()") {
		return "<" + path + ">"
	}
	return path
}
