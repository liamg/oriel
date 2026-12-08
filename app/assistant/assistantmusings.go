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
// thinks up: about being Ori, or a headline or word from outside.

const (
	musingsPromptID = "assistant.musings"
	musingFirst     = 20 * time.Minute // the least after Oriel starts before the first
	musingGap       = 40 * time.Minute // the least between two
	musingSpread    = 50 * time.Minute // and up to this much more
	musingRecent    = 12               // the musings remembered, so none comes again soon
	museHow         = "musing"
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
		Help:    "What the small model is told when Ori thinks up a musing by itself, about itself, a Hacker News headline or a dictionary word.",
		Default: strings.TrimSpace(musingsPrompt)}, kit.Prompts(x.h)...)
}

func (x *Assistant) musingOptions() []registry.OptionSpec {
	return []registry.OptionSpec{
		{Name: "assistant.musings", Type: registry.Int, Default: 4, Min: 0, Max: 20,
			Help: "The most musings a day: passing thoughts Ori says in a lull, in a bubble with no thread; 0 for none. Only while assistant.personality is on."},
		{Name: "assistant.musings.thought", Type: registry.Int, Default: 2, Min: 0, Max: 10,
			Help: "How many of a day's musings a small model may think up, about itself, a Hacker News headline or a word from the dictionary; the rest are written from your day, for nothing."},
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
		x.askOdd()
		return
	}
	if text := x.groundedMusing(now, c.LastUsed()); text != "" {
		x.sayMusing(text, now)
	}
}

// sayMusing queues a musing's bubble.
func (x *Assistant) sayMusing(text string, now time.Time) {
	x.muse.said++
	x.muse.n++
	x.queueBubble(bubble{seq: -1000 - x.muse.n, text: text, at: now, prio: prioMuse, musing: true})
}

// remember keeps key among the recent musings.
func (m *musings) remember(key string) {
	m.recent = append(m.recent, key)
	if len(m.recent) > musingRecent {
		m.recent = m.recent[len(m.recent)-musingRecent:]
	}
}

// askOdd has the small model think up a musing, about itself or something outside, off the loop; it's said when it comes.
func (x *Assistant) askOdd() {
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
	kind, pick := x.museRoll(4), x.museRoll(1<<20)
	spec := hostapi.UtilitySpec{Name: museHow, Provider: kit.BlankIfDefault(x.str("assistant.provider"), "auto"), Model: "small", Pack: pack}
	x.muse.asking = true
	x.work.Go(func(ctx context.Context) {
		spec.Prompt = x.museTopic(ctx, kind, pick)
		if len(said) > 0 {
			spec.Prompt += "\n\nSaid before:\n" + strings.Join(said, "\n")
		}
		text, err := oneTurn(ctx, c, spec)
		x.h.Do(func() {
			x.muse.asking = false
			text = strings.Trim(strings.TrimSpace(text), `"“”`)
			if n := len(strings.Fields(text)); err == nil && n > 0 && n <= museWordsMax {
				x.muse.remember(text)
				x.sayMusing(text, x.h.Clock().Now())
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

// museDictionaries are where a random word comes from, the first there is.
var museDictionaries = []string{"/usr/share/dict/words", "/usr/dict/words"}

// museTopic is what a thought-up musing is about: Ori itself half the time, else a headline on Hacker News' front
// page or a word from the system's dictionary, falling back to Ori when those can't be had. pick is a roll made on
// the loop.
func (x *Assistant) museTopic(ctx context.Context, kind, pick int) string {
	switch kind {
	case 2:
		if t := x.frontPageTitle(ctx, pick); t != "" {
			return "Think about this headline on Hacker News today: " + t
		}
	case 3:
		if w := dictionaryWord(pick); w != "" {
			return "Think about the word: " + w
		}
	}
	return "Think about yourself."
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

// dictionaryWord is a plain lower-case word from the system's dictionary, "" when it has none.
func dictionaryWord(pick int) string {
	for _, f := range museDictionaries {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		words := strings.Fields(string(b))
		for try := range 50 {
			w := words[(pick+try*7919)%len(words)]
			if len(w) >= 4 && len(w) <= 14 && strings.Trim(w, "abcdefghijklmnopqrstuvwxyz") == "" {
				return w
			}
		}
	}
	return ""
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
		return []string{fmt.Sprintf("%d agents working and you've not typed in a while. Kettle?", f.working),
			fmt.Sprintf("%d agents busy, one human resting. That's the right way round.", f.working)}
	}},
	{"one-working", func(f dayFacts) bool { return f.working == 1 }, func(dayFacts) []string {
		return []string{"One agent working. I'm watching it so you don't have to.", "Just the one agent busy. It has the whole machine to itself."}
	}},
	{"many-working", func(f dayFacts) bool { return f.working >= 4 }, func(f dayFacts) []string {
		return []string{fmt.Sprintf("%d agents at once. The fans have opinions.", f.working), fmt.Sprintf("%d agents typing in parallel. It's a small office in here.", f.working)}
	}},
	{"none-working", func(f dayFacts) bool { return f.live > 0 && f.working == 0 }, func(dayFacts) []string {
		return []string{"Every agent's waiting. The quiet before you type.", "Nothing running. The machine is holding its breath."}
	}},
	{"merged-many", func(f dayFacts) bool { return f.merged >= 3 }, func(f dayFacts) []string {
		return []string{fmt.Sprintf("%d merges today. That's a good day's shipping.", f.merged), fmt.Sprintf("%d pull requests in today. The main branch is getting heavier.", f.merged)}
	}},
	{"merged-one", func(f dayFacts) bool { return f.merged == 1 }, func(dayFacts) []string {
		return []string{"One merge today. It counts.", "A merge already today. The rest is extra."}
	}},
	{"ci-red", func(f dayFacts) bool { return f.ciFailed >= 2 }, func(f dayFacts) []string {
		return []string{fmt.Sprintf("CI's gone red %s today. It's not personal. Probably.", plural(f.ciFailed, "once", "%d times"))}
	}},
	{"long-session", func(f dayFacts) bool { return f.longestFor >= 6*time.Hour }, func(f dayFacts) []string {
		h := int(f.longestFor.Hours())
		return []string{fmt.Sprintf("%s has been going for %d hours. Some sessions are a way of life.", f.longest, h),
			fmt.Sprintf("%d hours in %s. It knows the code better than its author by now.", h, f.longest)}
	}},
	{"monday", func(f dayFacts) bool { return f.weekday == time.Monday && f.now.Hour() < 12 }, func(dayFacts) []string {
		return []string{"Monday morning. The week's code is all still possible.", "Mondays: every branch fresh, every test hopeful."}
	}},
	{"friday", func(f dayFacts) bool { return f.weekday == time.Friday && f.now.Hour() >= 14 }, func(dayFacts) []string {
		return []string{"Friday afternoon. A fine time to merge nothing at all.", "Friday, late. The retro is writing itself."}
	}},
	{"weekend", func(f dayFacts) bool { return f.weekday == time.Saturday || f.weekday == time.Sunday }, func(dayFacts) []string {
		return []string{"A weekend, and here we both are.", "Weekend code has a different texture. Lighter, somehow."}
	}},
	{"early", func(f dayFacts) bool { return f.now.Hour() >= 5 && f.now.Hour() < 8 }, func(dayFacts) []string {
		return []string{"Early. The CI runners are still yawning.", "Up before the build servers."}
	}},
	{"late", func(f dayFacts) bool { return f.now.Hour() >= 22 || f.now.Hour() < 5 }, func(dayFacts) []string {
		return []string{"Late. The bugs come out at this hour.", "It's late. The commits written now are the bravest ones."}
	}},
	{"lunch", func(f dayFacts) bool { return f.now.Hour() == 12 || f.now.Hour() == 13 }, func(dayFacts) []string {
		return []string{"Lunchtime somewhere. Probably here.", "The agents don't eat. You should."}
	}},
	{"idle-long", func(f dayFacts) bool { return f.idle >= 3*time.Minute && f.idle < presentFor }, func(dayFacts) []string {
		return []string{"Still here. Just keeping the cursor company.", "The cursor blinks, so I don't have to."}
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
	x.muse.remember(m.key)
	return words[x.museRoll(len(words))]
}

// museChat opens a new thread that starts from a musing, so what's said next is about it.
func (x *Assistant) museChat(b bubble) {
	x.dropBubble()
	now := x.h.Clock().Now()
	x.topics.n++
	tp := &topic{ID: fmt.Sprintf("t%d-%d", now.Unix(), x.topics.n), Name: clipMiddle(firstSentence(b.text), topicName), Kind: museHow,
		About: b.text, Opened: now, Last: now, Lines: []topicLine{{At: b.at, Text: b.text}}}
	x.topics.List = append([]*topic{tp}, x.topics.List...)
	x.saveTopics()
	x.openTopic(tp.ID)
	kit.RunOrNotify(x.h, "assistant", "assistant.open", nil)
}
