package sandbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// When the host's git signs commits, the sandbox's git does too, by a program that refuses and says to commit
// through the gateway: a commit made in the sandbox fails rather than go unsigned. When the host's doesn't, the
// sandbox's commits as before.
// ref: oracle git — git-config(1) commit.gpgSign, gpg.program, gpg.ssh.program.
func TestTheSandboxsGitSignsWhenTheHostsDoes(t *testing.T) {
	for _, signs := range []bool{true, false} {
		dir := t.TempDir()
		global := filepath.Join(dir, "host.gitconfig")
		cfg := "[user]\n\tname = Fixture\n\temail = fixture@example.com\n[gpg]\n\tformat = ssh\n"
		if signs {
			cfg += "[commit]\n\tgpgSign = true\n"
		}
		if err := os.WriteFile(global, []byte(cfg), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("GIT_CONFIG_GLOBAL", global)
		t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
		t.Setenv("HOME", dir)
		root := filepath.Join(dir, "ws")
		if err := Prepare(root); err != nil {
			t.Fatal(err)
		}
		home := HomeDir(root)
		repo := filepath.Join(dir, "repo")
		in := func(args ...string) (string, error) {
			cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
			cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+filepath.Join(home, ".gitconfig"),
				"PATH="+filepath.Join(home, ShimDir)+string(os.PathListSeparator)+os.Getenv("PATH"))
			out, err := cmd.CombinedOutput()
			return string(out), err
		}
		if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
			t.Fatalf("git init: %v\n%s", err, out)
		}
		out, err := in("commit", "-q", "--allow-empty", "-m", "Made in the sandbox")
		switch {
		case signs && (err == nil || !strings.Contains(out, "oriel__commit")):
			t.Errorf("with the host signing, the sandbox's git committed (%v):\n%s", err, out)
		case !signs && err != nil:
			t.Errorf("with the host not signing, the sandbox's git couldn't commit: %v\n%s", err, out)
		}
	}
}
