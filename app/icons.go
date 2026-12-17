package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	_ "image/jpeg"
)

func cmdIcons(args []string) int {
	logo := filepath.Join("frontend", "athena-logo.png")
	out := filepath.Join("builds", "assets")
	for i := 0; i < len(args); i++ {
		if args[i] == "--logo" && i+1 < len(args) {
			logo = args[i+1]
			i++
		} else if strings.HasPrefix(args[i], "--logo=") {
			logo = strings.TrimPrefix(args[i], "--logo=")
		} else if args[i] == "--out" && i+1 < len(args) {
			out = args[i+1]
			i++
		} else if strings.HasPrefix(args[i], "--out=") {
			out = strings.TrimPrefix(args[i], "--out=")
		}
	}
	root, code := mustRoot()
	if code != 0 {
		return code
	}
	if !filepath.IsAbs(logo) {
		logo = filepath.Join(root, logo)
	}
	if !filepath.IsAbs(out) {
		out = filepath.Join(root, out)
	}
	ico, pngPath, icns, err := buildIcons(logo, out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ikon uretilemedi: "+err.Error())
		return 1
	}
	fmt.Println("ico:  " + ico)
	fmt.Println("png:  " + pngPath)
	fmt.Println("icns: " + icns)
	return 0
}

func loadSquareLogo(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	w := b.Dx()
	h := b.Dy()
	side := w
	if h < w {
		side = h
	}
	ox := b.Min.X + (w-side)/2
	oy := b.Min.Y + (h-side)/2
	dst := image.NewRGBA(image.Rect(0, 0, side, side))
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			dst.Set(x, y, src.At(ox+x, oy+y))
		}
	}
	return dst, nil
}

func resizeBilinear(src image.Image, size int) *image.RGBA {
	b := src.Bounds()
	sw := b.Dx()
	sh := b.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	xr := float64(sw) / float64(size)
	yr := float64(sh) / float64(size)
	for y := 0; y < size; y++ {
		sy := (float64(y)+0.5)*yr - 0.5
		y0 := int(sy)
		fy := sy - float64(y0)
		if y0 < 0 {
			y0 = 0
			fy = 0
		}
		y1 := y0 + 1
		if y1 >= sh {
			y1 = sh - 1
		}
		for x := 0; x < size; x++ {
			sx := (float64(x)+0.5)*xr - 0.5
			x0 := int(sx)
			fx := sx - float64(x0)
			if x0 < 0 {
				x0 = 0
				fx = 0
			}
			x1 := x0 + 1
			if x1 >= sw {
				x1 = sw - 1
			}
			r00, g00, b00, a00 := src.At(b.Min.X+x0, b.Min.Y+y0).RGBA()
			r10, g10, b10, a10 := src.At(b.Min.X+x1, b.Min.Y+y0).RGBA()
			r01, g01, b01, a01 := src.At(b.Min.X+x0, b.Min.Y+y1).RGBA()
			r11, g11, b11, a11 := src.At(b.Min.X+x1, b.Min.Y+y1).RGBA()
			lerp := func(c00, c10, c01, c11 uint32) uint32 {
				top := float64(c00)*(1-fx) + float64(c10)*fx
				bot := float64(c01)*(1-fx) + float64(c11)*fx
				return uint32(top*(1-fy) + bot*fy)
			}
			rr := lerp(r00, r10, r01, r11)
			gg := lerp(g00, g10, g01, g11)
			bb := lerp(b00, b10, b01, b11)
			aa := lerp(a00, a10, a01, a11)
			dst.Set(x, y, &rgbaHigh{rr, gg, bb, aa})
		}
	}
	return dst
}

type rgbaHigh struct {
	r, g, b, a uint32
}

func (c *rgbaHigh) RGBA() (uint32, uint32, uint32, uint32) {
	return c.r, c.g, c.b, c.a
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeICO(path string, sizes []int, imgs map[int][]byte) error {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(sizes)))
	offset := 6 + 16*len(sizes)
	for _, s := range sizes {
		w := s
		if w >= 256 {
			w = 0
		}
		_ = buf.WriteByte(byte(w))
		_ = buf.WriteByte(byte(w))
		_ = buf.WriteByte(0)
		_ = buf.WriteByte(0)
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(32))
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(imgs[s])))
		_ = binary.Write(&buf, binary.LittleEndian, uint32(offset))
		offset += len(imgs[s])
	}
	for _, s := range sizes {
		buf.Write(imgs[s])
	}
	return os.WriteFile(path, buf.Bytes(), 0644)
}

func writeICNS(path string, entries []icnsEntry) error {
	var buf bytes.Buffer
	buf.WriteString("icns")
	_ = binary.Write(&buf, binary.BigEndian, uint32(0))
	for _, e := range entries {
		buf.WriteString(e.kind)
		_ = binary.Write(&buf, binary.BigEndian, uint32(8+len(e.data)))
		buf.Write(e.data)
	}
	out := buf.Bytes()
	binary.BigEndian.PutUint32(out[4:8], uint32(len(out)))
	return os.WriteFile(path, out, 0644)
}

type icnsEntry struct {
	kind string
	data []byte
}

func buildIcons(logoPath, outDir string) (string, string, string, error) {
	src, err := loadSquareLogo(logoPath)
	if err != nil {
		return "", "", "", err
	}
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return "", "", "", err
	}
	icoSizes := []int{16, 32, 48, 64, 128, 256}
	icoImgs := map[int][]byte{}
	for _, s := range icoSizes {
		pngBytes, err := encodePNG(resizeBilinear(src, s))
		if err != nil {
			return "", "", "", err
		}
		icoImgs[s] = pngBytes
	}
	icoPath := filepath.Join(outDir, "athena.ico")
	if err := writeICO(icoPath, icoSizes, icoImgs); err != nil {
		return "", "", "", err
	}
	png256, err := encodePNG(resizeBilinear(src, 256))
	if err != nil {
		return "", "", "", err
	}
	pngPath := filepath.Join(outDir, "athena.png")
	if err := os.WriteFile(pngPath, png256, 0644); err != nil {
		return "", "", "", err
	}
	png512, err := encodePNG(resizeBilinear(src, 512))
	if err != nil {
		return "", "", "", err
	}
	pngBig := filepath.Join(outDir, "athena-512.png")
	if err := os.WriteFile(pngBig, png512, 0644); err != nil {
		return "", "", "", err
	}
	icnsKinds := []struct {
		kind string
		size int
	}{
		{"ic04", 16}, {"ic05", 32}, {"ic07", 128}, {"ic08", 256}, {"ic09", 512},
	}
	var icnsEntries []icnsEntry
	for _, k := range icnsKinds {
		pngBytes, err := encodePNG(resizeBilinear(src, k.size))
		if err != nil {
			return "", "", "", err
		}
		icnsEntries = append(icnsEntries, icnsEntry{kind: k.kind, data: pngBytes})
	}
	icnsPath := filepath.Join(outDir, "athena.icns")
	if err := writeICNS(icnsPath, icnsEntries); err != nil {
		return "", "", "", err
	}
	return icoPath, pngPath, icnsPath, nil
}
