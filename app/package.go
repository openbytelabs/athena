package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

func zipFiles(zipPath string, files map[string]string) error {
	f, err := os.Create(zipPath)
	if err != nil {
		return err
	}
	w := zip.NewWriter(f)
	for name, src := range files {
		b, err := os.ReadFile(src)
		if err != nil {
			_ = w.Close()
			_ = f.Close()
			return err
		}
		fw, err := w.Create(name)
		if err != nil {
			_ = w.Close()
			_ = f.Close()
			return err
		}
		if _, err := fw.Write(b); err != nil {
			_ = w.Close()
			_ = f.Close()
			return err
		}
	}
	if err := w.Close(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func zipDir(zipPath, srcDir, prefix string) error {
	f, err := os.Create(zipPath)
	if err != nil {
		return err
	}
	w := zip.NewWriter(f)
	err = filepath.Walk(srcDir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		name := prefix + filepath.ToSlash(rel)
		if info.IsDir() {
			_, err := w.Create(name + "/")
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		fw, err := w.Create(name)
		if err != nil {
			return err
		}
		_, err = fw.Write(b)
		return err
	})
	if err != nil {
		_ = w.Close()
		_ = f.Close()
		return err
	}
	if err := w.Close(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func makeTarGz(files map[string]tarEntry) ([]byte, error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, e := range files {
		hdr := &tar.Header{
			Name:    name,
			Mode:    e.mode,
			Size:    int64(len(e.data)),
			ModTime: time.Unix(0, 0),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return nil, err
		}
		if _, err := tw.Write(e.data); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type tarEntry struct {
	mode int64
	data []byte
}

func writeAr(path string, members []arMember) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if _, err := f.WriteString("!<arch>\n"); err != nil {
		_ = f.Close()
		return err
	}
	for _, m := range members {
		header := fmt.Sprintf("%-16s%-12s%-6s%-6s%-8s%-10s`\n", m.name, "0", "0", "0", strconv.FormatInt(m.mode, 8), strconv.Itoa(len(m.data)))
		if len(header) != 60 {
			_ = f.Close()
			return errors.New("ar basligi hatali: " + m.name)
		}
		if _, err := f.WriteString(header); err != nil {
			_ = f.Close()
			return err
		}
		if _, err := f.Write(m.data); err != nil {
			_ = f.Close()
			return err
		}
		if len(m.data)%2 == 1 {
			if _, err := f.Write([]byte{'\n'}); err != nil {
				_ = f.Close()
				return err
			}
		}
	}
	return f.Close()
}

type arMember struct {
	name string
	mode int64
	data []byte
}

func dirSize(root string) int64 {
	var total int64
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func windowsLauncher() string {
	return "@echo off\r\nstart \"\" \"%~dp0athena.exe\" --app\r\n"
}

func packageWindows(buildsDir string, t buildTarget, binPath, icoPath string) error {
	exeOut := filepath.Join(buildsDir, "athena-"+t.name+".exe")
	if err := copyFile(binPath, exeOut, 0755); err != nil {
		return err
	}
	fmt.Println("exe: " + exeOut)
	batOut := filepath.Join(buildsDir, "Athena-"+t.name+".bat")
	if err := os.WriteFile(batOut, []byte(windowsLauncher()), 0644); err != nil {
		return err
	}
	zipOut := filepath.Join(buildsDir, "athena-"+t.name+".zip")
	files := map[string]string{"athena.exe": binPath, "Athena.bat": batOut}
	if fileExists(icoPath) {
		files["athena.ico"] = icoPath
	}
	if err := zipFiles(zipOut, files); err != nil {
		return err
	}
	fmt.Println("zip: " + zipOut)
	return nil
}

func packageLinux(buildsDir string, t buildTarget, binPath, pngPath string) error {
	bin, err := os.ReadFile(binPath)
	if err != nil {
		return err
	}
	icon, err := os.ReadFile(pngPath)
	if err != nil {
		return err
	}
	control := "Package: athena\nVersion: " + appVersion + "\nSection: utils\nPriority: optional\nArchitecture: " + t.goarch + "\nMaintainer: Project Athena <athena@localhost>\nDescription: Athena sesli ve yazili asistan\n Yerel calisan sesli ve yazili asistan. Arayuz ve arka uc tek pakettedir.\n"
	controlTar, err := makeTarGz(map[string]tarEntry{
		"control": {0644, []byte(control)},
	})
	if err != nil {
		return err
	}
	desktop := "[Desktop Entry]\nName=Athena\nComment=Athena sesli ve yazili asistan\nExec=/opt/athena/athena --app\nIcon=athena\nTerminal=false\nType=Application\nCategories=Utility;\nStartupWMClass=athena\n"
	dataTar, err := makeTarGz(map[string]tarEntry{
		"opt/athena/athena":                     {0755, bin},
		"usr/share/applications/athena.desktop": {0644, []byte(desktop)},
		"usr/share/pixmaps/athena.png":          {0644, icon},
	})
	if err != nil {
		return err
	}
	debOut := filepath.Join(buildsDir, "athena-"+t.name+".deb")
	if err := writeAr(debOut, []arMember{
		{"debian-binary", 0644, []byte("2.0\n")},
		{"control.tar.gz", 0644, controlTar},
		{"data.tar.gz", 0644, dataTar},
	}); err != nil {
		return err
	}
	fmt.Println("deb: " + debOut)
	return nil
}

func macWrapper() string {
	return "#!/bin/sh\nBIN_DIR=\"$(cd \"$(dirname \"$0\")\" && pwd)\"\nLOG_DIR=\"$HOME/Library/Logs/Athena\"\nmkdir -p \"$LOG_DIR\" 2>/dev/null\nif [ -z \"$ATHENA_DATA_DIR\" ]; then\nATHENA_DATA_DIR=\"$HOME/Library/Application Support/Athena\"\nfi\nexport ATHENA_DATA_DIR\ncd \"$HOME\" 2>/dev/null || cd /tmp\nexec \"$BIN_DIR/athena-bin\" --app \"$@\" >>\"$LOG_DIR/athena.log\" 2>&1\n"
}

func macInfoPlist() string {
	return "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n<plist version=\"1.0\">\n<dict>\n<key>CFBundleName</key><string>Athena</string>\n<key>CFBundleDisplayName</key><string>Athena</string>\n<key>CFBundleExecutable</key><string>Athena</string>\n<key>CFBundleIdentifier</key><string>com.projectathena.app</string>\n<key>CFBundleVersion</key><string>" + appVersion + "</string>\n<key>CFBundleShortVersionString</key><string>" + appVersion + "</string>\n<key>CFBundlePackageType</key><string>APPL</string>\n<key>CFBundleIconFile</key><string>icon</string>\n<key>LSMinimumSystemVersion</key><string>11.0</string>\n<key>NSHighResolutionCapable</key><true/>\n<key>LSUIElement</key><false/>\n</dict>\n</plist>\n"
}

func packageMac(buildsDir, stage string, t buildTarget, binPath, icnsPath string) error {
	bundle := filepath.Join(stage, "Athena.app")
	macOS := filepath.Join(bundle, "Contents", "MacOS")
	res := filepath.Join(bundle, "Contents", "Resources")
	if err := os.MkdirAll(macOS, 0755); err != nil {
		return err
	}
	if err := os.MkdirAll(res, 0755); err != nil {
		return err
	}
	if err := copyFile(binPath, filepath.Join(macOS, "athena-bin"), 0755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(macOS, "Athena"), []byte(macWrapper()), 0755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(bundle, "Contents", "Info.plist"), []byte(macInfoPlist()), 0644); err != nil {
		return err
	}
	if fileExists(icnsPath) {
		if err := copyFile(icnsPath, filepath.Join(res, "icon.icns"), 0644); err != nil {
			return err
		}
	}
	if _, err := exec.LookPath("codesign"); err == nil {
		cmd := exec.Command("codesign", "--sign", "-", "--force", "--deep", bundle)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
		fmt.Println("imzalandi: ad-hoc")
	}
	if _, err := exec.LookPath("hdiutil"); err == nil {
		dmgOut := filepath.Join(buildsDir, "Athena-"+t.name+".dmg")
		_ = os.Remove(dmgOut)
		cmd := exec.Command("hdiutil", "create", "-volname", "Athena", "-srcfolder", bundle, "-ov", "-format", "UDZO", dmgOut)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
		fmt.Println("dmg: " + dmgOut)
		return nil
	}
	zipOut := filepath.Join(buildsDir, "Athena-"+t.name+".zip")
	if err := zipDir(zipOut, bundle, "Athena.app/"); err != nil {
		return err
	}
	fmt.Println("zip: " + zipOut + " (hdiutil yok, dmg yerine zip uretildi)")
	return nil
}
