package sandbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A config holding only data passes; one that would run a command doesn't. A Guard remembers a file's verdict, but
// only until the file changes: an agent can't get a safe verdict kept for a config it has since made unsafe.
func TestGuardVetsConfigUntilItChanges(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config")
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(cfg, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var g Guard
	write("[user]\n\tname = Ada\n")
	if err := g.CheckConfig(cfg); err != nil {
		t.Fatalf("a safe config: %v", err)
	}
	write("[user]\n\tname = Ada\n[core]\n\tsshCommand = touch /tmp/pwned\n")
	err := g.CheckConfig(cfg)
	if err == nil || !strings.Contains(err.Error(), "core.sshcommand") {
		t.Fatalf("the config changed to run a command: %v", err)
	}
	if err := CheckConfig(cfg); err == nil {
		t.Error("CheckConfig without a Guard passed an unsafe config")
	}
	if err := g.CheckConfig(filepath.Join(t.TempDir(), "missing")); err != nil {
		t.Errorf("a missing config: %v", err)
	}
}

// Host git in a sandboxed workspace runs on "the git directories oriel set up": a repository in the workspace that
// its manifest doesn't name is refused, never read as the workspace's own repo (whose status would show the plan
// docs at its root as that repository's changes).
func TestGuardRefusesARepositoryTheManifestDoesntName(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	root := t.TempDir()
	if _, err := Create(root, ModeSandbox); err != nil {
		t.Fatal(err)
	}
	if err := SaveManifest(root, Manifest{}); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(root, "repos", "billing")
	for _, dir := range []string{root, wt} {
		if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
			t.Fatalf("git init: %v\n%s", err, out)
		}
	}
	if _, err := GitEnv(filepath.Join(wt, "internal")); err == nil || !strings.Contains(err.Error(), wt) {
		t.Errorf("a repository the manifest doesn't name: %v", err)
	}
	env, err := GitEnv(root)
	if err != nil || !slices.Contains(env, "GIT_WORK_TREE="+root) {
		t.Errorf("the workspace's own repo: %v %v", env, err)
	}
}
