package agentui

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/services"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// questionPrompt is the agent's question up in the middle of the window. A single question taking one answer has
// its options as the prompt's answers, their numbers picking them, and a field for an answer of your own; more
// questions, or one taking several, are picked under it and sent together.
func (x *Console) questionPrompt(c *ui.Ctx, key string, se core.SessionState, a core.Ask, p uireg.ItemPlace) {
	th := c.Theme()
	st := x.state(se.ID)
	prov := services.ProviderTitle(x.h, se.Agent.Provider)
	o := widget.PromptCardOpts{Kicker: kit.Label(se) + " · question", Title: prov + " asks", Why: askWhy(se, a), Tone: th.C(askTone(a.Kind)),
		Help: "agent/asks#question", Dismiss: p.Dismiss != nil, TakeFocus: p.TakeFocus}
	if p.Of > 0 {
		o.Count = fmt.Sprintf("%d of %d", p.N, p.Of)
	}
	single := len(a.Questions) == 1 && !a.Questions[0].Multi
	if single {
		q := a.Questions[0]
		o.Title, o.Where = q.Question, strings.ToLower(q.Header)
		o.Label = prov + " asks: " + q.Question
		for i, opt := range q.Options {
			po := widget.PromptOption{Label: opt}
			if i < 9 {
				po.Key = fmt.Sprint(i + 1)
			}
			o.Options = append(o.Options, po)
		}
		o.Foot = func(c *ui.Ctx) { x.ownAnswer(c, se, a, st) }
	} else {
		o.Options = []widget.PromptOption{{Label: "Send answers", Key: "s"}}
		o.Foot = func(c *ui.Ctx) { x.questions(c, se, a, st) }
	}
	o.Label = cmp.Or(o.Label, o.Title)
	o.Actions = []widget.CardAction{{Label: "Console", Key: "g"}}
	res := widget.PromptCard(c, key, o)
	answer := func(answers map[string]string) {
		x.run(context.Background(), "ask.answer", registry.Args{"id": string(se.ID), "ask": a.ID, "answers": answers})
	}
	switch {
	case res.Dismissed && p.Dismiss != nil:
		p.Dismiss()
	case res.Action == 0:
		if p.Dismiss != nil {
			p.Dismiss() // it steps aside for the console it takes you to, where it waits to be answered
		}
		x.run(context.Background(), "agent.console.open", registry.Args{"id": string(se.ID)})
	case res.Option >= 0 && single:
		answer(map[string]string{a.Questions[0].Question: a.Questions[0].Options[res.Option]})
	case res.Option >= 0:
		answer(x.answers(st, a))
	}
}

// terminalPrompt is a dialog on the agent's terminal, which only its terminal answers, up in the middle of the
// window: Go to terminal opens it there.
func (x *Console) terminalPrompt(c *ui.Ctx, key string, se core.SessionState, a core.Ask, p uireg.ItemPlace) {
	th := c.Theme()
	prov := services.ProviderTitle(x.h, se.Agent.Provider)
	o := widget.PromptCardOpts{Kicker: kit.Label(se) + " · terminal", Title: cmp.Or(a.Summary, prov+" waits on its terminal"),
		Where: prov + " waits on a dialog only its terminal answers", Why: askWhy(se, a), Tone: th.C(askTone(a.Kind)),
		Help: "agent/asks#terminal", Dismiss: p.Dismiss != nil, TakeFocus: p.TakeFocus,
		Options: []widget.PromptOption{{Label: "Go to terminal", Key: "t"}}}
	if p.Of > 0 {
		o.Count = fmt.Sprintf("%d of %d", p.N, p.Of)
	}
	res := widget.PromptCard(c, key, o)
	switch {
	case res.Dismissed && p.Dismiss != nil:
		p.Dismiss()
	case res.Option == 0:
		if p.Dismiss != nil {
			p.Dismiss() // it steps aside for the terminal, where it's answered
		}
		x.run(context.Background(), "agent.terminal.open", registry.Args{"id": string(se.ID)})
	}
}
