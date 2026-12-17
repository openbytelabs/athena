//go:build !windows

package windows

import "fmt"

func Mouse(action string, x, y, dx, dy float64, delta int) (string, error) {
	return "", fmt.Errorf("fare kontrolü bu sistemde desteklenmiyor")
}

func ScreenInfo() (int, int, error) {
	return 0, 0, fmt.Errorf("ekran bilgisi bu sistemde desteklenmiyor")
}

func CaptureScreen(width, quality int, format string) (Frame, error) {
	return Frame{}, fmt.Errorf("ekran yakalama bu sistemde desteklenmiyor")
}

func KeyPress(key string, modifiers []string) (string, error) {
	return "", fmt.Errorf("klavye kontrolü bu sistemde desteklenmiyor")
}

func TypeText(text string) (string, error) {
	return "", fmt.Errorf("metin yazma bu sistemde desteklenmiyor")
}
