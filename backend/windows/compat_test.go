package windows

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"reflect"
	"testing"
	"unsafe"
)

func TestResizeAndFrame(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 2560, 1440))
	for i := range src.Pix {
		src.Pix[i] = 200
	}
	f, err := newFrame(src, 1333, 60, "jpeg")
	if err != nil {
		t.Fatal(err)
	}
	if f.ScreenW != 2560 || f.ScreenH != 1440 || f.FrameW != 1333 || f.FrameH != 750 {
		t.Fatalf("beklenmeyen boyutlar: %+v", f)
	}
	if d := float64(f.ScreenW)/float64(f.ScreenH) - float64(f.FrameW)/float64(f.FrameH); d > 0.01 || d < -0.01 {
		t.Fatalf("en/boy oranı bozuldu (oransal tıklama kayar): %v", d)
	}
	if img, err := jpeg.Decode(bytes.NewReader(f.Data)); err != nil || img.Bounds().Dx() != 1333 {
		t.Fatalf("jpeg çözülemedi: %v", err)
	}
	if out := resizeRGBA(src, 5000); out != src {
		t.Fatal("büyütme yapılmamalı")
	}
	two := image.NewRGBA(image.Rect(0, 0, 2, 2))
	two.SetRGBA(1, 1, color.RGBA{200, 200, 200, 255})
	if got := resizeRGBA(two, 1).RGBAAt(0, 0); got.R != 50 {
		t.Fatalf("ortalama 50 olmalı, gelen %v", got)
	}
}

func TestParseKeySpec(t *testing.T) {
	cases := []struct {
		key  string
		mods []string
		want []uint16
		vk   uint16
	}{
		{"enter", nil, nil, 0x0D},
		{"F5", nil, nil, 0x74},
		{"w", nil, nil, 'W'},
		{"W", nil, []uint16{vkShift}, 'W'},
		{"w", []string{"cmd"}, []uint16{vkControl}, 'W'},
		{"tab", []string{"cmd"}, []uint16{vkMenu}, vkTab},
		{"space", []string{"cmd"}, []uint16{vkWin}, 'S'},
		{"delete", []string{"alt", "ctrl"}, []uint16{vkControl, vkMenu}, 0x2E},
	}
	for _, c := range cases {
		mods, vk, _, err := parseKeySpec(c.key, c.mods)
		if err != nil || vk != c.vk || !reflect.DeepEqual(mods, c.want) {
			t.Fatalf("%s %v: mods=%v vk=%#x err=%v", c.key, c.mods, mods, vk, err)
		}
	}
	if _, _, ch, _ := parseKeySpec("/", nil); ch != '/' {
		t.Fatal("noktalama karakter olarak dönmeli")
	}
	for _, bad := range []string{"", "f13", "bilinmeyen"} {
		if _, _, _, err := parseKeySpec(bad, nil); err == nil {
			t.Fatalf("%q hata vermeli", bad)
		}
	}
	if _, _, _, err := parseKeySpec("a", []string{"hyper"}); err == nil {
		t.Fatal("geçersiz değiştirici hata vermeli")
	}
}

func TestKeyInputSize(t *testing.T) {
	want := uintptr(40)
	if unsafe.Sizeof(uintptr(0)) == 4 {
		want = 28
	}
	if got := unsafe.Sizeof(keyInput{}); got != want {
		t.Fatalf("keyInput boyutu %d, %d olmalı", got, want)
	}
}
