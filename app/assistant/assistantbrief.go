package assistant

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The morning brief: the first time the window takes focus after briefFrom on a day, with the user away briefAway
// or more, Ori says in one turn how things stand and lists what came in, as rows. What was queued for remarks goes
// into it.

const (
	briefHow  = "brief"
	briefFrom = 5 // the hour of the day it may come from
	briefAway = 6 * time.Hour
)

// brief is kept in StateDir/ori/brief.json: when the user last left the window, and the day of the last brief.
type brief struct {
	Away  time.Time `json:"away"`
	Day   string    `json:"day"`
	Retro string    `json:"retro,omitempty"` // the week of the last Friday retro
	// Review prep: the requests seen, and how many were prepped on PrepDay.
	Prepped []string `json:"prepped,omitempty"`
	PrepDay string   `json:"prepDay,omitempty"`
	Preps   int      `json:"preps,omitempty"`
}

func (x *Assistant) briefFile() string {
	if x.StateDir == "" {
		return ""
	}
	return filepath.Join(x.StateDir, "ori", "brief.json")
}

func (x *Assistant) loadBrief() {
	if f := x.briefFile(); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			_ = json.Unmarshal(b, &x.brief)
		}
	}
}

func (x *Assistant) saveBrief() {
	if f := x.briefFile(); f != "" {
		if b, err := json.Marshal(x.brief); err == nil {
			x.places.Write(f, b)
		}
	}
}

// left notes the user leaving the window.
func (x *Assistant) left(now time.Time) {
	x.brief.Away = now
	x.saveBrief()
}

// briefSoon gives the morning brief if it's due.
func (x *Assistant) briefSoon() {
	now := x.h.Clock().Now()
	day := now.Format(time.DateOnly)
	if !x.remarking() || !x.bool("assistant.brief") || now.Hour() < briefFrom || x.brief.Day == day ||
		x.brief.Away.IsZero() || now.Sub(x.brief.Away) < briefAway {
		return
	}
	if x.conv.Busy() || len(x.conv.Waiting()) > 0 {
		x.h.Clock().AfterFunc(time.Minute, func() { x.h.Do(x.briefSoon) })
		return
	}
	away := x.brief.Away
	x.brief.Day = day
	x.saveBrief()
	ms := x.remarks.queue
	x.remarks.queue, x.remarks.last = nil, now
	x.topics.prompted = x.briefTopic(now)
	x.conv.Prompt(briefPrompt(now, away, ms), briefHow)
}

// briefTopic is the day's brief's topic.
func (x *Assistant) briefTopic(now time.Time) string {
	x.topics.n++
	tp := &topic{ID: fmt.Sprintf("t%d-%d", now.Unix(), x.topics.n), Name: "Morning brief · " + now.Format("Mon 2 Jan"), Kind: briefHow,
		Opened: now, Last: now}
	x.topics.List = append([]*topic{tp}, x.topics.List...)
	return tp.ID
}

// briefPrompt is what the brief's turn is told.
func briefPrompt(now, away time.Time, ms []moment) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Morning brief: the user is back after %s away (since %s). ", awayFor(now.Sub(away)), away.Format("Mon 15:04"))
	b.WriteString("Read activity since then, my_prs, links, and your notes (recall) for anything due today.\n")
	if len(ms) > 0 {
		b.WriteString("Moments held for them meanwhile:\n")
		for _, m := range ms {
			fmt.Fprintf(&b, "- %s %s: %s\n", m.At.Format("15:04"), m.Kind, m.Text)
		}
	}
	b.WriteString("Reply with one line on how things stand, then at most 5 items as rows, most pressing first: what merged, what waits on them, " +
		"CI that broke, gaps, notes that came due, each opening its session or PR. If nothing happened, say so in one line with no rows.")
	return b.String()
}

// awayFor is a duration as hours, or minutes under one.
func awayFor(d time.Duration) string {
	if d < time.Hour {
		return fmt.Sprintf("%d minutes", int(d.Minutes()))
	}
	return fmt.Sprintf("%d hours", int(d.Hours()))
}
