package host

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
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
// run git on the host, fast-forwarding to what someone else pushed.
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
}

// After a rebase, a plain oriel__push is refused and a forced one replaces the remote's branch. The lease refuses
// to overwrite a commit someone else pushed that the agent hasn't fetched.
func TestGatewayForcePushesARebasedBranch(t *testing.T) {
	s := newSandboxRig(t)
	id, _, b := s.sandboxed()
	p, _ := s.session(id).Primary()
	git := func(dir string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if err := os.WriteFile(filepath.Join(p.Dir, "new.go"), []byte("package pricing\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := s.allowed(id, b.Root(), "oriel__commit", map[string]any{"message": "Add new.go"}); r.IsError {
		t.Fatalf("commit: %s", r.Text())
	}
	if r := s.allowed(id, b.Root(), "oriel__push", map[string]any{}); r.IsError {
		t.Fatalf("push: %s", r.Text())
	}

	git(p.Dir, "commit", "-q", "--amend", "-m", "Add new.go, reworded")
	if r := s.allowed(id, b.Root(), "oriel__push", map[string]any{}); !r.IsError {
		t.Fatal("a plain push replaced the remote's branch")
	}
	if r := s.allowed(id, b.Root(), "oriel__push", map[string]any{"force": true}); r.IsError || r.Text() != "Pushed." {
		t.Fatalf("forced push: %s", r.Text())
	}
	if got, want := git(s.remote, "rev-parse", p.Branch), git(p.Dir, "rev-parse", "HEAD"); got != want {
		t.Fatalf("the remote's branch is %s, want the amended %s", got, want)
	}

	other := filepath.Join(t.TempDir(), "other")
	if out, err := exec.Command("git", "clone", "-q", "-b", p.Branch, s.remote, other).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v\n%s", err, out)
	}
	git(other, "commit", "-q", "--allow-empty", "-m", "Theirs")
	git(other, "push", "-q", "origin", p.Branch)
	theirs := git(other, "rev-parse", "HEAD")

	git(p.Dir, "commit", "-q", "--amend", "-m", "Add new.go, again")
	if r := s.allowed(id, b.Root(), "oriel__push", map[string]any{"force": true}); !r.IsError {
		t.Fatal("a forced push overwrote a commit it hadn't fetched")
	}
	if got := git(s.remote, "rev-parse", p.Branch); got != theirs {
		t.Fatalf("the remote's branch is %s, want their %s", got, theirs)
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
// branch's push remote. (Its PR is raised through Ship's oriel__pr_create: app/ship's fork tests.)
// spec/git-docs/remote.txt: "remote.pushDefault:: The remote to push to by default."
func TestGatewayShipsFromAFork(t *testing.T) {
	s := newSandboxRig(t)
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
}

// With git set to sign commits, oriel__commit signs on the host and its push goes; a commit made in the sandbox,
// unsigned, keeps oriel__push from pushing it, and the agent is told how to make it again.
// ref: oracle git — git-config(1) commit.gpgSign, gpg.format, user.signingKey; git-log(1) --format=raw.
func TestGatewayPushesOnlySignedCommits(t *testing.T) {
	s := newSandboxRig(t)
	dir := t.TempDir()
	key := filepath.Join(dir, "key")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v\n%s", err, out)
	}
	global := filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(global, []byte("[commit]\n\tgpgSign = true\n[gpg]\n\tformat = ssh\n[user]\n\tsigningKey = "+key+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	id, _, b := s.sandboxed()
	p, _ := s.session(id).Primary()
	git := func(dir string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if err := os.WriteFile(filepath.Join(p.Dir, "new.go"), []byte("package pricing\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := s.allowed(id, b.Root(), "oriel__commit", map[string]any{"message": "Add new.go"}); r.IsError {
		t.Fatalf("commit: %s", r.Text())
	}
	if r := s.allowed(id, b.Root(), "oriel__push", map[string]any{}); r.IsError || r.Text() != "Pushed." {
		t.Fatalf("push of a signed commit: %s", r.Text())
	}
	pushed := git(s.remote, "rev-parse", p.Branch)

	if err := os.WriteFile(filepath.Join(p.Dir, "more.go"), []byte("package pricing\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(p.Dir, "add", "more.go")
	git(p.Dir, "-c", "commit.gpgSign=false", "commit", "-q", "-m", "Unsigned")
	r := s.allowed(id, b.Root(), "oriel__push", map[string]any{})
	if !r.IsError || !strings.Contains(r.Text(), "aren't signed") || !strings.Contains(r.Text(), "Unsigned") || !strings.Contains(r.Text(), "oriel__commit") {
		t.Fatalf("a push of an unsigned commit answered %q", r.Text())
	}
	if got := git(s.remote, "rev-parse", p.Branch); got != pushed {
		t.Fatalf("the unsigned commit was pushed: the remote's branch is %s, want %s", got, pushed)
	}

	git(p.Dir, "reset", "-q", "--soft", "HEAD~1")
	if r := s.allowed(id, b.Root(), "oriel__commit", map[string]any{"message": "Signed again"}); r.IsError {
		t.Fatalf("commit: %s", r.Text())
	}
	if r := s.allowed(id, b.Root(), "oriel__push", map[string]any{}); r.IsError {
		t.Fatalf("push once it's signed: %s", r.Text())
	}
}
