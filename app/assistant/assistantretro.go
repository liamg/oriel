package assistant

import (
	"fmt"
	"strings"
	"time"
)

// The Friday retro: Fridays from retroFrom, the first time the window has focus, Ori looks back on the week in one
// turn: what shipped, what kept blocking, what took longest. It's kept as a note.

const (
	retroHow  = "retro"
	retroFrom = 12
)

// retroWeek is the ISO week a retro is for: 2026-w50.
func retroWeek(t time.Time) string {
	y, w := t.ISOWeek()
	return fmt.Sprintf("%d-w%02d", y, w)
}

// nextRetro is the next Friday at retroFrom after now.
func nextRetro(now time.Time) time.Time {
	d := (int(time.Friday) - int(now.Weekday()) + 7) % 7
	at := time.Date(now.Year(), now.Month(), now.Day()+d, retroFrom, 0, 0, 0, now.Location())
	if !at.After(now) {
		at = at.AddDate(0, 0, 7)
	}
	return at
}

// retroSoon gives the retro if it's due, else wakes when it may be.
func (x *Assistant) retroSoon() {
	if x.retroTimer != nil {
		x.retroTimer.Stop()
		x.retroTimer = nil
	}
	if !x.remarking() || !x.bool("assistant.retro") {
		return
	}
	now := x.h.Clock().Now()
	week := retroWeek(now)
	if now.Weekday() != time.Friday || now.Hour() < retroFrom || x.brief.Retro == week {
		x.retroTimer = x.h.Clock().AfterFunc(nextRetro(now).Sub(now), func() { x.h.Do(x.retroSoon) })
		return
	}
	if !x.buddy.focused {
		return // the window taking focus asks again
	}
	if x.conv.Busy() || len(x.conv.Waiting()) > 0 {
		x.retroTimer = x.h.Clock().AfterFunc(time.Minute, func() { x.h.Do(x.retroSoon) })
		return
	}
	x.brief.Retro = week
	x.saveBrief()
	x.remarks.last = now
	_, w := now.ISOWeek()
	x.topics.n++
	tp := &topic{ID: fmt.Sprintf("t%d-%d", now.Unix(), x.topics.n), Name: fmt.Sprintf("Friday retro · week %d", w), Kind: retroHow, Opened: now, Last: now}
	x.topics.List = append([]*topic{tp}, x.topics.List...)
	x.topics.prompted = tp.ID
	x.conv.Prompt(retroPrompt(week, x.momentsSince(now.AddDate(0, 0, -7))), retroHow)
	x.retroTimer = x.h.Clock().AfterFunc(nextRetro(now).Sub(now), func() { x.h.Do(x.retroSoon) })
}

// retroPrompt is what the retro's turn is told.
func retroPrompt(week string, ms []moment) string {
	var b strings.Builder
	b.WriteString("Friday retro: look back on the user's week. Read activity, my_prs, links and sessions for what shipped (pull requests merged, plans finished), " +
		"what kept blocking them, and which sessions took longest.\n")
	var told []string
	for _, m := range ms {
		if m.Kind == momentAgentTold || m.Kind == momentMerged {
			told = append(told, fmt.Sprintf("- %s %s: %s", m.At.Format("Mon 15:04"), m.Kind, m.Text))
		}
	}
	if len(told) > 0 {
		b.WriteString("This week's merges and what agents told you:\n" + strings.Join(told, "\n") + "\n")
	}
	fmt.Fprintf(&b, "Reply in two or three short sentences: how many things shipped and the notable ones, the recurring blocker if there was one, what took longest. "+
		"Then keep it with remember, named retro-%s, so later conversations can refer to it.", week)
	return b.String()
}
