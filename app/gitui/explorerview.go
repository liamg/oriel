package gitui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/gitx"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

type explorerView struct{ e *Explorer }

func (v explorerView) Title(string) string { return "Explorer" }
func (v explorerView) EdgeToEdge()         {}
func (v explorerView) Build(vc uireg.ViewCtx) ui.Node {
	return &ui.Func{Key: "explorer", Fn: func(c *ui.Ctx) {
		v.e.work = nil
		if vc.Project != "" {
			v.e.work = v.e.Git.tree(kit.ProjectsHere(v.e.h).Dir(vc.Project))
		}
		v.e.build(c, vc.Bare)
	}}
}

// Heading is the Explorer's scope switch and options, on the heading of what it's drawn bare in: Changed or All with
// their counts, and Uncommitted while it's on (a repo's menu has it).
func (v explorerView) Heading(c *ui.Ctx, _ uireg.ViewCtx) {
	e := v.e
	sc := e.scope()
	chg, unc, all := "", "", ""
	if st := e.shown(); st != nil {
		x := e.indexFor(st)
		chg, unc, all = fmt.Sprint(" ", x.scope(gitx.Changed).count), fmt.Sprint(" ", x.uncommitted), fmt.Sprint(" ", x.scope(gitx.All).count)
	}
	labels, scopes := []string{"CHANGED" + chg, "ALL" + all}, []gitx.Scope{gitx.Changed, gitx.All}
	if sc == gitx.Uncommitted {
		labels, scopes = []string{"CHG" + chg, "UNC" + unc, "ALL" + all}, []gitx.Scope{gitx.Changed, gitx.Uncommitted, gitx.All}
	}
	i := max(slices.Index(scopes, sc), 0)
	c.Row("explorer.heading", ui.Style{Gap: 4, Cross: ui.Center}, func(c *ui.Ctx) {
		if widget.Segmented(c, "scope", labels, &i, widget.SegmentedOpts{Help: "files/explorer#scopes", Label: "Explorer scope"}) {
			e.keep(func(k *explorerKept) { k.Scope = explorerScopes[scopes[i]] })
		}
		e.options(c)
	})
}

// revealed is the row explorer.file.reveal asked for, once, while All shows the tree it's in.
func (e *Explorer) revealed(sc gitx.Scope) string {
	if e.reveal == "" || sc != gitx.All {
		return ""
	}
	rel, err := filepath.Rel(e.git().Root(), e.reveal)
	e.reveal = ""
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	return "\x00" + filepath.ToSlash(rel)
}
