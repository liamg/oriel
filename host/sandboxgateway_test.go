package host

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host/hostapi"
	"github.com/liamg/oriel/sandbox/mcp"
)

// allowed calls a gateway tool as the sandboxed agent does, allowing it once if it asks: what the agent gets back.
func (s *sandboxRig) allowed(id core.SessionID, root, tool string, args any) mcp.CallResult {
	s.t.Helper()
	ch := make(chan mcp.CallResult, 1)
	go func() { ch <- gatewayCall(s.t, root, tool, args) }()
	var got *mcp.CallResult
	until(s.t, tool+" to answer or ask", func() bool {
		select {
		case r := <-ch:
			got = &r
			return true
		default:
		}
		se := s.session(id)
		if len(se.Asks) == 1 && se.Asks[0].Kind == core.AskGateway && se.Asks[0].Tool == tool {
			if err := s.w.run.Answer(hostapi.AnswerReq{Session: id, Ask: se.Asks[0].ID, Decision: "allow"}); err != nil {
				s.t.Fatal(err)
			}
			r := <-ch
			got = &r
			return true
		}
		return false
	})
	return *got
}

// The agent in the sandbox keeps its branch in step with origin through the gateway: oriel__fetch and oriel__pull
// run git on the host, fast-forwarding to what someone else pushed; oriel__pr_create with no title and no saved
// draft says to save one.
func TestGatewayFetchesAndPullsForTheAgent(t *testing.T) {
	s := newSandboxRig(t)
	id, _, b := s.sandboxed()
	p, _ := s.session(id).Primary()
	if err := os.WriteFile(filepath.Join(p.Dir, "new.go"), []byte("package pricing\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := s.allowed(id, b.Root(), "oriel__commit", map[string]any{"message": "Add new.go"}); r.IsError {
		t.Fatalf("commit: %s", r.Text())
	}
	if r := s.allowed(id, b.Root(), "oriel__push", map[string]any{}); r.IsError || r.Text() != "Pushed." {
		t.Fatalf("push: %s", r.Text())
	}

	// Someone else pushes to the branch.
	other := filepath.Join(t.TempDir(), "other")
	git := func(dir string, args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if out, err := exec.Command("git", "clone", "-q", "-b", p.Branch, s.remote, other).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(other, "theirs.go"), []byte("package pricing\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(other, "add", "theirs.go")
	git(other, "commit", "-q", "-m", "Theirs")
	git(other, "push", "-q", "origin", p.Branch)

	if r := s.allowed(id, b.Root(), "oriel__fetch", map[string]any{}); r.IsError || r.Text() != "Fetched." {
		t.Fatalf("fetch: %s", r.Text())
	}
	if _, err := os.Stat(filepath.Join(p.Dir, "theirs.go")); err == nil {
		t.Fatal("a fetch changed the worktree")
	}
	if r := s.allowed(id, b.Root(), "oriel__pull", map[string]any{}); r.IsError || r.Text() != "Pulled." {
		t.Fatalf("pull: %s", r.Text())
	}
	if _, err := os.Stat(filepath.Join(p.Dir, "theirs.go")); err != nil {
		t.Fatalf("the pull didn't bring their commit: %v", err)
	}

	if r := s.allowed(id, b.Root(), "oriel__pr_create", map[string]any{}); !r.IsError || !strings.Contains(r.Text(), "draft") {
		t.Errorf("pr_create with no draft: %q", r.Text())
	}
}

// oriel__ask_user_to_run, allowed to run, runs the command on the host in the workspace (or the cwd it names) and
// gives the agent its output; oriel__ssh_agent opens the host's agent for the minutes asked, and says plainly when
// the host has none.
func TestGatewayRunsOnTheHostAndLendsTheSSHAgent(t *testing.T) {
	t.Setenv("SSH_AUTH_SOCK", "")
	s := newSandboxRig(t)
	id, _, b := s.sandboxed()
	if err := os.MkdirAll(filepath.Join(b.Root(), "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	r := s.allowed(id, b.Root(), "oriel__ask_user_to_run", map[string]any{"command": "pwd", "why": "where am I", "cwd": "sub"})
	if r.IsError || !strings.Contains(r.Text(), filepath.Join(b.Root(), "sub")) {
		t.Errorf("ask_user_to_run: %q", r.Text())
	}

	if r := s.allowed(id, b.Root(), "oriel__ssh_agent", map[string]any{"why": "private deps", "minutes": 2}); !r.IsError ||
		!strings.Contains(r.Text(), "there is no ssh-agent on the host") {
		t.Errorf("ssh_agent with none on the host: %q", r.Text())
	}
	// A host agent that's listening: the grant only checks it answers a dial. The session socket's short home keeps
	// this path under the unix limit.
	sock := filepath.Join(os.Getenv("HOME"), "agent.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() }) // the test is done with it
	t.Setenv("SSH_AUTH_SOCK", sock)
	if r := s.allowed(id, b.Root(), "oriel__ssh_agent", map[string]any{"why": "private deps", "minutes": 2}); r.IsError ||
		!strings.Contains(r.Text(), "The ssh-agent is available until") {
		t.Errorf("ssh_agent: %q", r.Text())
	}
}

// A checkout of a fork ships through the gateway as it does on the host: oriel__push and oriel__pull use the
// branch's push remote, and oriel__pr_create raises the PR on origin's repo from the fork's branch.
// spec/git-docs/remote.txt: "remote.pushDefault:: The remote to push to by default."
// spec/github-rest/pulls.json, create's head: "For cross-repository pull requests in the same network, namespace
// `head` with a user like this: `username:branch`."
func TestGatewayShipsFromAFork(t *testing.T) {
	s := newSandboxRig(t)
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	fake := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + calls + "\necho https://github.com/acme/pricing/pull/7\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	fork := filepath.Join(t.TempDir(), "fork.git")
	s.repo.Git("init", "-q", "--bare", fork)
	s.repo.Git("remote", "set-url", "origin", "https://github.com/acme/pricing.git")
	s.repo.Git("config", "url."+s.remote+".insteadOf", "https://github.com/acme/pricing.git")
	s.repo.Git("remote", "add", "fork", "https://github.com/you/pricing.git")
	s.repo.Git("config", "url."+fork+".insteadOf", "https://github.com/you/pricing.git")
	s.repo.Git("config", "remote.pushDefault", "fork")

	id, _, b := s.sandboxed()
	p, _ := s.session(id).Primary()
	if err := os.WriteFile(filepath.Join(p.Dir, "new.go"), []byte("package pricing\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := s.allowed(id, b.Root(), "oriel__commit", map[string]any{"message": "Add new.go"}); r.IsError {
		t.Fatalf("commit: %s", r.Text())
	}
	if r := s.allowed(id, b.Root(), "oriel__push", map[string]any{}); r.IsError {
		t.Fatalf("push: %s", r.Text())
	}
	heads := func(remote string) string {
		out, err := exec.Command("git", "-C", remote, "branch", "--list", p.Branch).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", remote, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if heads(fork) == "" || heads(s.remote) != "" {
		t.Fatalf("the branch is on the fork: %q, on origin: %q", heads(fork), heads(s.remote))
	}

	// Someone else pushes to the fork's branch: a pull brings it.
	other := filepath.Join(t.TempDir(), "other")
	if out, err := exec.Command("git", "clone", "-q", "-b", p.Branch, fork, other).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(other, "theirs.go"), []byte("package pricing\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "theirs.go"}, {"commit", "-q", "-m", "Theirs"}, {"push", "-q", "origin", p.Branch}} {
		if out, err := exec.Command("git", append([]string{"-C", other}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if r := s.allowed(id, b.Root(), "oriel__pull", map[string]any{}); r.IsError {
		t.Fatalf("pull: %s", r.Text())
	}
	if _, err := os.Stat(filepath.Join(p.Dir, "theirs.go")); err != nil {
		t.Fatalf("the pull didn't bring the fork's commit: %v", err)
	}

	if r := s.allowed(id, b.Root(), "oriel__pr_create", map[string]any{"title": "feat: new", "body": "New."}); r.IsError {
		t.Fatalf("pr_create: %s", r.Text())
	}
	got, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	args := strings.Split(strings.TrimSpace(string(got)), "\n")
	flag := func(name string) string {
		if i := slices.Index(args, name); i >= 0 && i+1 < len(args) {
			return args[i+1]
		}
		return ""
	}
	if flag("--repo") != "github.com/acme/pricing" || flag("--head") != "you:"+p.Branch {
		t.Errorf("gh %q", args)
	}

	// A PR picked to go on the fork itself is raised there, from its own branch.
	s.repo.Git("config", "branch."+p.Branch+".orielPrRemote", "fork")
	if r := s.allowed(id, b.Root(), "oriel__pr_create", map[string]any{"title": "feat: new", "body": "New."}); r.IsError {
		t.Fatalf("pr_create on the fork: %s", r.Text())
	}
	if got, err = os.ReadFile(calls); err != nil {
		t.Fatal(err)
	}
	args = strings.Split(strings.TrimSpace(string(got)), "\n")
	if flag("--repo") != "github.com/you/pricing" || flag("--head") != p.Branch {
		t.Errorf("gh on the fork %q", args)
	}

	// Pushed to origin with the PR on the fork: the head is origin's branch.
	s.repo.Git("config", "branch."+p.Branch+".pushRemote", "origin")
	if r := s.allowed(id, b.Root(), "oriel__pr_create", map[string]any{"title": "feat: new", "body": "New."}); r.IsError {
		t.Fatalf("pr_create from origin: %s", r.Text())
	}
	if got, err = os.ReadFile(calls); err != nil {
		t.Fatal(err)
	}
	args = strings.Split(strings.TrimSpace(string(got)), "\n")
	if flag("--repo") != "github.com/you/pricing" || flag("--head") != "acme:"+p.Branch {
		t.Errorf("gh from origin onto the fork %q", args)
	}
}
