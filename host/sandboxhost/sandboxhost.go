// Package sandboxhost is the session host's side of sandboxes: the factory that launches a sandboxed agent
// with its egress proxy, gateway and session socket, the grants and rules a session's sandbox keeps, and the sweep of
// what sandboxes no session uses left behind.
package sandboxhost

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host/hostapi"
	"github.com/liamg/oriel/host/hostcore"
	"github.com/liamg/oriel/sandbox"
)

// Deps are what the sandboxes need of the session host they serve.
type Deps struct {
	Env            hostcore.Env
	State          hostcore.State
	RunAwaitingKey hostcore.RunAwaitingKey
	// Config is the sandbox settings the app last sent.
	Config func() sandbox.Config
	// Providers are the agent providers the host knows, whose installed MCP servers every sandbox's gateway carries.
	Providers func() []agent.Provider
	// Factory is the host's sandbox factory; nil when this machine can't run one.
	Factory hostapi.SandboxFactory
	// Live is session id's sandbox while its agent runs in one, else nil.
	Live func(id core.SessionID) hostapi.Sandbox
	// Running are the sandboxes agents run in now.
	Running func() []hostapi.Sandbox
	// Repos are the registered checkouts.
	Repos func() []core.Repo
	// AddRepo brings a repo into a session.
	AddRepo func(ctx context.Context, r hostapi.AddRepoReq) error
	// Note puts an item in a running session's transcript.
	Note func(id core.SessionID, it core.Item)
	// SetAgent changes a running session's agent state.
	SetAgent func(id core.SessionID, fn func(a *core.AgentState))
	// GatewayTools are the tools plugins add to each sandbox's gateway.
	GatewayTools func() []hostapi.GatewayTool
	// RestartWhenIdle restarts session id's agent, resumed, once its turn ends, if it still runs in sb.
	RestartWhenIdle func(id core.SessionID, sb hostapi.Sandbox, why string)
}

// Boxes are the host's sessions' sandboxes, and the sandbox settings the app last sent.
type Boxes struct {
	deps  Deps
	cfgMu sync.Mutex
	cfg   sandbox.Config
}

// New reads the sandbox settings the app last sent.
func New(deps Deps) (*Boxes, error) {
	x := &Boxes{deps: deps}
	return x, x.load()
}

// Deps are the deps the boxes were made with, for a factory to attach to.
func (x *Boxes) Deps() Deps { return x.deps }

// of is session id's sandbox while its agent runs in one.
func (x *Boxes) of(id core.SessionID) *Box {
	b, _ := x.deps.Live(id).(*Box)
	return b
}

// ProjectsChanged keeps session id's sandbox on its projects as they change: its manifest, which host git in the
// workspace and the agent's mounts are made from, is written again, and an agent running in a sandbox made from the
// old one restarts, resumed, once its turn ends.
func (x *Boxes) ProjectsChanged(id core.SessionID) error {
	se, err := x.deps.State.Session(id)
	if err != nil {
		return err
	}
	root := hostcore.AgentDir(se)
	if root == "" || !sandbox.Managed(root) {
		return nil
	}
	if err := sandbox.SaveManifest(root, ManifestOf(root, se)); err != nil {
		return err
	}
	if b := x.of(id); b != nil {
		b.RestartWhenIdle("a project joined the sandbox")
	}
	return nil
}

// Of is session id's sandbox while its agent runs in one of this package's, else nil.
func Of(sb hostapi.Sandbox) *Box {
	b, _ := sb.(*Box)
	return b
}

// Sweep removes what sandboxes no session uses left behind, now and then every interval, until ctx ends.
func (x *Boxes) Sweep(ctx context.Context, every time.Duration) {
	f := x.deps.Factory
	if f == nil {
		return
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		func() {
			defer x.deps.Env.Recover("SweepSandboxes", nil)
			for _, gone := range f.Sweep(ctx, x.attached, x.known) {
				x.deps.Env.Log.Info("sandbox sweep removed", "what", gone)
			}
		}()
		select {
		case <-ctx.Done():
			return
		case <-x.deps.Env.Closed:
			return
		case <-t.C:
		}
	}
}

// attached says whether a running agent's sandbox is root's.
func (x *Boxes) attached(root string) bool {
	root = filepath.Clean(root)
	return slices.ContainsFunc(x.deps.Running(), func(sb hostapi.Sandbox) bool {
		b, ok := sb.(*Box)
		return ok && filepath.Clean(b.root) == root
	})
}

// known says whether a session, archived or not, runs its agent in root.
func (x *Boxes) known(root string) bool {
	root = filepath.Clean(root)
	return slices.ContainsFunc(x.deps.State.Snapshot().Sessions, func(se core.SessionState) bool {
		d := hostcore.AgentDir(se)
		return d != "" && filepath.Clean(d) == root
	})
}
