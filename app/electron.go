package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type electronTarget struct {
	name   string
	goos   string
	goarch string
	args   []string
}

func electronTargets() []electronTarget {
	return []electronTarget{
		{"macos-arm64", "darwin", "arm64", []string{"--mac", "--arm64"}},
		{"macos-amd64", "darwin", "amd64", []string{"--mac", "--x64"}},
		{"windows-amd64", "windows", "amd64", []string{"--win", "--x64"}},
		{"linux-amd64", "linux", "amd64", []string{"--linux", "--x64"}},
		{"linux-arm64", "linux", "arm64", []string{"--linux", "--arm64"}},
	}
}

func hostElectronTarget() electronTarget {
	if runtime.GOOS == "darwin" {
		if runtime.GOARCH == "arm64" {
			return electronTarget{"macos-arm64", "darwin", "arm64", []string{"--mac", "--arm64"}}
		}
		return electronTarget{"macos-amd64", "darwin", "amd64", []string{"--mac", "--x64"}}
	}
	if runtime.GOOS == "windows" {
		return electronTarget{"windows-amd64", "windows", "amd64", []string{"--win", "--x64"}}
	}
	archArg := "--x64"
	if runtime.GOARCH == "arm64" {
		archArg = "--arm64"
	}
	return electronTarget{"linux-" + runtime.GOARCH, "linux", runtime.GOARCH, []string{"--linux", archArg}}
}

func cmdElectron(args []string) int {
	want := ""
	skipFrontend := false
	for i := 0; i < len(args); i++ {
		if args[i] == "--target" && i+1 < len(args) {
			want = args[i+1]
			i++
		} else if strings.HasPrefix(args[i], "--target=") {
			want = strings.TrimPrefix(args[i], "--target=")
		} else if args[i] == "--skip-frontend" {
			skipFrontend = true
		}
	}
	root, code := mustRoot()
	if code != 0 {
		return code
	}
	var targets []electronTarget
	switch want {
	case "", "host":
		targets = []electronTarget{hostElectronTarget()}
	case "all":
		targets = electronTargets()
	default:
		found := false
		for _, t := range electronTargets() {
			if t.name == want {
				targets = []electronTarget{t}
				found = true
			}
		}
		if !found {
			fmt.Fprintln(os.Stderr, "bilinmeyen hedef: "+want)
			return 2
		}
	}
	for _, tool := range []string{"go", "npm", "node", "npx"} {
		if _, err := exec.LookPath(tool); err != nil {
			fmt.Fprintln(os.Stderr, "gerekli arac bulunamadi: "+tool)
			return 1
		}
	}
	electronDir := filepath.Join(root, "electron")
	if !dirExists(filepath.Join(electronDir, "node_modules")) {
		fmt.Println("electron bagimliliklari kuruluyor")
		if err := runCmd(electronDir, nil, "npm", "install"); err != nil {
			fmt.Fprintln(os.Stderr, "npm install basarisiz: "+err.Error())
			return 1
		}
	}
	if !skipFrontend {
		if err := frontendBuild(root); err != nil {
			fmt.Fprintln(os.Stderr, "frontend derlenemedi: "+err.Error())
			return 1
		}
	}
	if err := syncWebdist(root); err != nil {
		fmt.Fprintln(os.Stderr, "webdist kopyalanamadi: "+err.Error())
		return 1
	}
	buildsDir := filepath.Join(root, "builds")
	assetsDir := filepath.Join(buildsDir, "assets")
	if _, _, _, err := buildIcons(filepath.Join(root, "frontend", "athena-logo.png"), assetsDir); err != nil {
		fmt.Fprintln(os.Stderr, "ikon uretilemedi: "+err.Error())
		return 1
	}
	for _, t := range targets {
		fmt.Println("electron hedef: " + t.name)
		if err := buildElectronOne(root, electronDir, t); err != nil {
			fmt.Fprintln(os.Stderr, t.name+" paketlenemedi: "+err.Error())
			return 1
		}
		if err := collectElectronArtifact(root, electronDir, t); err != nil {
			fmt.Fprintln(os.Stderr, t.name+" kopyalanamadi: "+err.Error())
			return 1
		}
	}
	fmt.Println("tamamlandi: " + buildsDir)
	return 0
}

func buildElectronOne(root, electronDir string, t electronTarget) error {
	binDir := filepath.Join(electronDir, "bin")
	_ = os.RemoveAll(binDir)
	if err := os.MkdirAll(binDir, 0755); err != nil {
		return err
	}
	binName := "athena"
	if t.goos == "windows" {
		binName = "athena.exe"
	}
	binPath := filepath.Join(binDir, binName)
	env := append(os.Environ(), "GOOS="+t.goos, "GOARCH="+t.goarch, "CGO_ENABLED=0")
	ldflags := "-s -w"
	if t.goos == "windows" {
		ldflags = "-s -w -H windowsgui"
	}
	fmt.Println("go derleniyor: " + t.goos + "/" + t.goarch)
	if err := runCmd(filepath.Join(root, "backend", "src"), env, "go", "build", "-trimpath", "-ldflags", ldflags, "-o", binPath, "."); err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(electronDir, "dist_electron")); err != nil {
		return err
	}
	builderArgs := append([]string{"electron-builder"}, t.args...)
	fmt.Println("paketleniyor: npx " + strings.Join(builderArgs[1:], " "))
	return runCmd(electronDir, nil, "npx", builderArgs...)
}

func collectElectronArtifact(root, electronDir string, t electronTarget) error {
	buildsDir := filepath.Join(root, "builds")
	kind := t.goos
	if kind == "darwin" {
		kind = "macos"
	}
	outBase := filepath.Join(buildsDir, kind)
	if err := os.MkdirAll(outBase, 0755); err != nil {
		return err
	}
	outDir := filepath.Join(electronDir, "dist_electron")
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return err
	}
	switch t.args[0] {
	case "--mac":
		archDir := "mac"
		if t.goarch == "arm64" {
			archDir = "mac-arm64"
		}
		var appBundle string
		check := func(dir string) string {
			inner, err := os.ReadDir(dir)
			if err != nil {
				return ""
			}
			for _, f := range inner {
				if f.IsDir() && strings.HasSuffix(f.Name(), ".app") {
					cand := filepath.Join(dir, f.Name())
					if _, err := os.Stat(filepath.Join(cand, "Contents", "MacOS")); err == nil {
						return cand
					}
				}
			}
			return ""
		}
		for _, dir := range []string{filepath.Join(outDir, archDir), filepath.Join(outDir, "mac-universal")} {
			if appBundle = check(dir); appBundle != "" {
				break
			}
		}
		if appBundle == "" {
			for _, e := range entries {
				if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || e.Name() == archDir || e.Name() == "mac-universal" {
					continue
				}
				if appBundle = check(filepath.Join(outDir, e.Name())); appBundle != "" {
					break
				}
			}
		}
		if appBundle == "" {
			return fmt.Errorf("mac paketi bulunamadi")
		}
		fmt.Println("kaynak: " + appBundle)
		if n := dirSize(appBundle); n < 50<<20 {
			return fmt.Errorf("kaynak paket cok kucuk")
		}
		if _, err := exec.LookPath("codesign"); err == nil {
			cmd := exec.Command("codesign", "--sign", "-", "--force", "--deep", "--identifier", "com.projectathena.app", "--requirements", `=designated => identifier "com.projectathena.app"`, appBundle)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			_ = cmd.Run()
			fmt.Println("imzalandi: ad-hoc (kalici izin kimligi)")
		}
		if _, err := exec.LookPath("hdiutil"); err == nil {
			stage, err := os.MkdirTemp("", "athena-dmg-")
			if err != nil {
				return err
			}
			defer os.RemoveAll(stage)
			if err := copyDir(appBundle, filepath.Join(stage, "Athena.app")); err != nil {
				return err
			}
			dst := filepath.Join(outBase, "Athena-"+t.name+".dmg")
			_ = os.Remove(dst)
			cmd := exec.Command("hdiutil", "create", "-volname", "Athena", "-srcfolder", stage, "-ov", "-format", "UDZO", dst)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if err := cmd.Run(); err != nil {
				return err
			}
			fmt.Println("dmg: " + dst)
			return nil
		}
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".dmg") {
				src := filepath.Join(outDir, e.Name())
				dst := filepath.Join(outBase, "Athena-"+t.name+".dmg")
				if err := copyFile(src, dst, 0644); err != nil {
					return err
				}
				fmt.Println("dmg: " + dst)
				return nil
			}
		}
		return fmt.Errorf("mac paketi bulunamadi")
	case "--win":
		for _, e := range entries {
			lower := strings.ToLower(e.Name())
			if strings.Contains(lower, "win") && (strings.HasSuffix(lower, ".zip") || strings.HasSuffix(lower, ".exe")) {
				src := filepath.Join(outDir, e.Name())
				ext := ".zip"
				if strings.HasSuffix(lower, ".exe") {
					ext = "-setup.exe"
				}
				dst := filepath.Join(outBase, "Athena-"+t.name+ext)
				if err := copyFile(src, dst, 0644); err != nil {
					return err
				}
				fmt.Println("win: " + dst)
				return nil
			}
		}
		return fmt.Errorf("windows paketi bulunamadi")
	default:
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".deb") {
				src := filepath.Join(outDir, e.Name())
				dst := filepath.Join(outBase, "athena-"+t.name+".deb")
				if err := copyFile(src, dst, 0644); err != nil {
					return err
				}
				fmt.Println("deb: " + dst)
				return nil
			}
		}
		return fmt.Errorf("linux paketi bulunamadi")
	}
}
