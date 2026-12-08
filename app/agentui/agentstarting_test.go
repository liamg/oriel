package agentui_test

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/agent/agenttest"
	"github.com/liamg/oriel/agent/hostexec"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render/headless"
	"github.com/liamg/oriel/sandbox"
)

const oneOff = "This happens once: later sessions reuse the image and start in seconds."

// holdExec starts the agent's process only once hold closes, having reported a slow step, as a sandbox
// building its image does.
type holdExec struct {
	agent.Exec
	hold chan struct{}
}

func (e holdExec) Start(ctx context.Context, _ *exec.Cmd) (agent.Process, error) {
	sandbox.Report(ctx, sandbox.Progress{Step: "Building the sandbox image", Note: oneOff})
	select {
	case <-e.hold:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return hostexec.Exec{}.Start(ctx, exec.Command("true"))
}

// Start runs session.start and the launcher closes with the session in front, though its agent is still
// starting. Meanwhile the request says it's queued for an agent that's starting, a card with a spinner says what
// the start is doing, for how long, and that it happens once, and the raw
// terminal says there's none yet. Once the agent is up it gets the request and the card goes.
func TestLauncherClosesWhileTheAgentStarts(t *testing.T) {
	hold := make(chan struct{})
	fake := agenttest.NewFake()
	r := startWork(t, holdExec{hold: hold}, fake)
	defer func() {
		select {
		case <-hold:
		default:
			close(hold)
		}
	}()
	st := r.UntilState("the session in front, starting", func(st core.State) bool {
		se, ok := st.Session(st.Focus)
		return ok && se.Snapshot().Agent.Starting != nil
	})
	id := st.Focus
	r.WaitText("Building the sandbox image…")
	r.WaitWrapped(oneOff)
	r.WaitText("QUEUED · AGENT STARTING")

	err := r.Do(func() error {
		return r.Host.Run(context.Background(), "agent.terminal.open", registry.Args{"id": string(id)})
	})
	if err == nil || !strings.Contains(err.Error(), "still starting") {
		t.Errorf("the raw terminal of a starting agent: %v", err)
	}

	close(hold)
	a := fake.WaitStarted(t)
	if in := a.WaitSent(t); !strings.Contains(in.Text, "Fix stale search results") {
		t.Errorf("the agent's first input: %q", in.Text)
	}
	r.WaitGone("Building the sandbox image…")
}

// startWork starts a Work session from the launcher on the fake, with its agent's process started through ex, and
// waits for the launcher to close.
func startWork(t *testing.T, ex agent.Exec, fake *agenttest.Fake) *apptest.Window {
	t.Helper()
	fake.Launch = true
	lw := rig.NewHostWith(t, host.Options{Exec: ex}, fake)
	lw.Fake = fake
	if _, err := lw.W.AddRepoPath(context.Background(), lw.Repo); err != nil {
		t.Fatal(err)
	}
	r := apptest.NewWindow(t, apptest.WindowOpts{State: t.TempDir(), Config: apptest.Connect(lw.W)})
	r.UntilState("the machine", func(st core.State) bool { return !st.Machine.Sampled.IsZero() })
	r.WaitFrame("New Session available", func(s string) bool { return strings.Contains(s, "New Session") && !strings.Contains(s, "SOON") })
	if err := r.Do(func() error {
		return r.Host.Options().Set("sandbox.default", registry.LayerUser, registry.At{}, "host")
	}); err != nil {
		t.Fatal(err)
	}

	r.TypeKeys("<D-n>")
	r.WaitText("NEW SESSION")
	r.ClickTop("Work")
	r.Latest("Work picked", func(f headless.Frame) bool { return strings.Contains(f.Text(), "Start Work") })
	r.ClickTop("What should the agent do? A ticket ID goes in the ticket field.") // the launcher's prompt
	r.TypeText("Fix stale search results")
	r.ClickTop("pricing")
	r.Latest("the repo ticked", func(f headless.Frame) bool { return strings.Contains(f.Text(), "1 selected") })
	r.ClickTop("Start Work")

	r.WaitGone("NEW SESSION")
	return r
}

// failExec fails to start the agent's process, as a provider whose binary isn't on the PATH does.
type failExec struct{ agent.Exec }

func (failExec) Start(context.Context, *exec.Cmd) (agent.Process, error) {
	return nil, errors.New("codex isn't installed")
}

// An agent that didn't start says why: the request it was given stays queued and says the agent failed, with the
// error under it, and the agent console shows the error too.
func TestAnAgentThatDidntStartSaysWhy(t *testing.T) {
	r := startWork(t, failExec{}, agenttest.NewFake())
	r.WaitText("QUEUED · AGENT FAILED")
	r.WaitText("codex isn't installed")
	r.Run("agent.console.toggle", nil)
	r.WaitFrame("the console's failure card", func(s string) bool {
		return strings.Count(s, "codex isn't installed") >= 2
	})
}
