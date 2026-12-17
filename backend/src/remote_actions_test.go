package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestControlPathBlocked(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("home directory unavailable")
	}
	blocked := []string{
		filepath.Join(home, ".ssh", "id_rsa"),
		filepath.Join(home, ".gnupg", "private-keys-v1.d"),
		filepath.Join(home, ".aws", "credentials"),
		filepath.Join(home, "Library", "Keychains", "login.keychain-db"),
		filepath.Join(home, ".config", "gcloud", "credentials.db"),
	}
	for _, path := range blocked {
		if !controlPathBlocked(path) {
			t.Errorf("expected %s to be protected", path)
		}
	}
	allowed := []string{
		home,
		filepath.Join(home, "Documents", "notes.txt"),
		filepath.Join(home, "AthenaAktarim", "photo.jpg"),
		filepath.Join(home, ".config", "athena", "settings.json"),
	}
	for _, path := range allowed {
		if controlPathBlocked(path) {
			t.Errorf("expected %s to be allowed", path)
		}
	}
}

func TestControlPathBlockedOutsideHome(t *testing.T) {
	outside := []string{"/etc/passwd", "/var/root", "/tmp/elsewhere"}
	for _, path := range outside {
		if !controlPathBlocked(path) {
			t.Errorf("expected %s to be protected", path)
		}
	}
}

func TestRemoteInt64(t *testing.T) {
	cases := map[any]int64{
		float64(42): int64(42),
		int64(7):    int64(7),
		3:           int64(3),
		"128":       int64(128),
		"":          int64(0),
		nil:         int64(0),
	}
	for in, want := range cases {
		if got := remoteInt64(in); got != want {
			t.Errorf("remoteInt64(%v) = %d, want %d", in, got, want)
		}
	}
}
