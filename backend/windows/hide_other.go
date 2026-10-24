//go:build !windows

package windows

import "os/exec"

func HideWindow(cmd *exec.Cmd) {
	_ = cmd
}
