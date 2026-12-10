//go:build windows

package run

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

// setGroup starts the command in a new process group (no console signal reaches it from bmax's console).
func setGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

// termGroup: Windows has no SIGTERM for a process tree, so the grace period is not honoured; the tree is killed.
func termGroup(pid int) { killGroup(pid) }

// reapGroup does nothing on Windows. It runs after the main process exited, and taskkill /T finds a tree from a live
// pid: the dead pid has no tree, so the call killed nothing and cost a taskkill process per command - or, once
// Windows reused the pid, killed an unrelated process tree. A timeout or an interrupt still kills the live tree.
func reapGroup(int) {}

// killGroup kills the process and its children (taskkill walks the tree; Windows has no negative-pid kill).
func killGroup(pid int) {
	if pid <= 0 {
		return
	}
	_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid)).Run()
}

func exitCode(ps *os.ProcessState) int {
	if ps == nil {
		return -1
	}
	return ps.ExitCode()
}
