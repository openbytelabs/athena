package windows

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const (
	inputMouse          = 0
	mouseEventLeftDown  = 0x0002
	mouseEventLeftUp    = 0x0004
	mouseEventRightDown = 0x0008
	mouseEventRightUp   = 0x0010
	mouseEventWheel     = 0x0800
	wheelStep           = 120
	metricScreenWidth   = 0
	metricScreenHeight  = 1
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	gdi32            = syscall.NewLazyDLL("gdi32.dll")
	procSetCursorPos = user32.NewProc("SetCursorPos")
	procGetCursorPos = user32.NewProc("GetCursorPos")
	procGetMetrics   = user32.NewProc("GetSystemMetrics")
	procSendInput    = user32.NewProc("SendInput")
	procDPIContext   = user32.NewProc("SetProcessDpiAwarenessContext")
	procDPIAware     = user32.NewProc("SetProcessDPIAware")
	procGetDC        = user32.NewProc("GetDC")
	procReleaseDC    = user32.NewProc("ReleaseDC")
	procCursorInfo   = user32.NewProc("GetCursorInfo")
	procIconInfo     = user32.NewProc("GetIconInfo")
	procDrawIconEx   = user32.NewProc("DrawIconEx")
	procVkKeyScan    = user32.NewProc("VkKeyScanW")
	procCreateDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateDIB    = gdi32.NewProc("CreateDIBSection")
	procSelectObject = gdi32.NewProc("SelectObject")
	procBitBlt       = gdi32.NewProc("BitBlt")
	procDeleteObject = gdi32.NewProc("DeleteObject")
	procDeleteDC     = gdi32.NewProc("DeleteDC")
)

const (
	srcCopy       = 0x00CC0020
	captureBlt    = 0x40000000
	cursorShowing = 1
	keyExtended   = 1
	keyUp         = 2
	keyUnicode    = 4
)

type bitmapInfoHeader struct {
	Size          uint32
	Width, Height int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type cursorInfo struct {
	Size   uint32
	Flags  uint32
	Cursor uintptr
	X, Y   int32
}

type iconInfo struct {
	IsIcon     uint32
	XHot, YHot uint32
	Mask       uintptr
	Color      uintptr
}

func init() {
	if procDPIContext.Find() == nil {
		if ok, _, _ := procDPIContext.Call(^uintptr(3)); ok != 0 {
			return
		}
	}
	_, _, _ = procDPIAware.Call()
}

type mousePoint struct {
	X int32
	Y int32
}

type mouseInput struct {
	DX        int32
	DY        int32
	MouseData uint32
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

type nativeInput struct {
	Type uint32
	Mi   mouseInput
}

func screenSize() (int32, int32, error) {
	width, _, _ := procGetMetrics.Call(metricScreenWidth)
	height, _, _ := procGetMetrics.Call(metricScreenHeight)
	if width == 0 || height == 0 {
		return 0, 0, fmt.Errorf("ekran boyutu okunamadı")
	}
	return int32(width), int32(height), nil
}

func cursorPosition() (int32, int32, error) {
	var point mousePoint
	ok, _, err := procGetCursorPos.Call(uintptr(unsafe.Pointer(&point)))
	if ok == 0 {
		if err != nil && err != syscall.Errno(0) {
			return 0, 0, fmt.Errorf("imleç konumu okunamadı: %s", err)
		}
		return 0, 0, fmt.Errorf("imleç konumu okunamadı")
	}
	return point.X, point.Y, nil
}

func moveCursor(x, y int32) error {
	ok, _, err := procSetCursorPos.Call(uintptr(x), uintptr(y))
	if ok == 0 {
		if err != nil && err != syscall.Errno(0) {
			return fmt.Errorf("imleç taşınamadı: %s", err)
		}
		return fmt.Errorf("imleç taşınamadı")
	}
	return nil
}

func sendInput(flags uint32, data uint32) error {
	input := nativeInput{Type: inputMouse, Mi: mouseInput{MouseData: data, Flags: flags}}
	sent, _, err := procSendInput.Call(1, uintptr(unsafe.Pointer(&input)), unsafe.Sizeof(input))
	if sent == 0 {
		if err != nil && err != syscall.Errno(0) {
			return fmt.Errorf("fare olayı gönderilemedi: %s", err)
		}
		return fmt.Errorf("fare olayı gönderilemedi")
	}
	return nil
}

func clampInt(value, min, max int32) int32 {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func moveNormalized(x, y float64) error {
	width, height, err := screenSize()
	if err != nil {
		return err
	}
	px := clampInt(int32(math.Round(x*float64(width-1))), 0, width-1)
	py := clampInt(int32(math.Round(y*float64(height-1))), 0, height-1)
	return moveCursor(px, py)
}

func moveRelative(dx, dy float64) error {
	width, height, err := screenSize()
	if err != nil {
		return err
	}
	x, y, err := cursorPosition()
	if err != nil {
		return err
	}
	nx := clampInt(x+int32(math.Round(dx)), 0, width-1)
	ny := clampInt(y+int32(math.Round(dy)), 0, height-1)
	return moveCursor(nx, ny)
}

func clickButtons(down, up uint32) error {
	if err := sendInput(down, 0); err != nil {
		return err
	}
	time.Sleep(15 * time.Millisecond)
	return sendInput(up, 0)
}

func Mouse(action string, x, y, dx, dy float64, delta int) (string, error) {
	action = strings.ToLower(strings.TrimSpace(action))
	if action == "" {
		action = "move"
	}
	if action == "scroll" {
		if delta == 0 {
			delta = -3
		}
		if delta < -30 {
			delta = -30
		}
		if delta > 30 {
			delta = 30
		}
		if err := sendInput(mouseEventWheel, uint32(delta*wheelStep)); err != nil {
			return "", err
		}
		return "Kaydırıldı.", nil
	}
	if action == "move_rel" {
		if math.IsNaN(dx) || math.IsNaN(dy) || math.IsInf(dx, 0) || math.IsInf(dy, 0) {
			return "", fmt.Errorf("geçersiz fare hareketi")
		}
		if dx < -400 {
			dx = -400
		}
		if dx > 400 {
			dx = 400
		}
		if dy < -400 {
			dy = -400
		}
		if dy > 400 {
			dy = 400
		}
		if err := moveRelative(dx, dy); err != nil {
			return "", err
		}
		return "İmleç taşındı.", nil
	}
	if action == "click_current" {
		if err := clickButtons(mouseEventLeftDown, mouseEventLeftUp); err != nil {
			return "", err
		}
		return "Tıklandı.", nil
	}
	if action == "right_current" {
		if err := clickButtons(mouseEventRightDown, mouseEventRightUp); err != nil {
			return "", err
		}
		return "Tıklandı.", nil
	}
	if action != "move" && action != "click" && action != "right" && action != "double" {
		return "", fmt.Errorf("geçersiz fare işlemi")
	}
	if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) || x < 0 || x > 1 || y < 0 || y > 1 {
		return "", fmt.Errorf("geçersiz ekran koordinatı")
	}
	if err := moveNormalized(x, y); err != nil {
		return "", err
	}
	switch action {
	case "move":
		return "İmleç taşındı.", nil
	case "click":
		if err := clickButtons(mouseEventLeftDown, mouseEventLeftUp); err != nil {
			return "", err
		}
		return "Tıklandı.", nil
	case "right":
		if err := clickButtons(mouseEventRightDown, mouseEventRightUp); err != nil {
			return "", err
		}
		return "Sağ tıklandı.", nil
	case "double":
		for i := 0; i < 2; i++ {
			if err := clickButtons(mouseEventLeftDown, mouseEventLeftUp); err != nil {
				return "", err
			}
			if i == 0 {
				time.Sleep(40 * time.Millisecond)
			}
		}
		return "Çift tıklandı.", nil
	default:
		return "", fmt.Errorf("geçersiz fare işlemi")
	}
}

func ScreenInfo() (int, int, error) {
	w, h, err := screenSize()
	return int(w), int(h), err
}

func drawCursor(dc uintptr) {
	ci := cursorInfo{Size: uint32(unsafe.Sizeof(cursorInfo{}))}
	if ok, _, _ := procCursorInfo.Call(uintptr(unsafe.Pointer(&ci))); ok == 0 || ci.Flags&cursorShowing == 0 || ci.Cursor == 0 {
		return
	}
	var ii iconInfo
	var hx, hy int32
	hasIcon := false
	if ok, _, _ := procIconInfo.Call(ci.Cursor, uintptr(unsafe.Pointer(&ii))); ok != 0 {
		hx, hy = int32(ii.XHot), int32(ii.YHot)
		hasIcon = true
	}
	procDrawIconEx.Call(dc, uintptr(ci.X-hx), uintptr(ci.Y-hy), ci.Cursor, 0, 0, 0, 0, 3)
	if hasIcon {
		procDeleteObject.Call(ii.Mask)
		procDeleteObject.Call(ii.Color)
	}
}

func CaptureScreen(width, quality int, format string) (Frame, error) {
	sw, sh, err := screenSize()
	if err != nil {
		return Frame{}, err
	}
	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		return Frame{}, fmt.Errorf("ekran bağlamı alınamadı")
	}
	defer procReleaseDC.Call(0, screen)
	mem, _, _ := procCreateDC.Call(screen)
	if mem == 0 {
		return Frame{}, fmt.Errorf("ekran bellek bağlamı oluşturulamadı")
	}
	defer procDeleteDC.Call(mem)
	hdr := bitmapInfoHeader{Size: uint32(unsafe.Sizeof(bitmapInfoHeader{})), Width: sw, Height: -sh, Planes: 1, BitCount: 32}
	var bits unsafe.Pointer
	bmp, _, _ := procCreateDIB.Call(screen, uintptr(unsafe.Pointer(&hdr)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return Frame{}, fmt.Errorf("ekran belleği ayrılamadı")
	}
	defer procDeleteObject.Call(bmp)
	old, _, _ := procSelectObject.Call(mem, bmp)
	defer procSelectObject.Call(mem, old)
	if ok, _, _ := procBitBlt.Call(mem, 0, 0, uintptr(sw), uintptr(sh), screen, 0, 0, srcCopy|captureBlt); ok == 0 {
		return Frame{}, fmt.Errorf("ekran yakalanamadı (kilit ekranı veya yönetici penceresi açık olabilir)")
	}
	drawCursor(mem)
	img := image.NewRGBA(image.Rect(0, 0, int(sw), int(sh)))
	pix := unsafe.Slice((*byte)(bits), len(img.Pix))
	for i := 0; i < len(pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = pix[i+2], pix[i+1], pix[i], 255
	}
	return newFrame(img, width, quality, format)
}

func vkEvent(vk uint16, up bool) keyInput {
	var flags uint32
	if up {
		flags |= keyUp
	}
	if isExtendedKey(vk) {
		flags |= keyExtended
	}
	return keyInput{Type: 1, Ki: keybdInput{Vk: vk, Flags: flags}}
}

func sendKeys(in []keyInput) error {
	if len(in) == 0 {
		return nil
	}
	n, _, _ := procSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	if int(n) != len(in) {
		return fmt.Errorf("tuş gönderilemedi (etkin pencere yönetici yetkisiyle çalışıyor olabilir)")
	}
	return nil
}

func KeyPress(key string, modifiers []string) (string, error) {
	mods, vk, char, err := parseKeySpec(key, modifiers)
	if err != nil {
		return "", err
	}
	if char != 0 {
		raw, _, _ := procVkKeyScan.Call(uintptr(char))
		code := int16(raw)
		if code == -1 {
			if len(mods) > 0 {
				return "", fmt.Errorf("bilinmeyen tuş")
			}
			_, err := TypeText(string(char))
			return "Tuş gönderildi.", err
		}
		vk = uint16(code & 0xFF)
		for bit, m := range []uint16{vkShift, vkControl, vkMenu} {
			if (code>>8)&(1<<bit) != 0 && !slices.Contains(mods, m) {
				mods = append(mods, m)
			}
		}
	}
	var in []keyInput
	for _, m := range mods {
		in = append(in, vkEvent(m, false))
	}
	in = append(in, vkEvent(vk, false), vkEvent(vk, true))
	for i := len(mods) - 1; i >= 0; i-- {
		in = append(in, vkEvent(mods[i], true))
	}
	if err := sendKeys(in); err != nil {
		return "", err
	}
	return "Tuş gönderildi.", nil
}

func TypeText(text string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("metin gerekli")
	}
	if len([]rune(text)) > 20000 {
		return "", fmt.Errorf("metin çok uzun (en fazla 20000 karakter)")
	}
	var batch []keyInput
	count := 0
	flush := func() error {
		if len(batch) == 0 {
			count = 0
			return nil
		}
		err := sendKeys(batch)
		batch, count = batch[:0], 0
		time.Sleep(3 * time.Millisecond)
		return err
	}
	for _, r := range strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text) {
		switch {
		case r == '\n':
			batch = append(batch, vkEvent(vkReturn, false), vkEvent(vkReturn, true))
		case r == '\t':
			batch = append(batch, vkEvent(vkTab, false), vkEvent(vkTab, true))
		case r < 0x20 || r == 0x7F:
			continue
		default:
			for _, u := range utf16.Encode([]rune{r}) {
				batch = append(batch,
					keyInput{Type: 1, Ki: keybdInput{Scan: u, Flags: keyUnicode}},
					keyInput{Type: 1, Ki: keybdInput{Scan: u, Flags: keyUnicode | keyUp}})
			}
		}
		count++
		if count == 32 {
			if err := flush(); err != nil {
				return "", err
			}
		}
	}
	if err := flush(); err != nil {
		return "", err
	}
	return "Metin etkin uygulamaya yazıldı.", nil
}
