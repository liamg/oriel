//go:build !unix

package procgroup

import (
	"errors"
	"os"
	"os/exec"
)

// Own does nothing where there are no process groups.
func Own(cmd *exec.Cmd) {}

// Terminate kills cmd, as there's no gentler stop to ask for.
func Terminate(cmd *exec.Cmd) error { return Kill(cmd) }

// Kill kills cmd. One already gone is no error.
func Kill(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	if err := cmd.Process.Kill(); !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	return nil
}
