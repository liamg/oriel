package assistant

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit/sessionkit"
	"github.com/liamg/oriel/host/hostapi"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/ui/widget"
)

// jobLine is a saved job as the assistant reads it.
type jobLine struct {
	Name     string `json:"name"`
	Title    string `json:"title,omitempty"`
	Schedule string `json:"schedule,omitempty"`
	Running  bool   `json:"running,omitempty"`
	LastRun  string `json:"lastRun,omitempty"` // done, blocked, stopped
	Summary  string `json:"summary,omitempty"`
	LastAt   string `json:"lastAt,omitempty"`

	at time.Time
}

func (x *Assistant) jobs(context.Context) []jobLine {
	w, err := sessionkit.JobCalls(x.h)
	if err != nil {
		return nil
	}
	st := x.h.State()
	var out []jobLine
	for _, j := range w.Jobs() {
		l := jobLine{Name: j.Name, Title: j.Title}
		if j.Schedule.Every != "" {
			l.Schedule = j.Schedule.String()
		}
		for _, s := range st.Sessions {
			if hostapi.JobOf(s) != j.Name || s.Created.Before(l.at) {
				continue
			}
			r := hostapi.RunOf(s)
			l.at, l.LastRun, l.Summary, l.Running = s.Created, r.Status, clipLine(r.Summary, 300), r.Status == hostapi.RunRunning
			l.LastAt = s.Created.Format(time.RFC3339)
		}
		out = append(out, l)
	}
	slices.SortFunc(out, func(a, b jobLine) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func (x *Assistant) toolJobs(ctx registry.Ctx, _ registry.Args) (any, error) {
	out := x.jobs(ctx)
	if out == nil {
		out = []jobLine{}
	}
	return out, nil
}

func (x *Assistant) job(ctx context.Context, p registry.Args) (jobLine, error) {
	name := p.Trimmed("name")
	var hits []jobLine
	for _, j := range x.jobs(ctx) {
		if j.Name == name || strings.EqualFold(j.Title, name) {
			hits = append(hits, j)
		}
	}
	switch len(hits) {
	case 0:
		return jobLine{}, fmt.Errorf("no job called %s: read jobs", name)
	case 1:
		return hits[0], nil
	}
	return jobLine{}, fmt.Errorf("more than one job is called %s: ask which", name)
}

func (x *Assistant) confirmRunJob(ctx registry.Ctx, p registry.Args) (registry.Confirmation, error) {
	j, err := x.job(ctx, p)
	if err != nil {
		return registry.Confirmation{}, err
	}
	title := cmp.Or(j.Title, j.Name)
	last := "never run"
	if j.LastRun != "" {
		last = j.LastRun + ", " + widget.AgoLabel(x.h.Clock().Now(), j.at) + " ago"
	}
	c := registry.Confirmation{Title: "Run a job", Lead: "The assistant wants to run this saved job now, in a fresh workspace:",
		Rows: []registry.ConfirmRow{{Key: "job", Value: title}, {Key: "last run", Value: last}},
		Line: "run " + title}
	if j.Summary != "" {
		c.Block = &registry.ConfirmBlock{Label: "What the last run said", Text: j.Summary}
	}
	if j.Running {
		c.Note = "A run of this job is still going."
	}
	return c, nil
}

func (x *Assistant) toolRunJob(ctx registry.Ctx, p registry.Args) (any, error) {
	j, err := x.job(ctx, p)
	if err != nil {
		return nil, err
	}
	c, err := sessionkit.JobCalls(x.h)
	if err != nil {
		return nil, err
	}
	id, err := c.RunJob(ctx, j.Name)
	if err != nil {
		return nil, err
	}
	return x.started(id, "running "+cmp.Or(j.Title, j.Name), "job"), nil
}
