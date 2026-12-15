package update

import (
	"os/exec"
	"syscall"
)

// detach starts cmd in its own session, so it outlives dot!.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

func hideDir(string) {}
