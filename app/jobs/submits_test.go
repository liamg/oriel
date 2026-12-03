package jobs_test

import (
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/ui/widget"
)

// Save keeps the form up, saving, until the page lists the job: no frame shows the form gone with the job missing.
// Delete stays busy until the job is off the list.
func TestJobSaveAndDeleteShowBusyUntilThePageShowsThem(t *testing.T) {
	jr := rig.NewJobs(t)
	s := apptest.New(t, apptest.Options{Config: apptest.Connect(jr.W)})
	s.SetNow(time.Date(2026, 10, 13, 9, 0, 0, 0, time.UTC))
	x := jobsOf(s)
	s.Run("jobs.new", registry.Args{"prompt": "Sweep stale deps", "title": "Sweep deps"})
	s.Until("the agents", func() bool { return x.FormAgents().Phase == widget.Ready })
	listed := func() bool { return s.Find("Delete") != nil && strings.Contains(s.Text(), "Sweep deps") }
	formOpen := func() bool { _, _, open := x.Form(); return open }
	s.Submits("the save", func() { s.ClickOn("Save") },
		func() bool { return !formOpen() && !listed() },
		func() bool { return !formOpen() && listed() })

	s.ClickOn("Delete")
	s.Submits("the delete", func() { s.ClickOn("Sure?") },
		func() bool { return s.Find("Sure?") == nil && s.Find("Deleting") == nil && listed() },
		func() bool { return len(jr.W.Jobs()) == 0 && !listed() })
}
