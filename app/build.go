package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type buildTarget struct {
	name   string
	goos   string
	goarch string
	kind   string
}

func allTargets() []buildTarget {
	return []buildTarget{
		{"windows-amd64", "windows", "amd64", "windows"},
		{"linux-amd64", "linux", "amd64", "linux"},
		{"linux-arm64", "linux", "arm64", "linux"},
		{"macos-arm64", "darwin", "arm64", "macos"},
		{"macos-amd64", "darwin", "amd64", "macos"},
	}
}

func hostTarget() buildTarget {
	goos := runtime.GOOS
	name := goos + "-" + runtime.GOARCH
	kind := goos
	if goos == "darwin" {
		name = "macos-" + runtime.GOARCH
		kind = "macos"
	}
	return buildTarget{name, goos, runtime.GOARCH, kind}
}

func cmdBuild(args []string) int {
	return cmdElectron(args)
}

func cmdLight(args []string) int {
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
	var targets []buildTarget
	switch want {
	case "", "host":
		targets = []buildTarget{hostTarget()}
	case "all":
		targets = allTargets()
	default:
		found := false
		for _, t := range allTargets() {
			if t.name == want {
				targets = []buildTarget{t}
				found = true
			}
		}
		if !found {
			fmt.Fprintln(os.Stderr, "bilinmeyen hedef: "+want)
			return 2
		}
	}
	for _, tool := range []string{"go", "npm", "node"} {
		if _, err := exec.LookPath(tool); err != nil {
			fmt.Fprintln(os.Stderr, "gerekli arac bulunamadi: "+tool)
			return 1
		}
	}
	buildsRoot := filepath.Join(root, "builds")
	buildsDir := filepath.Join(buildsRoot, "light")
	if err := os.MkdirAll(buildsDir, 0755); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return 1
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
	assetsDir := filepath.Join(buildsRoot, "assets")
	icoPath, pngPath, icnsPath, err := buildIcons(filepath.Join(root, "frontend", "athena-logo.png"), assetsDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ikon uretilemedi: "+err.Error())
		return 1
	}
	for _, t := range targets {
		fmt.Println("hedef: " + t.name)
		if err := buildOne(root, buildsDir, t, icoPath, pngPath, icnsPath); err != nil {
			fmt.Fprintln(os.Stderr, t.name+" derlenemedi: "+err.Error())
			return 1
		}
	}
	fmt.Println("tamamlandi: " + buildsDir)
	return 0
}

func runCmd(dir string, env []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if env != nil {
		cmd.Env = env
	}
	return cmd.Run()
}

func frontendBuild(root string) error {
	front := filepath.Join(root, "frontend")
	if !dirExists(filepath.Join(front, "node_modules")) {
		fmt.Println("node_modules yok, npm ci calisiyor")
		if err := runCmd(front, nil, "npm", "ci"); err != nil {
			return err
		}
	}
	fmt.Println("vite derleniyor")
	return runCmd(front, nil, "npm", "run", "build")
}

func copyDir(src, dst string) error {
	if err := os.MkdirAll(dst, 0755); err != nil {
		return err
	}
	if st, err := os.Stat(src); err == nil {
		_ = os.Chmod(dst, st.Mode().Perm())
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		if e.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(s)
			if err != nil {
				return err
			}
			_ = os.Remove(d)
			if err := os.Symlink(target, d); err != nil {
				return err
			}
			continue
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		if e.IsDir() {
			if err := copyDir(s, d); err != nil {
				return err
			}
			if err := os.Chmod(d, info.Mode().Perm()); err != nil {
				return err
			}
			continue
		}
		b, err := os.ReadFile(s)
		if err != nil {
			return err
		}
		if err := os.WriteFile(d, b, info.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

func syncWebdist(root string) error {
	dst := filepath.Join(root, "backend", "src", "webdist")
	_ = os.RemoveAll(dst)
	return copyDir(filepath.Join(root, "frontend", "dist"), dst)
}

func buildOne(root, buildsDir string, t buildTarget, icoPath, pngPath, icnsPath string) error {
	stage := filepath.Join(buildsDir, ".stage", t.name)
	_ = os.RemoveAll(stage)
	if err := os.MkdirAll(stage, 0755); err != nil {
		return err
	}
	outDir := filepath.Join(buildsDir, t.kind)
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return err
	}
	binName := "athena"
	if t.goos == "windows" {
		binName = "athena.exe"
	}
	binPath := filepath.Join(stage, binName)
	env := append(os.Environ(), "GOOS="+t.goos, "GOARCH="+t.goarch, "CGO_ENABLED=0")
	ldflags := "-s -w"
	if t.goos == "windows" {
		ldflags = "-s -w -H windowsgui"
	}
	fmt.Println("go derleniyor: " + t.goos + "/" + t.goarch)
	if err := runCmd(filepath.Join(root, "backend", "src"), env, "go", "build", "-trimpath", "-ldflags", ldflags, "-o", binPath, "."); err != nil {
		return err
	}
	switch t.kind {
	case "windows":
		return packageWindows(outDir, t, binPath, icoPath)
	case "linux":
		return packageLinux(outDir, t, binPath, pngPath)
	case "macos":
		return packageMac(outDir, stage, t, binPath, icnsPath)
	}
	return errors.New("bilinmeyen tur: " + t.kind)
}
