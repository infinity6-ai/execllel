//go:build windows

package execllel

import (
	"fmt"
	"os"
	"os/exec"
)

func setupSysProcAttr(cmd *exec.Cmd) {
	// Process groups with Setpgid are not supported on Windows without job objects.
}

func getPGID(pid int) int {
	return pid
}

func signalProcess(pid int, pgid int, osCmd *exec.Cmd, sig os.Signal) error {
	if osCmd != nil && osCmd.Process != nil {
		if err := osCmd.Process.Signal(sig); err != nil {
			return fmt.Errorf("failed to send signal to pid %d: %w", osCmd.Process.Pid, err)
		}
	}
	return nil
}

func terminateProcess(pid int, pgid int, osCmd *exec.Cmd) error {
	if osCmd != nil && osCmd.Process != nil {
		if err := osCmd.Process.Kill(); err != nil {
			return fmt.Errorf("failed to terminate process for pid %d: %w", osCmd.Process.Pid, err)
		}
	}
	return nil
}

func killProcess(pid int, pgid int, osCmd *exec.Cmd) error {
	if osCmd != nil && osCmd.Process != nil {
		if err := osCmd.Process.Kill(); err != nil {
			return fmt.Errorf("failed to kill process for pid %d: %w", osCmd.Process.Pid, err)
		}
	}
	return nil
}

func cancelProcessGroup(osCmd *exec.Cmd) error {
	if osCmd != nil && osCmd.Process != nil {
		if err := osCmd.Process.Kill(); err != nil {
			return fmt.Errorf("failed to cancel process for pid %d: %w", osCmd.Process.Pid, err)
		}
	}
	return nil
}

func extractSignal(err error) string {
	return ""
}
