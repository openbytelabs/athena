//go:build windows

package windows

import (
	"fmt"
	"log/slog"
	"os/exec"
	"syscall"
	"time"
	"unsafe"
)

const (
	tokenAdjustPrivileges = 0x0020
	tokenQuery            = 0x0008
	sePrivilegeEnabled    = 0x0002
)

type luid struct {
	LowPart  uint32
	HighPart int32
}

type luidAndAttributes struct {
	Luid       luid
	Attributes uint32
}

type tokenPrivileges struct {
	PrivilegeCount uint32
	Privileges     [1]luidAndAttributes
}

var (
	advapi32                  = syscall.NewLazyDLL("advapi32.dll")
	procOpenProcessToken      = advapi32.NewProc("OpenProcessToken")
	procLookupPrivilegeValueW = advapi32.NewProc("LookupPrivilegeValueW")
	procAdjustTokenPrivileges = advapi32.NewProc("AdjustTokenPrivileges")
	powrprof                  = syscall.NewLazyDLL("powrprof.dll")
	procSetSuspendState       = powrprof.NewProc("SetSuspendState")
)

func callError(err error) string {
	if err == nil || err == syscall.Errno(0) {
		return "bilinmeyen hata"
	}
	return err.Error()
}

func enableShutdownPrivilege() error {
	process, _, _ := procGetCurrentProcess.Call()
	var token uintptr
	ok, _, callErr := procOpenProcessToken.Call(process, tokenAdjustPrivileges|tokenQuery, uintptr(unsafe.Pointer(&token)))
	if ok == 0 {
		return fmt.Errorf("uyku izni alınamadı: %s", callError(callErr))
	}
	defer procCloseHandle.Call(token)
	name, _ := syscall.UTF16PtrFromString("SeShutdownPrivilege")
	var privilege luid
	ok, _, callErr = procLookupPrivilegeValueW.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&privilege)))
	if ok == 0 {
		return fmt.Errorf("uyku izni bulunamadı: %s", callError(callErr))
	}
	state := tokenPrivileges{
		PrivilegeCount: 1,
		Privileges:     [1]luidAndAttributes{{Luid: privilege, Attributes: sePrivilegeEnabled}},
	}
	ok, _, callErr = procAdjustTokenPrivileges.Call(token, 0, uintptr(unsafe.Pointer(&state)), 0, 0, 0)
	if ok == 0 {
		return fmt.Errorf("uyku izni etkinleştirilemedi: %s", callError(callErr))
	}
	return nil
}

func Sleep() error {
	if err := enableShutdownPrivilege(); err != nil {
		return err
	}
	time.AfterFunc(800*time.Millisecond, func() {
		result, _, callErr := procSetSuspendState.Call(0, 0, 0)
		if uint8(result) == 0 {
			slog.Error("sleep request failed", "error", callError(callErr))
		}
	})
	return nil
}

func powerCommand(flag string) error {
	if err := enableShutdownPrivilege(); err != nil {
		return err
	}
	cmd := exec.Command("shutdown.exe", flag, "/t", "0")
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("kapatma isteği gönderilemedi: %s", callError(err))
	}
	return nil
}

func Restart() error {
	return powerCommand("/r")
}

func Shutdown() error {
	return powerCommand("/s")
}
