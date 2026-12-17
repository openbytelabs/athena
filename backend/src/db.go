package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	_ "modernc.org/sqlite"
)

func writableDir(d string) bool {
	if err := os.MkdirAll(d, 0755); err != nil {
		return false
	}
	f, err := os.CreateTemp(d, ".w")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

func userDataDir() string {
	if v := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); v != "" && runtime.GOOS == "linux" {
		return filepath.Join(v, "athena")
	}
	if runtime.GOOS == "linux" {
		if h, err := os.UserHomeDir(); err == nil && h != "" {
			return filepath.Join(h, ".local", "share", "athena")
		}
		return ""
	}
	if d, err := os.UserConfigDir(); err == nil && d != "" {
		return filepath.Join(d, "Athena")
	}
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		return filepath.Join(h, ".athena")
	}
	return ""
}

func dataDir() string {
	if v := strings.TrimSpace(os.Getenv("ATHENA_DATA_DIR")); v != "" {
		if writableDir(v) {
			return v
		}
	}
	if _, err := os.Stat("data"); err == nil {
		if abs, err := filepath.Abs("data"); err == nil {
			return abs
		}
		return "data"
	}
	if exe, err := os.Executable(); err == nil {
		d := filepath.Join(filepath.Dir(exe), "data")
		if writableDir(d) {
			return d
		}
	}
	if u := userDataDir(); u != "" && writableDir(u) {
		return u
	}
	_ = os.MkdirAll("data", 0755)
	if abs, err := filepath.Abs("data"); err == nil {
		return abs
	}
	return "data"
}

func OpenDB() (*sql.DB, string, error) {
	dir := dataDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "athena.db"))
	if err != nil {
		return nil, "", err
	}
	db.SetMaxOpenConns(1)
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS sessions (id TEXT PRIMARY KEY, messages TEXT NOT NULL, updated INTEGER NOT NULL, folder TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE IF NOT EXISTS memory (id TEXT PRIMARY KEY, text TEXT NOT NULL, session TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS folders (id TEXT PRIMARY KEY, name TEXT NOT NULL, created_at INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS widgets (id TEXT PRIMARY KEY, type TEXT NOT NULL, title TEXT NOT NULL DEFAULT '', side TEXT NOT NULL DEFAULT 'left', config TEXT NOT NULL DEFAULT '{}', created_at INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS providers (id TEXT PRIMARY KEY, label TEXT NOT NULL DEFAULT '', type TEXT NOT NULL DEFAULT '', base_url TEXT NOT NULL DEFAULT '', model TEXT NOT NULL DEFAULT '', api_key TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS events (id TEXT PRIMARY KEY, title TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', at INTEGER NOT NULL, channel TEXT NOT NULL DEFAULT '', done INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS tasks (id TEXT PRIMARY KEY, cron TEXT NOT NULL DEFAULT '', prompt TEXT NOT NULL DEFAULT '', name TEXT NOT NULL DEFAULT '', channel TEXT NOT NULL DEFAULT '', kind TEXT NOT NULL DEFAULT '')`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			db.Close()
			return nil, "", err
		}
	}
	_, _ = db.Exec(`ALTER TABLE widgets ADD COLUMN side TEXT NOT NULL DEFAULT 'left'`)
	_, _ = db.Exec(`ALTER TABLE tasks ADD COLUMN kind TEXT NOT NULL DEFAULT ''`)
	_, _ = db.Exec(`ALTER TABLE tasks ADD COLUMN once INTEGER NOT NULL DEFAULT 0`)
	_, _ = db.Exec(`ALTER TABLE tasks ADD COLUMN at INTEGER NOT NULL DEFAULT 0`)
	return db, dir, nil
}

func tableEmpty(db *sql.DB, table string) bool {
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
		return true
	}
	return n == 0
}

func legacyPath(dir, name string) string {
	p := filepath.Join(dir, name)
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}
