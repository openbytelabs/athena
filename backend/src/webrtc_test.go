package main

import (
	"bytes"
	"strings"
	"testing"
)

func nalBytes(marker byte) []byte {
	return []byte{0, 0, 0, 1, marker, 0x11, 0x22}
}

func auTypes(au []byte) []byte {
	var types []byte
	for i := 0; i+3 < len(au); i++ {
		if au[i] == 0 && au[i+1] == 0 && au[i+2] == 1 && i+3 < len(au) {
			types = append(types, au[i+3]&0x1f)
		} else if au[i] == 0 && au[i+1] == 0 && au[i+2] == 0 && i+3 < len(au) && au[i+3] == 1 {
			types = append(types, au[i+4]&0x1f)
			i += 3
		}
	}
	return types
}

func TestAnnexBSplitterGroupsAccessUnits(t *testing.T) {
	stream := bytes.Join([][]byte{
		nalBytes(0x09),
		nalBytes(0x67),
		nalBytes(0x68),
		nalBytes(0x65),
		nalBytes(0x09),
		nalBytes(0x41),
		nalBytes(0x09),
		nalBytes(0x67),
		nalBytes(0x68),
		nalBytes(0x65),
	}, nil)
	splitter := &annexBSplitter{}
	var aus [][]byte
	for _, chunk := range [][]byte{stream[:5], stream[5:17], stream[17:40], stream[40:]} {
		aus = append(aus, splitter.feed(chunk)...)
	}
	aus = append(aus, splitter.flush()...)
	if len(aus) != 3 {
		t.Fatalf("expected 3 access units, got %d", len(aus))
	}
	want := [][]byte{{9, 7, 8, 5}, {9, 1}, {9, 7, 8, 5}}
	for i, au := range aus {
		got := auTypes(au)
		if !bytes.Equal(got, want[i]) {
			t.Fatalf("au %d types %v, want %v", i, got, want[i])
		}
	}
}

func TestAnnexBSplitterKeepsBytesIntact(t *testing.T) {
	stream := bytes.Join([][]byte{nalBytes(0x67), nalBytes(0x68), nalBytes(0x65)}, nil)
	splitter := &annexBSplitter{}
	aus := splitter.feed(stream)
	aus = append(aus, splitter.flush()...)
	if len(aus) != 1 {
		t.Fatalf("expected 1 access unit, got %d", len(aus))
	}
	if bytes.Contains(aus[0], []byte{0x67, 0x11, 0x22, 0x00}) && !bytes.Contains(aus[0], stream[:3]) {
		t.Fatal("unexpected split")
	}
	joined := bytes.Join(splitter.cur, nil)
	if len(joined) != 0 {
		t.Fatalf("expected empty current au after flush, got %d bytes", len(joined))
	}
}

func TestCaptureArgsDarwin(t *testing.T) {
	args := captureArgs("darwin", "2", 1280)
	joined := strings.Join(args, " ")
	for _, want := range []string{"avfoundation", "2:none", "libx264", "zerolatency", "scale=1280:-2", "h264"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %q", want, joined)
		}
	}
}

func TestCaptureArgsWindowsAndLinux(t *testing.T) {
	win := strings.Join(captureArgs("windows", "", 960), " ")
	if !strings.Contains(win, "gdigrab") || !strings.Contains(win, "scale=960:-2") {
		t.Fatalf("unexpected windows args %q", win)
	}
	lin := strings.Join(captureArgs("linux", "", 1280), " ")
	if !strings.Contains(lin, "x11grab") {
		t.Fatalf("unexpected linux args %q", lin)
	}
	if captureArgs("unknown-os", "", 1280) != nil {
		t.Fatal("expected nil for unsupported os")
	}
}

func TestParseMacCaptureIndex(t *testing.T) {
	samples := []string{
		"[AVFoundation indev @ 0x123] [1] Capture screen 0\n[AVFoundation indev @ 0x123] [0] FaceTime Camera\n",
		"[avfoundation @ 0x55] [2] Capture screen 1 (1440x900)\n",
		"no devices here\n",
	}
	if got := parseMacCaptureIndex(samples[0]); got != "1" {
		t.Fatalf("sample0 got %q", got)
	}
	if got := parseMacCaptureIndex(samples[1]); got != "2" {
		t.Fatalf("sample1 got %q", got)
	}
	if got := parseMacCaptureIndex(samples[2]); got != "" {
		t.Fatalf("sample2 got %q", got)
	}
}
