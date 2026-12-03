//go:build windows

package launch

import (
	"os/exec"
	"syscall"
)

// detach は常駐の server をコンソールと process group から切り離す。
// WhyNot: CREATE_BREAKAWAY_FROM_JOB を付けない — 呼び手が kill-on-close の Job に入れているなら、その意図（親と一緒に消す）に従う。
func detach(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | 0x00000008 /* DETACHED_PROCESS */}
}

func terminate(c *exec.Cmd) error { return c.Process.Kill() }

func exitCode(ee *exec.ExitError) int { return ee.ExitCode() }
