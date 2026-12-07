package agentui

import (
	"fmt"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// fileCards are a message's attached files, each a card: click it to open the file in a tab, or save a copy.
func (x *Requests) fileCards(c *ui.Ctx, files []core.LocalFile) {
	th := c.Theme()
	for i, f := range files {
		fi, st := kit.ReadsIn(c).Stat(f.Path)
		size := ""
		switch {
		case fi != nil:
			size = kit.Bytes(fi.Size())
		case !st.Loading():
			size = "missing"
		}
		c.Row(fmt.Sprint("file", i), ui.Style{Gap: 4, Pad: ui.PadXY(4, 2), Radius: 6, Stroke: th.C(tBlockLine), Border: 1, Cross: ui.Center},
			func(c *ui.Ctx) {
				if widget.Clickable(c, "open", ui.Style{Dir: ui.Row, Pad: ui.PadXY(6, 4), Gap: 8, Cross: ui.Center, Radius: 4, Focusable: true,
					Label: "Open " + f.Name, Help: "agent/requests#attach"}, func(c *ui.Ctx) {
					c.Text("i", "▫", widget.MonoFont(12, th.C(theme.FgFaint)))
					c.Text("n", f.Name, widget.MonoFont(11.5, th.C(theme.Accent)))
					c.Text("s", size, widget.MonoFont(10.5, th.C(theme.FgFaint)))
				}).Clicked {
					x.run("editor.open", registry.Args{"path": f.Path, "place": "tab"})
				}
				if widget.IconButton(c, "save", "↓", widget.IconButtonOpts{Label: "Save " + f.Name + " as…", Help: "agent/requests#attach"}) {
					x.run("request.file.save", registry.Args{"path": f.Path, "name": f.Name})
				}
			})
	}
}
