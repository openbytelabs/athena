//go:build windows

package windows

import "syscall"

var (
	kernel32              = syscall.NewLazyDLL("kernel32.dll")
	procGetCurrentProcess = kernel32.NewProc("GetCurrentProcess")
	procCloseHandle       = kernel32.NewProc("CloseHandle")
)
