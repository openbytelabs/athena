package main

import (
	"fmt"
	"os"
	"path/filepath"
)

const appVersion = "1.0.0"

func main() {
	if len(os.Args) < 2 {
		printUsage()
		return
	}
	code := 0
	switch os.Args[1] {
	case "run":
		code = cmdRun(os.Args[2:])
	case "build":
		code = cmdBuild(os.Args[2:])
	case "light":
		code = cmdLight(os.Args[2:])
	case "icons":
		code = cmdIcons(os.Args[2:])
	case "electron":
		code = cmdElectron(os.Args[2:])
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintln(os.Stderr, "bilinmeyen komut: "+os.Args[1])
		printUsage()
		code = 2
	}
	os.Exit(code)
}

func printUsage() {
	fmt.Println("Athena uygulama araci v" + appVersion)
	fmt.Println("")
	fmt.Println("kullanim:")
	fmt.Println("  go run ./app run                    frontend ve backend birlikte baslatir")
	fmt.Println("  go run ./app build                  bu bilgisayar icin masaustu uygulamasi derler")
	fmt.Println("  go run ./app build --target all     tum isletim sistemleri icin masaustu uygulamasi derler")
	fmt.Println("  go run ./app build --target windows-amd64")
	fmt.Println("  go run ./app build --target linux-amd64")
	fmt.Println("  go run ./app build --target linux-arm64")
	fmt.Println("  go run ./app build --target macos-arm64")
	fmt.Println("  go run ./app build --target macos-amd64")
	fmt.Println("  go run ./app light                  hafif tek-binary surumu derler (tarayicida acilir)")
	fmt.Println("  go run ./app light --target all     tum sistemler icin hafif surum derler")
	fmt.Println("  go run ./app icons                   logodan ikon uretir")
	fmt.Println("")
	fmt.Println("masaustu ciktilari: builds/macos, builds/linux, builds/windows")
	fmt.Println("hafif surum ciktilari: builds/light")
}

func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			if _, err := os.Stat(filepath.Join(dir, "frontend", "package.json")); err == nil {
				return dir, nil
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("proje kök dizini bulunamadı.")
		}
		dir = parent
	}
}

func mustRoot() (string, int) {
	root, err := repoRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return "", 1
	}
	return root, 0
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
