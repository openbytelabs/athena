//go:build !windows

package windows

import "os/exec"

func HideWindow(cmd *exec.Cmd) {
	_ = cmd
}

func SetCmdLine(cmd *exec.Cmd, line string) {
	_, _ = cmd, line
}
