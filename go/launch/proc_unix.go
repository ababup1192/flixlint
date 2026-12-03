//go:build !windows

package launch

import (
	"os/exec"
	"syscall"
)

// detach は常駐の server を自分の session に置く（flixlint と呼び手の process group への signal が届かない）。
func detach(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

func terminate(c *exec.Cmd) error { return c.Process.Signal(syscall.SIGTERM) }

// exitCode は子の終了コード。signal で落ちた時は shell と同じ 128+n。
func exitCode(ee *exec.ExitError) int {
	if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	return ee.ExitCode()
}
