package uireg_test

import (
	"strings"
	"testing"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
)

// A session's navigator sections come in order, those that lead in its kind first; a disposed one goes.
func TestNavSections(t *testing.T) {
	r := kindsReg(nil)
	planning := func(se core.SessionState) bool { return se.Kind == "plan" }
	r.Contribute(uireg.NavSection{Name: "repos", Order: 20})
	d := r.Contribute(uireg.NavSection{Name: "requests", Order: 10})
	r.Contribute(uireg.NavSection{Name: "docs", Order: 5, When: planning, Lead: planning})
	work, plan := core.SessionState{ID: "w", Kind: "work"}, core.SessionState{ID: "p", Kind: "plan"}
	if got := sectionNames(uireg.NavSections(r, work)); got != "requests repos" {
		t.Errorf("a work session's sections %q", got)
	}
	if got := sectionNames(uireg.NavSections(r, plan)); got != "docs requests repos" {
		t.Errorf("a plan's sections %q", got)
	}
	d.Dispose()
	if got := sectionNames(uireg.NavSections(r, work)); got != "repos" {
		t.Errorf("after dispose, sections %q", got)
	}
}

func sectionNames(ss []uireg.NavSection) string {
	var out []string
	for _, s := range ss {
		out = append(out, s.Name)
	}
	return strings.Join(out, " ")
}

// A tool for kinds, or for what a kind can do, is a tool of those sessions alone; with no session, only one for every
// kind is.
func TestNavToolKinds(t *testing.T) {
	r := kindsReg(nil)
	r.Contribute(uireg.NavTool{Name: "search", Order: 10})
	r.Contribute(uireg.NavTool{Name: "pull-request", Order: 20, Can: core.Ships})
	r.Contribute(uireg.NavTool{Name: "plan-only", Order: 30, Kinds: []core.Kind{"plan"}})
	names := func(se core.SessionState) string {
		var out []string
		for _, tool := range uireg.NavTools(r, se) {
			out = append(out, tool.Name)
		}
		return strings.Join(out, " ")
	}
	if got := names(core.SessionState{ID: "w", Kind: "work"}); got != "search pull-request" {
		t.Errorf("a work session's tools %q", got)
	}
	if got := names(core.SessionState{ID: "p", Kind: "plan"}); got != "search plan-only" {
		t.Errorf("a plan's tools %q", got)
	}
	if got := names(core.SessionState{}); got != "search pull-request" {
		t.Errorf("with no session, tools %q", got)
	}
}

// What plugins add to a repo's state line, by order; one that panics adds nothing.
func TestRepoLineParts(t *testing.T) {
	r := uireg.New()
	r.Contribute(uireg.RepoLine{Name: "ci", Order: 20, Parts: func(p, dir string) []uireg.StatePart {
		return []uireg.StatePart{{Text: "CI failing", Style: "error", Dot: true}}
	}})
	r.Contribute(uireg.RepoLine{Name: "pr", Order: 10, Parts: func(p, dir string) []uireg.StatePart {
		return []uireg.StatePart{{Text: "#790 " + p}}
	}})
	r.Contribute(uireg.RepoLine{Name: "boom", Order: 30, Parts: func(string, string) []uireg.StatePart { panic("boom") }})
	got := uireg.RepoLineParts(r, "api", "/w/api")
	if len(got) != 2 || got[0].Text != "#790 api" || got[1].Text != "CI failing" || !got[1].Dot {
		t.Errorf("parts %+v", got)
	}
}

// A repo's next step is the first a line gives, by order; one that panics, or says none, gives way to the next.
func TestRepoNext(t *testing.T) {
	r := uireg.New()
	r.Contribute(uireg.RepoLine{Name: "boom", Order: 5, Next: func(string, string) (uireg.RepoStep, bool) { panic("boom") }})
	r.Contribute(uireg.RepoLine{Name: "none", Order: 8, Next: func(string, string) (uireg.RepoStep, bool) { return uireg.RepoStep{}, false }})
	r.Contribute(uireg.RepoLine{Name: "ship", Order: 10, Next: func(p, dir string) (uireg.RepoStep, bool) {
		return uireg.RepoStep{Label: "Commit…", Command: "ship.open", Args: registry.Args{"project": p}}, true
	}})
	r.Contribute(uireg.RepoLine{Name: "later", Order: 20, Next: func(string, string) (uireg.RepoStep, bool) {
		return uireg.RepoStep{Label: "Later", Command: "later.run"}, true
	}})
	got, ok := uireg.RepoNext(r, "api", "/w/api")
	if !ok || got.Label != "Commit…" || got.Args.String("project") != "api" {
		t.Errorf("next %+v, %v", got, ok)
	}
	if _, ok := uireg.RepoNext(uireg.New(), "api", "/w/api"); ok {
		t.Error("a next step with no lines")
	}
}

// The place showing is the one whose Shown says so; two at once (one opening over the other) is no answer yet, and
// one that panics isn't showing.
func TestShownPlace(t *testing.T) {
	r := uireg.New()
	stats, jobs := false, false
	r.Contribute(uireg.Place{Name: "stats", Shown: func() bool { return stats }})
	r.Contribute(uireg.Place{Name: "jobs", Shown: func() bool { return jobs }})
	r.Contribute(uireg.Place{Name: "broken", Shown: func() bool { panic("boom") }})
	check := func(want string, wantOK bool) {
		t.Helper()
		if got, ok := uireg.ShownPlace(r); got != want || ok != wantOK {
			t.Errorf("ShownPlace = %q, %v; want %q, %v", got, ok, want, wantOK)
		}
	}
	check("", true)
	stats = true
	check("stats", true)
	jobs = true
	check("", false)
	stats = false
	check("jobs", true)
	if p, _, ok := uireg.PlaceByName(r, "jobs"); !ok || p.Name != "jobs" {
		t.Errorf("PlaceByName(jobs) = %+v, %v", p, ok)
	}
}

// A slot's indicators come in Order; the generation moves as any contribution comes or goes, so a cache of
// what they built knows to start again.
func TestIndicators(t *testing.T) {
	r := uireg.New()
	g0 := r.ContributionsGen()
	r.Contribute(uireg.Indicator{Name: "b", Slot: uireg.SlotHUD, Order: 20})
	d := r.Contribute(uireg.Indicator{Name: "a", Slot: uireg.SlotHUD, Order: 30})
	r.Contribute(uireg.Indicator{Name: "c", Slot: uireg.SlotHUD, Order: 10})
	r.Contribute(uireg.Indicator{Name: "x", Slot: uireg.SlotTitleBar})
	var names []string
	for _, i := range uireg.Indicators(r, uireg.SlotHUD) {
		names = append(names, i.Name)
	}
	if strings.Join(names, " ") != "c b a" {
		t.Errorf("the hud slot's indicators: %v", names)
	}
	g1 := r.ContributionsGen()
	if g1 == g0 {
		t.Error("contributing didn't move the generation")
	}
	d.Dispose()
	if r.ContributionsGen() == g1 || len(uireg.Indicators(r, uireg.SlotHUD)) != 2 {
		t.Error("disposing one didn't take it out, or move the generation")
	}
}

// A section that replaces another takes its place in the sessions it's in, and only there.
func TestNavSectionReplaces(t *testing.T) {
	r := kindsReg(nil)
	r.Contribute(uireg.NavSection{Name: "repos", Order: 20})
	r.Contribute(uireg.NavSection{Name: "files", Order: 15, When: func(se core.SessionState) bool { return se.Kind == "review" }, Replaces: "repos"})
	if got := sectionNames(uireg.NavSections(r, core.SessionState{ID: "r", Kind: "review"})); got != "files" {
		t.Errorf("a review's sections: %q", got)
	}
	if got := sectionNames(uireg.NavSections(r, core.SessionState{ID: "w", Kind: "work"})); got != "repos" {
		t.Errorf("a work session's sections: %q", got)
	}
}

// An indicator whose Shown says no leaves its slot until it says yes; one without Shown is always there.
func TestIndicatorsShown(t *testing.T) {
	r := kindsReg(nil)
	waiting := false
	r.Contribute(uireg.Indicator{Name: "today", Slot: uireg.SlotNowSide, Order: 20})
	r.Contribute(uireg.Indicator{Name: "needs", Slot: uireg.SlotNowSide, Order: 10, Shown: func() bool { return waiting }})
	names := func() string {
		var out []string
		for _, i := range uireg.Indicators(r, uireg.SlotNowSide) {
			out = append(out, i.Name)
		}
		return strings.Join(out, " ")
	}
	if got := names(); got != "today" {
		t.Errorf("with nothing waiting, the slot holds %q", got)
	}
	waiting = true
	if got := names(); got != "needs today" {
		t.Errorf("with something waiting, the slot holds %q", got)
	}
}
