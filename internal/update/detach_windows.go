package update

import (
	"os/exec"
	"syscall"
)

func detach(cmd *exec.Cmd) {}

// hideDir marks path as hidden on Windows so a fallback .dot-update folder
// next to the program does not clutter Explorer.
func hideDir(path string) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return
	}
	attrs, err := syscall.GetFileAttributes(p)
	if err != nil {
		return
	}
	_ = syscall.SetFileAttributes(p, attrs|syscall.FILE_ATTRIBUTE_HIDDEN)
}
