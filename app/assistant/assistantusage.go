package assistant

import (
	"fmt"
	"strings"

	"github.com/liamg/oriel/core"
)

// Usage watch: a plan window crossing 80% is a moment, and 95% an urgent one, once each per window.

var usageMarks = []float64{.95, .8}

func usageKey(u core.ProviderUsage, w core.UsageWindow) string {
	return strings.Join([]string{u.Provider, u.Account, w.Name, w.Resets.Format("2006-01-02T15:04")}, "|")
}

// watchUsage raises the highest mark each window of u has newly crossed.
func (x *Assistant) watchUsage(u core.ProviderUsage) {
	if x.watcher.usage == nil {
		x.watcher.usage = map[string]float64{}
	}
	for _, w := range u.Windows {
		k := usageKey(u, w)
		for _, mark := range usageMarks {
			if w.Used < mark || x.watcher.usage[k] >= mark {
				continue
			}
			x.watcher.usage[k] = mark
			name := strings.TrimSpace(u.Provider + " " + w.Name)
			text := fmt.Sprintf("%s window at %.0f%%", name, w.Used*100)
			if !w.Resets.IsZero() {
				text += ", resets " + w.Resets.Format("Mon 15:04")
			}
			text += ". Say what's using it (sessions, usage) and offer to stop the least urgent running session: a job before a work session, never one waiting on the user."
			x.add(moment{Kind: momentUsage, Name: name, Text: text, Notable: true, Urgent: mark >= .95, Key: k})
			break
		}
	}
}
