package ship

import (
	"cmp"
	"errors"
	"fmt"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// prCreateTool is the pr_create agent tool: the agent of a session that ships raises a project's pull request as Push +
// raise does, through ShipRaise. A sandbox's agent has its gateway's instead.
func (x *Ship) prCreateTool() registry.AgentTool {
	return registry.AgentTool{Name: "pr_create", CoveredBy: []string{"oriel-gw"},
		Params: map[string]string{"project": "string?", "title": "string?", "body": "string?", "draft": "boolean?"}, Run: x.toolPRCreate,
		Desc: "Push a project's branch and raise its pull request, or update the open one, as the Pull request page's Push + raise does; " +
			"answers with its URL. title and body default to the saved PR draft (pr_draft); draft: true raises it as a draft. " +
			"project: which one, in a session with more than one."}
}

func (x *Ship) toolPRCreate(ctx registry.Ctx, a registry.Args) (any, error) {
	id := registry.SessionOf(ctx)
	if id == "" {
		return nil, errors.New("pr_create is a session's")
	}
	se, p, err := x.project(registry.Args{"id": id, "project": a.String("project")})
	if err != nil {
		return nil, err
	}
	if a.String("project") == "" && len(se.Projects) > 1 {
		return nil, errors.New("say which project")
	}
	if !registry.Can(x.h, se.Kind, core.Ships) {
		return nil, fmt.Errorf("a %s session doesn't raise pull requests", se.Kind)
	}
	x.readOne(se.ID, p, true)
	type outcome struct {
		pr  registry.PR
		err error
	}
	done := make(chan outcome, 1)
	args := registry.Args{"title": a.String("title"), "body": a.String("body"), "draft": a.Bool("draft")}
	if lerr := kit.OnLoop(ctx, x.h, func() {
		err = x.raiseThen(ctx, se, p, args, func(pr registry.PR, err error) { done <- outcome{pr, err} })
	}); lerr != nil {
		return nil, lerr
	}
	if err != nil {
		return nil, err
	}
	select {
	case o := <-done:
		if o.err != nil && o.pr.URL != "" {
			return nil, fmt.Errorf("raised %s, but: %w", o.pr.URL, o.err)
		}
		if o.err != nil {
			return nil, o.err
		}
		return "Raised " + cmp.Or(o.pr.URL, o.pr.Title), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
