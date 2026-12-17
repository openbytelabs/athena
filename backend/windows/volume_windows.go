//go:build windows

package windows

import (
	"fmt"
	"math"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

type comGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	clsidMMDeviceEnumerator = comGUID{Data1: 0xBCDE0395, Data2: 0xE52F, Data3: 0x467C, Data4: [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidMMDeviceEnumerator   = comGUID{Data1: 0xA95664D2, Data2: 0x9614, Data3: 0x4F35, Data4: [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidAudioEndpointVolume  = comGUID{Data1: 0x5CDF2C82, Data2: 0x841E, Data3: 0x4546, Data4: [8]byte{0x97, 0x22, 0x0C, 0xF7, 0x40, 0x78, 0x22, 0x9A}}

	ole32                = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
)

const (
	clsctxAll               = 0x17
	coinitApartmentThreaded = 0x2
	rpcEChangedMode         = 0x80010106
	eRender                 = 0
	eMultimedia             = 1
	idxRelease              = 2
	idxActivate             = 3
	idxGetDefaultEndpoint   = 4
	idxSetMute              = 14
	idxGetMute              = 15
	idxGetVolumeStepInfo    = 16
	idxVolumeStepUp         = 17
	idxVolumeStepDown       = 18
)

type audioEndpoint struct {
	enumerator unsafe.Pointer
	device     unsafe.Pointer
	volume     unsafe.Pointer
	uninit     bool
}

func comCall(obj unsafe.Pointer, index int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	method := *(*uintptr)(unsafe.Add(vtbl, uintptr(index)*unsafe.Sizeof(uintptr(0))))
	callArgs := make([]uintptr, 0, len(args)+1)
	callArgs = append(callArgs, uintptr(obj))
	callArgs = append(callArgs, args...)
	result, _, _ := syscall.SyscallN(method, callArgs...)
	return result
}

func comFailed(hr uintptr) bool {
	return int32(uint32(hr)) < 0
}

func openAudioEndpoint() (*audioEndpoint, error) {
	runtime.LockOSThread()
	endpoint := &audioEndpoint{}
	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
	code := uint32(hr)
	switch code {
	case 0, 1:
		endpoint.uninit = true
	case rpcEChangedMode:
	default:
		runtime.UnlockOSThread()
		return nil, fmt.Errorf("ses servisi başlatılamadı: %#x", code)
	}
	var enumerator unsafe.Pointer
	hr, _, _ = procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)),
		0,
		clsctxAll,
		uintptr(unsafe.Pointer(&iidMMDeviceEnumerator)),
		uintptr(unsafe.Pointer(&enumerator)),
	)
	if comFailed(hr) || enumerator == nil {
		endpoint.close()
		return nil, fmt.Errorf("ses aygıtı bulunamadı: %#x", uint32(hr))
	}
	endpoint.enumerator = enumerator
	var device unsafe.Pointer
	hr = comCall(enumerator, idxGetDefaultEndpoint, uintptr(eRender), uintptr(eMultimedia), uintptr(unsafe.Pointer(&device)))
	if comFailed(hr) || device == nil {
		endpoint.close()
		return nil, fmt.Errorf("varsayılan ses aygıtı bulunamadı: %#x", uint32(hr))
	}
	endpoint.device = device
	var volume unsafe.Pointer
	hr = comCall(device, idxActivate, uintptr(unsafe.Pointer(&iidAudioEndpointVolume)), clsctxAll, 0, uintptr(unsafe.Pointer(&volume)))
	if comFailed(hr) || volume == nil {
		endpoint.close()
		return nil, fmt.Errorf("ses denetimi açılamadı: %#x", uint32(hr))
	}
	endpoint.volume = volume
	return endpoint, nil
}

func (endpoint *audioEndpoint) close() {
	if endpoint.volume != nil {
		comCall(endpoint.volume, idxRelease)
		endpoint.volume = nil
	}
	if endpoint.device != nil {
		comCall(endpoint.device, idxRelease)
		endpoint.device = nil
	}
	if endpoint.enumerator != nil {
		comCall(endpoint.enumerator, idxRelease)
		endpoint.enumerator = nil
	}
	if endpoint.uninit {
		procCoUninitialize.Call()
		endpoint.uninit = false
	}
	runtime.UnlockOSThread()
}

func (endpoint *audioEndpoint) state() (int, bool, error) {
	var step, count uint32
	hr := comCall(endpoint.volume, idxGetVolumeStepInfo, uintptr(unsafe.Pointer(&step)), uintptr(unsafe.Pointer(&count)))
	if comFailed(hr) || count == 0 {
		return 0, false, fmt.Errorf("ses seviyesi okunamadı: %#x", uint32(hr))
	}
	level := 0
	if count > 1 {
		level = int(math.Round(float64(step) / float64(count-1) * 100))
	}
	if level < 0 {
		level = 0
	}
	if level > 100 {
		level = 100
	}
	var mute int32
	hr = comCall(endpoint.volume, idxGetMute, uintptr(unsafe.Pointer(&mute)))
	if comFailed(hr) {
		return level, false, fmt.Errorf("ses durumu okunamadı: %#x", uint32(hr))
	}
	return level, mute != 0, nil
}

func (endpoint *audioEndpoint) setLevel(level int) error {
	if level < 0 {
		level = 0
	}
	if level > 100 {
		level = 100
	}
	var step, count uint32
	hr := comCall(endpoint.volume, idxGetVolumeStepInfo, uintptr(unsafe.Pointer(&step)), uintptr(unsafe.Pointer(&count)))
	if comFailed(hr) || count == 0 {
		return fmt.Errorf("ses seviyesi ayarlanamadı: %#x", uint32(hr))
	}
	target := uint32(0)
	if count > 1 {
		target = uint32(math.Round(float64(level) * float64(count-1) / 100))
	}
	if target >= count {
		target = count - 1
	}
	for step < target {
		hr = comCall(endpoint.volume, idxVolumeStepUp, 0)
		if comFailed(hr) {
			return fmt.Errorf("ses seviyesi ayarlanamadı: %#x", uint32(hr))
		}
		step++
	}
	for step > target {
		hr = comCall(endpoint.volume, idxVolumeStepDown, 0)
		if comFailed(hr) {
			return fmt.Errorf("ses seviyesi ayarlanamadı: %#x", uint32(hr))
		}
		step--
	}
	return nil
}

func (endpoint *audioEndpoint) setMuted(muted bool) error {
	value := uintptr(0)
	if muted {
		value = 1
	}
	hr := comCall(endpoint.volume, idxSetMute, value, 0)
	if comFailed(hr) {
		return fmt.Errorf("ses durumu ayarlanamadı: %#x", uint32(hr))
	}
	return nil
}

func VolumeState() (int, bool, error) {
	endpoint, err := openAudioEndpoint()
	if err == nil {
		level, muted, stateErr := endpoint.state()
		endpoint.close()
		if stateErr == nil {
			return level, muted, nil
		}
		err = stateErr
	}
	out, fallbackErr := VolumeGetCmd().Output()
	if fallbackErr != nil {
		return 0, false, err
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return 0, false, err
	}
	level, parseErr := strconv.Atoi(fields[len(fields)-1])
	if parseErr != nil {
		return 0, false, err
	}
	if level < 0 {
		level = 0
	}
	if level > 100 {
		level = 100
	}
	return level, false, nil
}

func SetVolumeState(level int, muted *bool) error {
	if level < 0 {
		level = 0
	}
	if level > 100 {
		level = 100
	}
	endpoint, err := openAudioEndpoint()
	if err == nil {
		setErr := endpoint.setLevel(level)
		if setErr == nil && muted != nil {
			setErr = endpoint.setMuted(*muted)
		}
		endpoint.close()
		if setErr == nil {
			return nil
		}
		err = setErr
	}
	out, fallbackErr := VolumeSetCmd(level).CombinedOutput()
	if fallbackErr != nil {
		detail := strings.TrimSpace(string(out))
		if detail == "" {
			detail = err.Error()
		}
		return fmt.Errorf("ses ayarlanamadı: %s", detail)
	}
	if muted != nil {
		return err
	}
	return nil
}
