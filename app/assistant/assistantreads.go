package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/conversation"
	"github.com/liamg/oriel/gitx"
	"github.com/liamg/oriel/internal/clock"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
)

// Reads: now and then, while the user's around but nothing's going on, Ori looks for something recent they may not
// have seen: news about the orgs their repos belong to, their company, its competitors, what their notes say they
// care about. Every link Ori and the user raise is kept in StateDir/ori/seen.json with a few words of where it came
// up, so seen_link answers whether one's been raised without any list in Ori's prompt.

const (
	readsAfter   = 30 * time.Minute // since anything happened before a read
	maxSeenLinks = 2000
	seenKeep     = 180 * 24 * time.Hour
	seenExcerpt  = 400
)

// genericMail are mail domains that say nothing about who someone works for.
var genericMail = []string{"gmail.com", "googlemail.com", "outlook.com", "hotmail.com", "live.com", "icloud.com", "me.com",
	"yahoo.com", "proton.me", "protonmail.com", "fastmail.com", "hey.com", "users.noreply.github.com"}

var linkIn = regexp.MustCompile(`https?://[^\s<>()\[\]"'` + "`" + `]+`)

type seenLink struct {
	URL   string    `json:"url"`
	First time.Time `json:"first"`
	Last  time.Time `json:"last"`
	Said  []string  `json:"said"` // where it came up: who said what, clipped
}

// seenLinks is the store, on the loop.
type seenLinks struct {
	Links  map[string]*seenLink `json:"links"`
	upTo   int                  // the last conversation entry read for links
	loaded bool
	timer  clock.Timer
	last   time.Time // when a read last ran
}

func (x *Assistant) readOptions() []registry.OptionSpec {
	return []registry.OptionSpec{
		{Name: "assistant.reads", Type: registry.Bool, Default: true,
			Help: "Let Ori look, now and then, for recent articles about the orgs and company you work for, their competitors and what you've told it you care about, and raise one worth your time. Needs assistant.web and assistant.remarks."},
		{Name: "assistant.reads.every", Type: registry.Int, Default: 4, Min: 1, Max: 72,
			Help: "The least hours between two of Ori's reads."},
		{Name: "assistant.brief", Type: registry.Bool, Default: true,
			Help: "Let Ori give a morning brief the first time you're back after 05:00, away six hours or more: how things stand and what came in. Needs assistant.remarks."},
		{Name: "assistant.catchup", Type: registry.Bool, Default: true,
			Help: "Offer a catch-up chip on a session's strip when you come back to it after 30 minutes or more, with 3 or more turns since."},
		{Name: "assistant.prep", Type: registry.Bool, Default: true,
			Help: "Let Ori prepare a read of each review asked of you: what it changes, why, where to look first. At most 5 a day. Needs assistant.remarks."},
		{Name: "assistant.reviews.nudge", Type: registry.Int, Default: 60, Min: 0, Max: 1440,
			Help: "Minutes with no review from you, while reviews wait on you, before Ori names the one to do first and how many wait; 0 never. Needs assistant.remarks."},
		{Name: "assistant.retro", Type: registry.Bool, Default: true,
			Help: "Let Ori look back on your week on Fridays from 12:00: what shipped, what kept blocking you, what took longest, kept as a note. Needs assistant.remarks."},
		{Name: "assistant.asides", Type: registry.Bool, Default: true,
			Help: "Let Ori tuck a grim, true fact about the world into an ordinary reply, about one turn in fifteen. Only while assistant.personality is on."},
	}
}

func (x *Assistant) seenFile() string {
	if x.StateDir == "" {
		return ""
	}
	return filepath.Join(x.StateDir, "ori", "seen.json")
}

func (x *Assistant) loadSeen() {
	s := &x.linksSeen
	if s.loaded {
		return
	}
	s.loaded = true
	if f := x.seenFile(); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			_ = json.Unmarshal(b, s)
		}
	}
	if s.Links == nil {
		s.Links = map[string]*seenLink{}
	}
}

// normLink is a link as the store keys it: no fragment, no tracking parameters, no trailing slash.
func normLink(raw string) string {
	raw = strings.TrimRight(raw, ".,;:!?*_")
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	u.Fragment = ""
	u.Host = strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	q := u.Query()
	for k := range q {
		if strings.HasPrefix(k, "utm_") || k == "ref" || k == "fbclid" || k == "gclid" {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	u.Scheme = "https"
	return strings.TrimSuffix(u.String(), "/")
}

// noteLinks keeps the links in what's been said since last time, each with a few words of where it came up.
func (x *Assistant) noteLinks(log []conversation.Entry) {
	x.loadSeen()
	s := &x.linksSeen
	changed := false
	for _, e := range log {
		if e.Seq <= s.upTo {
			continue
		}
		s.upTo = e.Seq
		if e.Kind != conversation.KindUser && e.Kind != conversation.KindReply {
			continue
		}
		who := "you said"
		if e.Kind == conversation.KindUser {
			who = "the user said"
		}
		text := e.Text
		for _, it := range e.Items {
			text += " " + it.URL
		}
		for _, raw := range linkIn.FindAllString(text, -1) {
			k := normLink(raw)
			l := s.Links[k]
			if l == nil {
				l = &seenLink{URL: k, First: e.At}
				s.Links[k] = l
			}
			l.Last = e.At
			l.Said = append(l.Said, fmt.Sprintf("%s, %s: %s", e.At.Format("2 Jan 15:04"), who, clipLine(e.Text, seenExcerpt)))
			if len(l.Said) > 4 {
				l.Said = l.Said[len(l.Said)-4:]
			}
			changed = true
		}
	}
	if changed {
		x.saveSeen()
	}
}

func (x *Assistant) saveSeen() {
	s := &x.linksSeen
	now := x.h.Clock().Now()
	for k, l := range s.Links {
		if now.Sub(l.Last) > seenKeep {
			delete(s.Links, k)
		}
	}
	if over := len(s.Links) - maxSeenLinks; over > 0 {
		ls := make([]*seenLink, 0, len(s.Links))
		for _, l := range s.Links {
			ls = append(ls, l)
		}
		slices.SortFunc(ls, func(a, b *seenLink) int { return a.Last.Compare(b.Last) })
		for _, l := range ls[:over] {
			delete(s.Links, l.URL)
		}
	}
	if f := x.seenFile(); f != "" {
		if b, err := json.Marshal(s); err == nil {
			x.places.Write(f, b)
		}
	}
}

func (x *Assistant) readTools() []registry.AgentTool {
	return []registry.AgentTool{{Name: "seen_link", ReadOnly: true, Reads: "links seen", Params: map[string]string{"url": "string"}, Run: x.toolSeenLink,
		Desc: "Whether a link has come up between you and the user before, in any conversation or remark: when, and what was said around it. Check every link before you raise it unasked, and never raise one already seen; use it too when the user asks whether you discussed something."}}
}

func (x *Assistant) toolSeenLink(ctx registry.Ctx, p registry.Args) (any, error) {
	k := normLink(p.Trimmed("url"))
	var out any = map[string]any{"seen": false}
	err := kit.OnLoop(ctx, x.h, func() {
		x.loadSeen()
		if l := x.linksSeen.Links[k]; l != nil {
			out = map[string]any{"seen": true, "url": l.URL, "first": l.First.Format(time.RFC3339), "last": l.Last.Format(time.RFC3339), "said": l.Said}
		}
	})
	return out, err
}

// interests are what a read looks for, worked out in code: the orgs the user's repos belong to, and their company
// from their git email's domain.
type interests struct {
	Orgs    []string
	Company string
}

func (x *Assistant) interestsOf(ctx context.Context) interests {
	var in interests
	var dir string
	for _, r := range x.repos(ctx) {
		if dir == "" {
			dir = r.Path
		}
		if org := remoteOrg(r.Remote); org != "" && !slices.Contains(in.Orgs, org) {
			in.Orgs = append(in.Orgs, org)
		}
	}
	if dir != "" {
		if mail, err := (gitx.Repo{Dir: dir}).Run(ctx, "config", "user.email"); err == nil {
			_, domain, _ := strings.Cut(strings.TrimSpace(mail), "@")
			domain = strings.ToLower(domain)
			if domain != "" && !slices.ContainsFunc(genericMail, func(g string) bool { return domain == g || strings.HasSuffix(domain, "."+g) }) {
				in.Company = domain
			}
		}
	}
	return in
}

// remoteOrg is the owner in a remote's URL: acme in git@github.com:acme/api.git.
func remoteOrg(remote string) string {
	remote = strings.TrimSuffix(strings.TrimSpace(remote), ".git")
	if remote == "" {
		return ""
	}
	if i := strings.Index(remote, "://"); i >= 0 {
		remote = remote[i+3:]
		if _, rest, ok := strings.Cut(remote, "/"); ok {
			remote = rest
		}
	} else if _, rest, ok := strings.Cut(remote, ":"); ok {
		remote = rest
	}
	parts := strings.Split(strings.Trim(remote, "/"), "/")
	if len(parts) < 2 {
		return ""
	}
	return parts[0]
}

// reading says whether Ori may read by itself now.
func (x *Assistant) reading() bool {
	return x.remarking() && x.bool("assistant.reads") && x.bool("assistant.web")
}

// readSoon runs a read when one's due: reads are on, readsEvery has passed since the last, nothing has happened for
// readsAfter, and nothing holds remarks. Otherwise it wakes when one may be.
func (x *Assistant) readSoon() {
	s := &x.linksSeen
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	if !x.reading() {
		return
	}
	now := x.h.Clock().Now()
	every := time.Duration(max(1, x.optInt("assistant.reads.every"))) * time.Hour
	due := s.last.Add(every)
	if quiet := x.lastMomentAt().Add(readsAfter); quiet.After(due) {
		due = quiet
	}
	if r := x.remarks.last.Add(x.remarkGap()); r.After(due) {
		due = r
	}
	if now.Before(due) {
		s.timer = x.h.Clock().AfterFunc(due.Sub(now), func() { x.h.Do(x.readSoon) })
		return
	}
	if x.conv.Busy() || len(x.conv.Waiting()) > 0 || !x.buddy.focused || !x.quietUntil().IsZero() || len(x.remarks.queue) > 0 {
		s.timer = x.h.Clock().AfterFunc(readsAfter, func() { x.h.Do(x.readSoon) })
		return
	}
	s.last, x.remarks.last = now, now
	plugin.Go(x.h, "Ori's read", func() {
		in := x.interestsOf(x.work.Ctx())
		x.h.Do(func() {
			x.topics.prompted = x.readTopic()
			x.conv.Prompt(readPrompt(in), readHow)
			x.readSoon()
		})
	})
}

const readHow = "read"

// lastMomentAt is when the latest moment came.
func (x *Assistant) lastMomentAt() time.Time {
	x.mu.Lock()
	defer x.mu.Unlock()
	if n := len(x.watcher.moments); n > 0 {
		return x.watcher.moments[n-1].At
	}
	return time.Time{}
}

// readPrompt is what a read turn is told.
func readPrompt(in interests) string {
	var b strings.Builder
	b.WriteString("Nothing's happening, so look for something recent the user may want to know and hasn't seen. What they work on:\n")
	if len(in.Orgs) > 0 {
		fmt.Fprintf(&b, "- their repos belong to: %s\n", strings.Join(in.Orgs, ", "))
	}
	if in.Company != "" {
		fmt.Fprintf(&b, "- their git email is at %s, likely their company\n", in.Company)
	}
	b.WriteString("- and whatever your notes say they care about (recall), competitors included\n" +
		"Search the web for news, releases, incidents or articles from the last week or so about these (Hacker News' front page is one place to look). " +
		"Call seen_link on each candidate first and drop any already seen. Raise at most one, the most notable and closest to their work: " +
		"one or two sentences saying what it is and why it matters to them, with its link. If nothing is worth their time, or you can't search the web, reply with skip.")
	return b.String()
}
