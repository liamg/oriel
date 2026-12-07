//go:build unix

package procgroup

import (
	"os/exec"
	"testing"
)

// Killing a process already reaped, as the group's kill can leave it before cmd's own kill runs, is no error.
func TestKillAfterReaped(t *testing.T) {
	cmd := exec.Command("sleep", "60")
	Own(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if err := Kill(cmd); err != nil {
		t.Errorf("Kill = %v", err)
	}
}
