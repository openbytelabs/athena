//go:build windows

package windows

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	th32csSnapProcess    = 0x00000002
	keyeventfExtendedKey = 0x0001
	keyeventfKeyUp       = 0x0002
	vkMediaNextTrack     = 0xB0
	vkMediaPrevTrack     = 0xB1
	vkMediaPlayPause     = 0xB3
)

var (
	procCreateToolhelp32Snapshot = kernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW          = kernel32.NewProc("Process32FirstW")
	procProcess32NextW           = kernel32.NewProc("Process32NextW")
	procKeybdEvent               = user32.NewProc("keybd_event")
)

type processEntry32 struct {
	Size            uint32
	Usage           uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	Threads         uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [260]uint16
}

func ProcessRunning(name string) bool {
	want := strings.ToLower(strings.TrimSpace(name))
	if want == "" {
		return false
	}
	wantExe := want
	if !strings.HasSuffix(wantExe, ".exe") {
		wantExe += ".exe"
	}
	snapshot, _, _ := procCreateToolhelp32Snapshot.Call(th32csSnapProcess, 0)
	if snapshot == ^uintptr(0) || snapshot == 0 {
		return false
	}
	defer procCloseHandle.Call(snapshot)
	entry := processEntry32{Size: uint32(unsafe.Sizeof(processEntry32{}))}
	ok, _, _ := procProcess32FirstW.Call(snapshot, uintptr(unsafe.Pointer(&entry)))
	for ok != 0 {
		exe := strings.ToLower(syscall.UTF16ToString(entry.ExeFile[:]))
		if exe == wantExe || strings.TrimSuffix(exe, ".exe") == want {
			return true
		}
		entry.Size = uint32(unsafe.Sizeof(processEntry32{}))
		ok, _, _ = procProcess32NextW.Call(snapshot, uintptr(unsafe.Pointer(&entry)))
	}
	return false
}

func MediaKey(action string) error {
	var vk uintptr
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "play_pause", "play", "pause":
		vk = vkMediaPlayPause
	case "next":
		vk = vkMediaNextTrack
	case "previous":
		vk = vkMediaPrevTrack
	default:
		return fmt.Errorf("geçersiz medya işlemi")
	}
	procKeybdEvent.Call(vk, 0, keyeventfExtendedKey, 0)
	time.Sleep(20 * time.Millisecond)
	procKeybdEvent.Call(vk, 0, keyeventfExtendedKey|keyeventfKeyUp, 0)
	return nil
}
