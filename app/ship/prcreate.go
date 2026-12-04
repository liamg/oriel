package ship

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// prCreateTool is the pr_create agent tool: the agent of a session that ships raises a project's pull request as Push +
// raise does, through ShipRaise. A sandbox's agent has it through its gateway instead (prCreateGatewayTool).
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
	return x.prCreate(ctx, core.SessionID(id), a.String("project"), a)
}

// prCreateGatewayTool is pr_create for a sandbox's agent, through its gateway: asked like the gateway's own.
func (x *Ship) prCreateGatewayTool() registry.GatewayTool {
	return registry.GatewayTool{Name: "pr_create", Source: "ship",
		Desc: "Push the branch and raise its pull request, or update the open one, as the Pull request page's Push + raise does; " +
			"answers with its URL. title and body default to the saved PR draft (mcp__oriel__pr_draft); draft: true raises it as a draft.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"title":{"type":"string"},"body":{"type":"string"},"draft":{"type":"boolean"},` +
			`"project":{"type":"string","description":"The project, in a workspace with more than one"}},"required":[]}`),
		Run: func(ctx context.Context, call registry.GatewayCall) (string, error) {
			var a registry.Args
			if len(call.Args) > 0 {
				if err := json.Unmarshal(call.Args, &a); err != nil {
					return "", fmt.Errorf("the tool's arguments: %w", err)
				}
			}
			return x.prCreate(ctx, core.SessionID(call.Session), call.Project, a)
		}}
}

// prCreate pushes a session's project and raises its PR, or updates the open one, and says where it is.
func (x *Ship) prCreate(ctx context.Context, id core.SessionID, project string, a registry.Args) (string, error) {
	se, p, err := x.project(registry.Args{"id": string(id), "project": project})
	if err != nil {
		return "", err
	}
	if project == "" && len(se.Projects) > 1 {
		return "", errors.New("say which project")
	}
	if !registry.Can(x.h, se.Kind, core.Ships) {
		return "", fmt.Errorf("a %s session doesn't raise pull requests", se.Kind)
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
		return "", lerr
	}
	if err != nil {
		return "", err
	}
	select {
	case o := <-done:
		if o.err != nil && o.pr.URL != "" {
			return "", fmt.Errorf("raised %s, but: %w", o.pr.URL, o.err)
		}
		if o.err != nil {
			return "", o.err
		}
		return "Raised " + cmp.Or(o.pr.URL, o.pr.Title), nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
