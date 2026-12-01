//oriel:kind job

package jobs

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/internal/words"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// activityShown is how many of a run's latest calls its navigator's Activity lists.
const activityShown = 12

// activitySection is a run's Activity, first in its navigator: it runs on its own, so its progress is the point.
func (x *Jobs) activitySection() uireg.NavSection {
	return uireg.NavSection{Name: "activity", Title: "Activity", Icon: "agent", Order: 2, Kinds: []core.Kind{core.KindJob},
		Lead: func(core.SessionState) bool { return true }, Build: func(c *ui.Ctx, vc uireg.ViewCtx) { x.activity(c, vc) }}
}

// activity is how the run is going, then its latest calls, the one running first: ◌ running, ✓ done, ✕ failed.
func (x *Jobs) activity(c *ui.Ctx, vc uireg.ViewCtx) {
	if vc.Session == nil {
		return
	}
	se, th := *vc.Session, c.Theme()
	var calls []core.Item
	for i := len(se.Transcript) - 1; i >= 0 && len(calls) < activityShown; i-- {
		if it := se.Transcript[i]; it.Kind == core.ItemTool && it.Agent == "" {
			calls = append(calls, it)
		}
	}
	c.Column("activity", ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 14, R: 12, T: 4, B: 10}, Gap: 5, Role: ui.RoleList, Label: "Activity",
		Help: "agent/jobs#activity"}, func(c *ui.Ctx) {
		state := "done"
		if se.Agent.Working {
			state = "running"
		}
		c.Text("state", fmt.Sprintf("%s · %d %s", state, se.Agent.Stats.ToolCalls, words.Plural(se.Agent.Stats.ToolCalls, "call", "calls")),
			widget.MonoFont(10.5, th.C(theme.FgFaint)))
		if len(calls) == 0 {
			c.Text("none", "Nothing yet: its calls show here as it runs.", widget.UIFont(12, th.C(theme.FgFaint)))
		}
		for i, it := range calls {
			mark, tone := "✓", th.C(theme.OK)
			switch {
			case !it.Done:
				mark, tone = "◌", th.C(theme.StatusWorking)
			case it.IsError:
				mark, tone = "✕", th.C(theme.Error)
			}
			c.Row(i, ui.Style{W: ui.Flex(1), Gap: 6, Clip: true, Role: ui.RoleListItem, Label: cmp.Or(it.Title, it.Tool)}, func(c *ui.Ctx) {
				c.Text("m", mark, widget.MonoFont(10.5, tone))
				c.Text("t", strings.TrimSpace(cmp.Or(it.Title, it.Tool)), widget.MonoFont(10.5, th.C(theme.FgMuted)))
				if !it.Done && !it.Time.IsZero() {
					c.Text("for", kit.Duration(c.Now().Sub(it.Time).Truncate(1e9)), widget.MonoFont(10, th.C(theme.FgFaint)))
				}
			})
		}
	})
}
