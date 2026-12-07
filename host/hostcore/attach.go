package hostcore

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/internal/imagex"
	"github.com/liamg/oriel/internal/pathx"
	"github.com/liamg/oriel/sandbox"
)

const (
	maxAttach = 32 << 20 // the largest file a session's agent is handed
	attachID  = 6        // the bytes of the id each kept file's name starts with
)

// AttachmentsDir is where session id's agent's files are kept, which a sandboxed agent sees too; with no id, where
// files wait for a session that hasn't started (a picture pasted into the launcher).
func (e Env) AttachmentsDir(id core.SessionID) string {
	if id == "" {
		return filepath.Join(e.Home, "attachments")
	}
	return sandbox.AttachmentsDir(filepath.Join(e.SessionDir(id), "agent"))
}

// Attach keeps data named name, or a copy of the file at path, in session id's attachments, and returns where it is.
func (e Env) Attach(id core.SessionID, name string, data []byte, path string) (string, error) {
	name = attachName(name, path)
	if name == "" {
		return "", errors.New("an attachment needs a name or a path")
	}
	dir := e.AttachmentsDir(id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, NewID(attachID)+"-"+name)
	if path == "" {
		if len(data) > maxAttach {
			return "", fmt.Errorf("%s is over %d MB", name, maxAttach>>20)
		}
		return dst, os.WriteFile(dst, data, 0o644)
	}
	return dst, copyAttachment(path, dst)
}

// AttachPrompt copies into session id's attachments what a new session's prompt md gives its agent: the pictures on
// this machine it shows, and the files it links to that were waiting for it (AttachmentsDir with no id). It returns
// md showing and linking to the copies.
func (e Env) AttachPrompt(id core.SessionID, md string) (string, error) {
	waiting := e.AttachmentsDir("")
	paths := slices.DeleteFunc(core.LocalImages(md), func(p string) bool { return !imagex.IsImage(p) })
	for _, f := range core.LocalFiles(md) {
		if pathx.Inside(f.Path, waiting) {
			paths = append(paths, f.Path)
		}
	}
	for _, p := range paths {
		if fi, err := os.Stat(p); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		name := filepath.Base(p)
		if pathx.Inside(p, waiting) {
			name = keptName(name)
		}
		kept, err := e.Attach(id, name, nil, p)
		if err != nil {
			return md, err
		}
		md = strings.ReplaceAll(md, p, kept)
	}
	return md, nil
}

// keptName is the name Attach kept a file under, without the id it put before it.
func keptName(base string) string {
	if n := 2 * attachID; len(base) > n+1 && base[n] == '-' {
		return base[n+1:]
	}
	return base
}

// attachName is a file's name as it's kept: its base, with what a path or a shell would trip on replaced.
func attachName(name, path string) string {
	if name == "" && path != "" {
		name = filepath.Base(path)
	}
	return strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r < ' ' || r == ' ' || r == '(' || r == ')' {
			return '-'
		}
		return r
	}, strings.TrimLeft(name, "."))
}

func copyAttachment(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	switch {
	case fi.IsDir():
		return fmt.Errorf("%s is a folder", filepath.Base(src))
	case fi.Size() > maxAttach:
		return fmt.Errorf("%s is over %d MB", filepath.Base(src), maxAttach>>20)
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
