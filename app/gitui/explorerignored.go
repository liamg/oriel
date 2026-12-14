package gitui

import (
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/draw"
	"github.com/liamg/oriel/gitx"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui/widget"
)

// ignoredID heads the rows of what's in an ignored folder, before each one's path on disk.
const ignoredID = "\x04"

func (e *Explorer) watchIgnored() {
	e.ignored = draw.NewDirTree(e.h)
	e.Add(registry.DisposeFunc(e.ignored.Close))
}

// ignoredDir is the folder on disk of an ignored folder's row in All, or "".
func (e *Explorer) ignoredDir(id string, st *gitx.State) string {
	p, ok := strings.CutPrefix(id, "\x00")
	if !ok || !strings.HasSuffix(p, "/") || !st.Ignored(p) {
		return ""
	}
	return e.git().abs(strings.TrimSuffix(p, "/"))
}

// openedIgnored reads what's in an ignored folder its row opened.
func (e *Explorer) openedIgnored(id string, st *gitx.State) {
	if dir := e.ignoredDir(id, st); dir != "" {
		e.ignored.Read(dir)
		return
	}
	e.ignored.ReadOpened(id, ignoredID)
}

// ignoredKids is what an ignored folder holds, read from disk when it's opened, tinted as ignored.
func (e *Explorer) ignoredKids(th *theme.Resolved, dir string) []widget.TreeItem {
	kids := e.ignored.Folder(dir, ignoredID)
	var tint func([]widget.TreeItem) []widget.TreeItem
	tint = func(its []widget.TreeItem) []widget.TreeItem {
		out := its[:0:0]
		for _, it := range its {
			if !e.hidden && strings.HasPrefix(it.Label, ".") {
				continue
			}
			it.Tone, it.Help = th.C(kit.TGitIgnored), "files/explorer#ignored"
			it.Children = tint(it.Children)
			out = append(out, it)
		}
		return out
	}
	return tint(kids)
}
