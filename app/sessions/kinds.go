//oriel:kind work

package sessions

import (
	"context"
	"fmt"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/kit/sessionkit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host/hostapi"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/services"
)

// registryKinds is the session host's KindSource: the kinds registered with the app, a plugin's as well as the
// built-ins.
type registryKinds struct{ r registry.Registry }

func (k registryKinds) Kind(kind core.Kind) (core.KindSpec, bool) {
	sk, ok := registry.KindOf(k.r, kind)
	if !ok {
		return core.KindSpec{}, false
	}
	return sk.Spec(), true
}

// registryProviders are the agent providers registered with the app, by Order.
func registryProviders(r registry.Contributions) []agent.Provider {
	var out []agent.Provider
	for _, p := range services.AgentProviders(r) {
		out = append(out, p.Provider)
	}
	return out
}

// contributeKinds registers the work and direct kinds and the Sessions and host services, and gives the host the
// registry's kinds and agent providers.
func (x *Sessions) contributeKinds(h plugin.Host) {
	x.Add(h.Contribute(registry.KindEntry{SessionKind: registry.Kind{KindSpec: hostapi.WorkKind, StepsFunc: workSteps(h)}}))
	x.Add(h.Contribute(registry.KindEntry{SessionKind: registry.Kind{KindSpec: hostapi.DirectKind}}))
	// A work session's plan, before it ships.
	x.Add(h.Contribute(registry.ShipGate{Name: "plan", Title: "Plan approved", Order: 10, Check: func(id string) registry.Gate {
		se, ok := sessionSnapshot(h, core.SessionID(id))
		switch {
		case !ok:
			return registry.Gate{}
		case se.Planning():
			return registry.Gate{State: registry.GatePending, Note: "planning"}
		case se.StartWork && se.Started:
			return registry.Gate{State: registry.GatePass}
		case se.Ticket != "":
			return registry.Gate{State: registry.GatePass, Note: se.Ticket}
		case unplanned(se):
			return registry.Gate{State: registry.GateSkipped, Note: "unplanned"}
		}
		return registry.Gate{}
	}}))
	x.Add(h.Contribute(registry.Service{Name: registry.SessionsService, Impl: sessionsService{x}}))
}

// connect gives the session host the app's side: its tools and answers, the registry's kinds and providers.
func (x *Sessions) connect(h plugin.Host) {
	wire, err := sessionkit.HostWiring(h)
	if err != nil {
		return
	}
	calls, _ := sessionkit.SessionCalls(h)
	wire.Connect(hostapi.Connection{
		App: hostapi.App{
			Tools: func(r hostapi.ToolsReq) []agent.Tool { return x.agentTools(h, r) },
			CallTool: func(ctx context.Context, call hostapi.ToolCall) (string, error) {
				return x.callTool(ctx, h, calls, call)
			},
			Decide:       func(ctx context.Context, d hostapi.Decide) hostapi.Verdict { return x.decide(ctx, h, d) },
			GatewayTools: func() []hostapi.GatewayTool { return gatewayTools(h) },
		},
		Kinds:     registryKinds{h},
		Providers: func() []agent.Provider { return registryProviders(h) },
	})
	x.Add(registry.DisposeFunc(func() { wire.Connect(hostapi.Connection{}) }))
}

// sessionsService is the registry's Sessions service.
type sessionsService struct{ x *Sessions }

func (s sessionsService) Front() (core.SessionState, bool) {
	return sessionSnapshot(s.x.h, s.x.h.State().Focus)
}

func (s sessionsService) Get(id core.SessionID) (core.SessionState, bool) {
	return sessionSnapshot(s.x.h, id)
}

func (s sessionsService) FromArgs(a registry.Args) (core.SessionState, error) {
	return registry.SessionFromArgs(a, s.x.h.State().Focus, s.Get)
}

func (s sessionsService) Start(ctx registry.Ctx, a registry.Args) (core.SessionID, error) {
	return s.x.start(ctx, a)
}

// unplanned says se is work started with no plan or ticket.
func unplanned(se core.SessionState) bool {
	d, _ := core.DataOf[core.WorkData](se)
	return d.Unplanned
}

func sessionSnapshot(h plugin.Host, id core.SessionID) (core.SessionState, bool) {
	if id == "" {
		return core.SessionState{}, false
	}
	se, ok := h.Session(id)
	if !ok {
		return core.SessionState{}, false
	}
	return se.Snapshot(), true
}

// workSteps are a work session's lifecycle: Build, until it has a PR; Ship, while one is open; Merged, once they all
// are.
func workSteps(h plugin.Host) func(se core.SessionState) []registry.Step {
	return func(se core.SessionState) []registry.Step {
		raised, merged := 0, 0
		if ships, ok := services.ShipsOf(h); ok {
			for _, p := range ships.For(se) {
				if p.PR != nil {
					raised++
					if p.PR.Merged {
						merged++
					}
				}
			}
		}
		build := registry.Step{Label: "Build", Command: "diff.open", State: registry.StepCurrent, Help: stripStepsHelp}
		ship := registry.Step{Label: "Ship", Command: "ship.open", State: registry.StepAhead, Help: stripStepsHelp}
		done := registry.Step{Label: "Merged", Command: "ship.open", State: registry.StepAhead, Help: stripStepsHelp}
		switch {
		case raised > 0 && merged == raised:
			build.State, ship.State, done.State = registry.StepDone, registry.StepDone, registry.StepCurrent
		case raised > 0:
			build.State, ship.State = registry.StepDone, registry.StepCurrent
			if raised > 1 {
				ship.Count = fmt.Sprintf("%d/%d merged", merged, raised)
			}
		}
		return []registry.Step{build, ship, done}
	}
}
