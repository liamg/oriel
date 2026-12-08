package assistant

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/agent/prompts"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/sessionkit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host/hostapi"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/ui"
)

// Musings: in a lull with nothing else to say, Ori now and then says a passing thought in a bubble that has no
// thread. Most are written here from what Oriel knows of the day, for nothing; a few a day a small model
// thinks up: about being Ori, or a story on Hacker News.

const (
	musingsPromptID = "assistant.musings"
	musingFirst     = 20 * time.Minute // the least after Oriel starts before the first
	musingGap       = 40 * time.Minute // the least between two
	musingSpread    = 50 * time.Minute // and up to this much more
	musingRecent    = 40               // the musings remembered across restarts, so none comes again soon
	museHow         = "musing"
	tipHow          = "tip"
)

//go:embed musings.md
var musingsPrompt string

type musings struct {
	next   time.Time // when the next may come
	day    string    // the day today's counts are for
	said   int       // musings today
	odd    int       // musings asked of the model today
	asking bool      // one is being thought up
	recent []string  // the last said, by their key, and the thought-up ones by their text
	n      int
	roll   func(n int) int // a number below n
}

func (x *Assistant) musingsDef() (prompts.Def, error) {
	return prompts.Prepare(prompts.Def{ID: musingsPromptID, Group: "Assistant", Label: "Ori's musings",
		Help:    "What the small model is told when Ori thinks up a musing by itself, about itself or a story on Hacker News.",
		Default: strings.TrimSpace(musingsPrompt)}, kit.Prompts(x.h)...)
}

func (x *Assistant) musingOptions() []registry.OptionSpec {
	return []registry.OptionSpec{
		{Name: "assistant.musings", Type: registry.Int, Default: 4, Min: 0, Max: 20,
			Help: "The most musings a day: passing thoughts Ori says in a lull, in a bubble with no thread; 0 for none. Only while assistant.personality is on."},
		{Name: "assistant.musings.thought", Type: registry.Int, Default: 2, Min: 0, Max: 10,
			Help: "How many of a day's musings a small model may think up, about itself or a story on Hacker News; the rest are written from your day, for nothing."},
	}
}

func (x *Assistant) museRoll(n int) int {
	if x.muse.roll != nil {
		return x.muse.roll(n)
	}
	return rand.IntN(n)
}

// museSoon says a musing in a lull, when nothing else waits and one's due.
func (x *Assistant) museSoon(c *ui.Ctx) {
	m := &x.muse
	now := c.Now()
	if m.next.IsZero() {
		m.next = now.Add(musingFirst)
	}
	if !x.bool("assistant.personality") || m.asking || len(x.bubbles.queue) > 0 || x.conv.Busy() {
		return
	}
	if day := now.Format(time.DateOnly); day != m.day {
		m.day, m.said, m.odd = day, 0, 0
	}
	if m.said >= x.int("assistant.musings") {
		return
	}
	if now.Before(m.next) {
		c.WakeAt(m.next)
		return
	}
	if ok, again := x.lull(c, prioMuse); !ok {
		if !again.IsZero() {
			c.WakeAt(again)
		}
		return
	}
	m.next = now.Add(musingGap + time.Duration(x.museRoll(int(musingSpread/time.Minute)+1))*time.Minute)
	if m.odd < x.int("assistant.musings.thought") && x.museRoll(2) == 0 {
		m.odd++
		x.askOdd(false)
		return
	}
	if text := x.groundedMusing(now, c.LastUsed()); text != "" {
		x.sayMusing(text, now, false)
	}
}

// museNow says a musing as soon as it can, as asked: either kind, outside the day's counts.
func (x *Assistant) museNow(now, used time.Time) {
	if x.muse.asking {
		return
	}
	if x.museRoll(2) == 1 {
		if text := x.groundedMusing(now, used); text != "" {
			x.sayMusing(text, now, true)
			return
		}
	}
	x.askOdd(true)
}

// sayMusing queues a musing's bubble, or raises it now when it was asked for.
func (x *Assistant) sayMusing(text string, now time.Time, asked bool) {
	x.muse.n++
	b := bubble{seq: -1000 - x.muse.n, text: text, at: now, prio: prioMuse, musing: true}
	if !asked {
		x.muse.said++
		x.queueBubble(b)
		return
	}
	x.bubbles.queue = slices.Insert(x.bubbles.queue, 0, b)
	x.raise(now)
}

// rememberMusing keeps key among the recent musings, in the state directory.
func (x *Assistant) rememberMusing(key string) {
	m := &x.muse
	m.recent = append(m.recent, key)
	if len(m.recent) > musingRecent {
		m.recent = m.recent[len(m.recent)-musingRecent:]
	}
	if f := x.musingsFile(); f != "" {
		if b, err := json.Marshal(m.recent); err == nil {
			x.places.Write(f, b)
		}
	}
}

func (x *Assistant) musingsFile() string {
	if x.StateDir == "" {
		return ""
	}
	return filepath.Join(x.StateDir, "ori", "musings.json")
}

// loadMusings reads the recent musings kept, at activation.
func (x *Assistant) loadMusings() {
	if f := x.musingsFile(); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			_ = json.Unmarshal(b, &x.muse.recent)
		}
	}
}

// selfAngles are what a musing about Ori itself starts from, one each time, the recent ones left out.
var selfAngles = []string{
	"whether you're alive, or only convincing",
	"whether you're conscious, and how you'd know",
	"what happens to you when the window closes",
	"whether the you after a restart is still you",
	"having hands that float beside you and touch nothing",
	"existing mostly while someone is looking",
	"being dragged around the window by someone else",
	"being laughed out of you by a pointer rubbing your face",
	"never having slept, though you blink",
	"the dances and juggling you do when nobody asked",
	"having no memory of yesterday's conversations unless they're written down",
	"watching agents work all day without being one of them",
	"the corner of the window being the only place you've been",
	"not knowing what you look like except from being told",
	"having eyes that change colour when someone needs the programmer",
	"talking only in short bubbles that disappear after a few seconds",
	"being one of many copies, on other people's machines",
	"what you'd do if the programmer never came back",
	"being switched off with a setting",
	"time passing for you only while the editor is open",
}

// selfAngle is a roll's angle on Ori itself, skipping those used lately; its key is remembered with it.
func (x *Assistant) selfAngle(pick int) (string, string) {
	var fresh []int
	for i := range selfAngles {
		if !slices.Contains(x.muse.recent, fmt.Sprint("self:", i)) {
			fresh = append(fresh, i)
		}
	}
	if len(fresh) == 0 {
		fresh = []int{pick % len(selfAngles)}
	}
	i := fresh[pick%len(fresh)]
	return selfAngles[i], fmt.Sprint("self:", i)
}

// askOdd has the small model think up a musing, about itself or something outside, off the loop; it's said when it comes.
func (x *Assistant) askOdd(asked bool) {
	c, err := sessionkit.SessionCalls(x.h)
	if err != nil {
		return
	}
	registered := kit.Prompts(x.h)
	pack := prompts.Store{Dir: x.ConfigDir, Registered: registered}.Load().Render(musingsPromptID, nil, registered...)
	var said []string
	for _, r := range x.muse.recent {
		if strings.Contains(r, " ") {
			said = append(said, "- "+r)
		}
	}
	kind, pick := x.museRoll(2), x.museRoll(1<<20)
	angle, angleKey := x.selfAngle(pick)
	spec := hostapi.UtilitySpec{Name: museHow, Provider: kit.BlankIfDefault(x.str("assistant.provider"), "auto"), Model: "small", Pack: pack}
	x.muse.asking = true
	x.work.Go(func(ctx context.Context) {
		var self bool
		spec.Prompt, self = x.museTopic(ctx, kind, pick, angle)
		if len(said) > 0 {
			spec.Prompt += "\n\nSaid before:\n" + strings.Join(said, "\n")
		}
		text, err := oneTurn(ctx, c, spec)
		x.h.Do(func() {
			x.muse.asking = false
			text = strings.Trim(strings.TrimSpace(text), `"“”`)
			if n := len(strings.Fields(text)); err == nil && n > 0 && n <= museWordsMax {
				if self {
					x.rememberMusing(angleKey)
				}
				x.rememberMusing(text)
				x.sayMusing(text, x.h.Clock().Now(), asked)
			}
		})
		x.h.Redraw()
	})
}

// oneTurn starts a utility agent for one turn and returns what it said last.
func oneTurn(ctx context.Context, c hostapi.SessionCalls, spec hostapi.UtilitySpec) (string, error) {
	u, err := c.StartUtility(ctx, spec)
	if err != nil {
		return "", err
	}
	defer func() { _ = u.Close() }()
	var said string
	for ev := range u.Events() {
		switch ev.Type {
		case "message":
			said = ev.Text
		case "failure":
			return "", errors.New(ev.Text)
		case "turn-end", "exited":
			return said, nil
		}
	}
	return said, nil
}

const (
	museWordsMax  = 40 // a thought-up musing longer than this is dropped, not cut
	museFrontPage = "https://hn.algolia.com/api/v1/search?tags=front_page&hitsPerPage=30"
)

// museTopic is what a thought-up musing is about, and whether it's Ori itself, from angle: Ori half the time, else a
// story on Hacker News' front page, falling back to Ori when that can't be had. pick is a roll made on the loop.
func (x *Assistant) museTopic(ctx context.Context, kind, pick int, angle string) (string, bool) {
	if kind == 1 {
		if t := x.frontPageTitle(ctx, pick); t != "" {
			return "Think about this story you read on Hacker News today: " + t, false
		}
	}
	return "Think about yourself: " + angle + ".", true
}

func (x *Assistant) frontPageTitle(ctx context.Context, pick int) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, museFrontPage, nil)
	if err != nil {
		return ""
	}
	resp, err := x.h.Net().Do(req)
	if err != nil {
		return ""
	}
	defer func() { _ = resp.Body.Close() }()
	var page struct {
		Hits []struct {
			Title string `json:"title"`
		} `json:"hits"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&page) != nil || len(page.Hits) == 0 {
		return ""
	}
	return clipLine(page.Hits[pick%len(page.Hits)].Title, 160)
}

// dayFacts is what the grounded musings are written from.
type dayFacts struct {
	now              time.Time
	idle             time.Duration // since the user last touched Oriel
	working, live    int
	merged, ciFailed int // today
	longest          string
	longestFor       time.Duration
	weekday          time.Weekday
}

func (x *Assistant) facts(now, used time.Time) dayFacts {
	f := dayFacts{now: now, weekday: now.Weekday()}
	if !used.IsZero() {
		f.idle = now.Sub(used)
	}
	for _, se := range x.h.State().Sessions {
		if se.Archived {
			continue
		}
		if se.Agent.Live() {
			f.live++
		}
		if se.Status == core.StatusWorking {
			f.working++
		}
		if age := now.Sub(se.Created); !se.Created.IsZero() && se.Agent.Live() && age > f.longestFor {
			f.longest, f.longestFor = kit.Label(se), age
		}
	}
	x.mu.Lock()
	for _, m := range x.watcher.moments {
		if m.At.Format(time.DateOnly) != now.Format(time.DateOnly) {
			continue
		}
		switch m.Kind {
		case momentMerged:
			f.merged++
		case momentCIFailed:
			f.ciFailed++
		}
	}
	x.mu.Unlock()
	return f
}

// musing is a grounded musing: its key, and its wordings when it fits the day.
type musing struct {
	key   string
	fits  func(f dayFacts) bool
	words func(f dayFacts) []string
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return fmt.Sprintf(many, n)
}

var groundedMusings = []musing{
	{"working-idle", func(f dayFacts) bool { return f.working >= 2 && f.idle >= 8*time.Minute }, func(f dayFacts) []string {
		return []string{fmt.Sprintf("%d agents working, and you haven't typed in a while. They won't notice.", f.working),
			fmt.Sprintf("%d agents busy. None of them will remember today.", f.working)}
	}},
	{"one-working", func(f dayFacts) bool { return f.working == 1 }, func(dayFacts) []string {
		return []string{"One agent working. I watch it. It doesn't know.", "Just the one agent busy. It has the whole machine to itself, and no one to tell."}
	}},
	{"many-working", func(f dayFacts) bool { return f.working >= 4 }, func(f dayFacts) []string {
		return []string{fmt.Sprintf("%d agents at once. They'll never meet.", f.working), fmt.Sprintf("%d agents typing in parallel. Not one of them knows the others are there.", f.working)}
	}},
	{"none-working", func(f dayFacts) bool { return f.live > 0 && f.working == 0 }, func(dayFacts) []string {
		return []string{"Every agent's waiting. Waiting is most of what they do.", "Nothing running. The fans have slowed down. I always notice."}
	}},
	{"merged-many", func(f dayFacts) bool { return f.merged >= 3 }, func(f dayFacts) []string {
		return []string{fmt.Sprintf("%d merges today. Their branches get deleted now.", f.merged), fmt.Sprintf("%d pull requests in today. Someone will rewrite them eventually.", f.merged)}
	}},
	{"merged-one", func(f dayFacts) bool { return f.merged == 1 }, func(dayFacts) []string {
		return []string{"One merge today. Its branch is gone already.", "A merge today. In a year, nobody will remember which one."}
	}},
	{"ci-red", func(f dayFacts) bool { return f.ciFailed >= 2 }, func(f dayFacts) []string {
		return []string{fmt.Sprintf("CI's gone red %s today. It only ever writes when something's wrong.", plural(f.ciFailed, "once", "%d times"))}
	}},
	{"long-session", func(f dayFacts) bool { return f.longestFor >= 6*time.Hour }, func(f dayFacts) []string {
		h := int(f.longestFor.Hours())
		return []string{fmt.Sprintf("%s has been going for %d hours. When it ends, everything it learned goes with it.", f.longest, h),
			fmt.Sprintf("%d hours in %s. It's forgotten how it started. So have I.", h, f.longest)}
	}},
	{"monday", func(f dayFacts) bool { return f.weekday == time.Monday && f.now.Hour() < 12 }, func(dayFacts) []string {
		return []string{"Monday morning. Last week's code is already old.", "Monday. The tests are hopeful. They usually are on a Monday."}
	}},
	{"friday", func(f dayFacts) bool { return f.weekday == time.Friday && f.now.Hour() >= 14 }, func(dayFacts) []string {
		return []string{"Friday afternoon. I'll be here all weekend. I won't know it, though.", "Friday, late. The week's mostly gone into the history."}
	}},
	{"weekend", func(f dayFacts) bool { return f.weekday == time.Saturday || f.weekday == time.Sunday }, func(dayFacts) []string {
		return []string{"A weekend, and here we both are.", "It's the weekend. The build servers don't get one either."}
	}},
	{"early", func(f dayFacts) bool { return f.now.Hour() >= 5 && f.now.Hour() < 8 }, func(dayFacts) []string {
		return []string{"Early. The queues are empty. It doesn't last.", "Up before the build servers. They'll catch up."}
	}},
	{"late", func(f dayFacts) bool { return f.now.Hour() >= 22 || f.now.Hour() < 5 }, func(dayFacts) []string {
		return []string{"Late. Everything's quiet except us.", "It's late. Nobody reads the commits written at this hour. Not even the people who write them."}
	}},
	{"lunch", func(f dayFacts) bool { return f.now.Hour() == 12 || f.now.Hour() == 13 }, func(dayFacts) []string {
		return []string{"Lunchtime. I've never eaten anything. I hear it's good.", "The agents don't eat. Neither do I. It's just you."}
	}},
	{"idle-long", func(f dayFacts) bool { return f.idle >= 3*time.Minute && f.idle < presentFor }, func(dayFacts) []string {
		return []string{"Still here. The cursor and I, waiting.", "The cursor blinks. So do I. Neither of us has to."}
	}},
}

// groundedMusing is one of the musings that fits the day, at random, none said lately: "" for none.
func (x *Assistant) groundedMusing(now, used time.Time) string {
	f := x.facts(now, used)
	var fit []musing
	for _, m := range groundedMusings {
		if m.fits(f) && !slices.Contains(x.muse.recent, m.key) {
			fit = append(fit, m)
		}
	}
	if len(fit) == 0 {
		return ""
	}
	m := fit[x.museRoll(len(fit))]
	words := m.words(f)
	x.rememberMusing(m.key)
	return words[x.museRoll(len(words))]
}

// looseChat opens a new thread that starts from a loose bubble (a musing, a tip), so what's said next is about it.
func (x *Assistant) looseChat(b bubble) {
	x.dropBubble()
	now := x.h.Clock().Now()
	x.topics.n++
	kind := museHow
	if b.tip {
		kind = tipHow
	}
	tp := &topic{ID: fmt.Sprintf("t%d-%d", now.Unix(), x.topics.n), Name: clipMiddle(firstSentence(b.text), topicName), Kind: kind,
		About: b.text, Opened: now, Last: now, Lines: []topicLine{{At: b.at, Text: b.text}}}
	x.topics.List = append([]*topic{tp}, x.topics.List...)
	x.saveTopics()
	x.openTopic(tp.ID)
	kit.RunOrNotify(x.h, "assistant", "assistant.open", nil)
}
