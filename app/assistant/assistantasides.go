package assistant

import (
	_ "embed"
	"math/rand/v2"
	"regexp"
	"strings"
	"time"

	"github.com/liamg/oriel/agent/prompts"
	"github.com/liamg/oriel/app/kit"
)

// Bleak asides: now and then Ori tucks a grim, true fact about the world into an ordinary reply and moves straight on.
// Code decides which turns may have one, about one in asideOdds and never two within asideGap, and notes it in the
// turn's stamp; the agent never decides by itself.

const (
	asidesPromptID = "assistant.asides"
	asideNote      = "aside: allowed"
	asideOdds      = 15
	asideGap       = time.Hour
)

//go:embed asides.md
var asidesPrompt string

// frustrated is a turn that sounds fed up: no aside then.
var frustrated = regexp.MustCompile(`(?i)\b(ugh|argh|wtf|ffs|damn|broken again|annoying|still (broken|failing|not))\b|!!|\?\?`)

type asides struct {
	last time.Time
	roll func(n int) int // a number below n
}

func (x *Assistant) asidesDef() (prompts.Def, error) {
	return prompts.Prepare(prompts.Def{ID: asidesPromptID, Group: "Assistant", Label: "Assistant asides",
		Help:    "What Ori may say in its bleak asides, and how: added to its prompt while assistant.personality is on.",
		Default: strings.TrimSpace(asidesPrompt)}, kit.Prompts(x.h)...)
}

// asideAllowed rolls for an aside on a turn the user typed: personality on, none within asideGap, and the turn
// doesn't sound fed up.
func (x *Assistant) asideAllowed(text string, voice bool) bool {
	now := x.h.Clock().Now()
	if voice || !x.bool("assistant.personality") || !x.bool("assistant.asides") || now.Sub(x.asides.last) < asideGap || frustrated.MatchString(text) {
		return false
	}
	roll := x.asides.roll
	if roll == nil {
		roll = rand.IntN
	}
	if roll(asideOdds) != 0 {
		return false
	}
	x.asides.last = now
	return true
}
