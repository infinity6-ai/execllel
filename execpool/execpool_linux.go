//go:build linux

package execpool

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

func setupSysProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid:   true,
		Pdeathsig: syscall.SIGKILL,
	}
}

func getPGID(pid int) int {
	if pgid, err := syscall.Getpgid(pid); err == nil {
		return pgid
	}
	return pid
}

func signalProcess(pid int, pgid int, osCmd *exec.Cmd, sig os.Signal) error {
	target := pgid
	if target <= 0 {
		target = pid
	}
	if target > 0 {
		if sysSig, ok := sig.(syscall.Signal); ok {
			if err := syscall.Kill(-target, sysSig); err != nil && err != syscall.ESRCH {
				if osCmd != nil && osCmd.Process != nil {
					return osCmd.Process.Signal(sig)
				}
				return fmt.Errorf("failed to send signal %s to pgid %d: %w", sig, target, err)
			}
			return nil
		}
	}
	if osCmd != nil && osCmd.Process != nil {
		return osCmd.Process.Signal(sig)
	}
	return nil
}

func terminateProcess(pid int, pgid int, osCmd *exec.Cmd) error {
	return signalProcess(pid, pgid, osCmd, syscall.SIGTERM)
}

func killProcess(pid int, pgid int, osCmd *exec.Cmd) error {
	return signalProcess(pid, pgid, osCmd, syscall.SIGKILL)
}

func cancelProcessGroup(osCmd *exec.Cmd) error {
	if osCmd != nil && osCmd.Process != nil {
		pgid := getPGID(osCmd.Process.Pid)
		if pgid > 0 {
			if err := syscall.Kill(-pgid, syscall.SIGKILL); err == nil || err == syscall.ESRCH {
				return nil
			}
		}
		return osCmd.Process.Kill()
	}
	return nil
}

func extractSignal(err error) string {
	if err == nil {
		return ""
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		if status, ok := exitErr.Sys().(syscall.WaitStatus); ok {
			if status.Signaled() {
				return status.Signal().String()
			}
		}
	}
	return ""
}
