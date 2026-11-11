package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	wincompat "athena/backend/windows"
)

type Game struct {
	Store       string `json:"store"`
	ID          string `json:"id"`
	Title       string `json:"title"`
	CoverURL    string `json:"cover_url,omitempty"`
	InstallPath string `json:"install_path,omitempty"`
}

type StoreStatus struct {
	Installed bool   `json:"installed"`
	Path      string `json:"path,omitempty"`
	Hint      string `json:"hint,omitempty"`
}

type GamesStatus struct {
	Steam StoreStatus `json:"steam"`
	Epic  StoreStatus `json:"epic"`
}

type epicGame struct {
	Game
	ns  string
	cid string
}

var (
	acfManifestRe   = regexp.MustCompile(`^appmanifest_[0-9]+\.acf$`)
	steamVDFPathRe  = regexp.MustCompile(`"path"\s+"([^"]+)"`)
	steamAcFIDRe    = regexp.MustCompile(`"appid"\s+"([0-9]+)"`)
	steamAcFNameRe  = regexp.MustCompile(`"name"\s+"([^"]*)"`)
	steamAcFDirRe   = regexp.MustCompile(`"installdir"\s+"([^"]*)"`)
	epicAppNameRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,159}$`)
	epicDatSuffixRe = regexp.MustCompile(`(?i)[-_. ]*EGS$`)
	steamMaxGames   = 500
)

func validSteamID(id string) bool {
	if id == "" || len(id) > 12 {
		return false
	}
	for _, c := range id {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func validEpicID(id string) bool {
	return epicAppNameRe.MatchString(id)
}

var windowsDriveRe = regexp.MustCompile(`^[A-Za-z]:[\\/]|^\\\\`)

func okRootPath(p string) bool {
	if p == "" || p == "." {
		return false
	}
	if filepath.IsAbs(p) {
		return true
	}
	return windowsDriveRe.MatchString(p)
}

func cleanRoot(p string) string {
	p = filepath.Clean(strings.TrimSpace(strings.ReplaceAll(p, "\x00", "")))
	if okRootPath(p) {
		return p
	}
	return ""
}

func steamCandidates() []string {
	home, _ := os.UserHomeDir()
	out := []string{}
	if v := strings.TrimSpace(os.Getenv("ATHENA_STEAM_ROOT")); v != "" {
		out = append(out, v)
	}
	switch runtime.GOOS {
	case "windows":
		out = append(out,
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "Steam"),
			filepath.Join(os.Getenv("ProgramFiles"), "Steam"),
			filepath.Join(home, "Steam"),
		)
		if p := steamRootFromRegistry(); p != "" {
			out = append(out, p)
		}
	case "linux":
		out = append(out,
			filepath.Join(home, ".local", "share", "Steam"),
			filepath.Join(home, ".steam", "steam"),
			filepath.Join(home, ".steam"),
		)
	default:
		out = append(out,
			filepath.Join(home, "Library", "Application Support", "Steam"),
			filepath.Join("/Applications", "Steam.app"),
		)
	}
	return out
}

func steamRootFromRegistry() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "reg", "query", `HKCU\Software\Valve\Steam`, "/v", "SteamPath")
	wincompat.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	txt := strings.ReplaceAll(string(out), "\x00", "")
	for _, ln := range strings.Split(txt, "\n") {
		if !strings.Contains(ln, "SteamPath") || !strings.Contains(ln, "REG_SZ") {
			continue
		}
		parts := strings.SplitN(ln, "REG_SZ", 2)
		if len(parts) < 2 {
			continue
		}
		if p := cleanRoot(strings.TrimSpace(parts[1])); p != "" {
			return p
		}
	}
	return ""
}

func steamBinaryExists(root string) bool {
	switch runtime.GOOS {
	case "windows":
		_, err := os.Stat(filepath.Join(root, "steam.exe"))
		return err == nil
	case "darwin":
		if !strings.HasSuffix(root, ".app") {
			return false
		}
		_, err := os.Stat(root)
		return err == nil
	default:
		_, err := os.Stat(filepath.Join(root, "steam.sh"))
		return err == nil
	}
}

func localSteamApps(root string) []string {
	out := []string{}
	for _, n := range []string{"steamapps", "SteamApps"} {
		p := filepath.Join(root, n)
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			out = append(out, p)
			break
		}
	}
	return out
}

func steamAppsFromVDF(root string) []string {
	vdf := filepath.Join(root, "steamapps", "libraryfolders.vdf")
	if _, err := os.Stat(vdf); err != nil {
		vdf = filepath.Join(root, "SteamApps", "libraryfolders.vdf")
		if _, err := os.Stat(vdf); err != nil {
			return nil
		}
	}
	b, err := os.ReadFile(vdf)
	if err != nil {
		return nil
	}
	out := []string{}
	for _, m := range steamVDFPathRe.FindAllStringSubmatch(string(b), -1) {
		p := cleanRoot(strings.ReplaceAll(m[1], `\\`, `\`))
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func findSteam() (string, []string) {
	bin := ""
	var libs []string
	seen := map[string]bool{}
	add := func(d string) {
		d = strings.ToLower(strings.TrimSpace(d))
		if d != "" && !seen[d] {
			seen[d] = true
			libs = append(libs, d)
		}
	}
	for _, c := range steamCandidates() {
		root := cleanRoot(c)
		if root == "" {
			continue
		}
		if bin == "" && steamBinaryExists(root) {
			bin = root
		}
		for _, d := range localSteamApps(root) {
			add(d)
		}
		for _, d := range steamAppsFromVDF(root) {
			for _, s := range localSteamApps(d) {
				add(s)
			}
		}
	}
	if bin == "" && len(libs) > 0 {
		bin = filepath.Dir(libs[0])
	}
	return bin, libs
}

func steamState() (StoreStatus, []string) {
	root, libs := findSteam()
	st := StoreStatus{Installed: root != "" || len(libs) > 0, Path: root}
	if st.Installed && len(libs) == 0 {
		st.Hint = "Steam kurulu ama oyun arsivi bulunamadi."
	}
	return st, libs
}

func steamField(re *regexp.Regexp, path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	m := re.FindStringSubmatch(string(b))
	if len(m) < 2 {
		return ""
	}
	return strings.TrimSpace(m[1])
}

func steamGames(libs []string) []Game {
	out := []Game{}
	seen := map[string]bool{}
	for _, lib := range libs {
		entries, err := os.ReadDir(lib)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !acfManifestRe.MatchString(e.Name()) {
				continue
			}
			manifest := filepath.Join(lib, e.Name())
			id := steamField(steamAcFIDRe, manifest)
			name := steamField(steamAcFNameRe, manifest)
			dir := steamField(steamAcFDirRe, manifest)
			if id == "" || name == "" {
				continue
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			inst := ""
			if dir != "" {
				inst = filepath.Join(lib, "common", dir)
				if _, err := os.Stat(inst); err != nil {
					inst = ""
				}
			}
			out = append(out, Game{
				Store:       "steam",
				ID:          id,
				Title:       name,
				CoverURL:    steamCoverURL(id),
				InstallPath: inst,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	if len(out) > steamMaxGames {
		out = out[:steamMaxGames]
	}
	return out
}

func steamCoverURL(id string) string {
	return "https://cdn.cloudflare.steamstatic.com/steam/apps/" + id + "/header.jpg"
}

func epicCandidateManifestDirs() []string {
	home, _ := os.UserHomeDir()
	out := []string{}
	if v := strings.TrimSpace(os.Getenv("ATHENA_EPIC_ROOT")); v != "" {
		out = append(out, v)
	}
	switch runtime.GOOS {
	case "windows":
		pd := os.Getenv("ProgramData")
		if pd == "" {
			pd = `C:\ProgramData`
		}
		out = append(out, filepath.Join(pd, "Epic", "EpicGamesLauncher", "Data", "Manifests"))
	case "linux":
		out = append(out, filepath.Join(home, ".config", "Epic", "EpicGamesLauncher", "Data", "Manifests"))
	default:
		out = append(out,
			filepath.Join(home, "Library", "Application Support", "Epic", "EpicGamesLauncher", "Data", "Manifests"),
			filepath.Join("/Users", "Shared", "Library", "Application Support", "Epic", "EpicGamesLauncher", "Data", "Manifests"),
		)
	}
	return out
}

func epicLauncherPaths() []string {
	home, _ := os.UserHomeDir()
	out := []string{}
	switch runtime.GOOS {
	case "windows":
		out = append(out,
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "Epic Games", "Launcher", "Portal", "Binaries", "Win64", "EpicGamesLauncher.exe"),
			filepath.Join(os.Getenv("ProgramFiles"), "Epic Games", "Launcher", "Portal", "Binaries", "Win64", "EpicGamesLauncher.exe"),
		)
	case "linux":
		out = append(out,
			filepath.Join(home, "opt", "Epic Games Launcher"),
			filepath.Join(home, ".config", "Epic"),
		)
	default:
		out = append(out,
			filepath.Join("/Applications", "Epic Games Launcher.app"),
			filepath.Join(home, "Applications", "Epic Games Launcher.app"),
		)
	}
	return out
}

func epicDatPaths() []string {
	home, _ := os.UserHomeDir()
	out := []string{}
	switch runtime.GOOS {
	case "windows":
		pd := os.Getenv("ProgramData")
		if pd == "" {
			pd = `C:\ProgramData`
		}
		out = append(out, filepath.Join(pd, "Epic", "UnrealEngineLauncher", "LauncherInstalled.dat"))
	case "linux":
		out = append(out, filepath.Join(home, ".config", "Epic", "UnrealEngineLauncher", "LauncherInstalled.dat"))
	default:
		out = append(out,
			filepath.Join(home, "Library", "Application Support", "Epic", "UnrealEngineLauncher", "LauncherInstalled.dat"),
			filepath.Join("/Users", "Shared", "Library", "Application Support", "Epic", "UnrealEngineLauncher", "LauncherInstalled.dat"),
		)
	}
	return out
}

type epicManifest struct {
	DisplayName      string   `json:"DisplayName"`
	AppName          string   `json:"AppName"`
	MainGameAppName  string   `json:"MainGameAppName"`
	CatalogNamespace string   `json:"CatalogNamespace"`
	CatalogItemId    string   `json:"CatalogItemId"`
	InstallLocation  string   `json:"InstallLocation"`
	AppCategories    []string `json:"AppCategories"`
	IsApplication    *bool    `json:"bIsApplication"`
	IsHidden         *bool    `json:"bIsHidden"`
}

func epicIsGame(m epicManifest) bool {
	if strings.TrimSpace(m.DisplayName) == "" || strings.TrimSpace(m.AppName) == "" {
		return false
	}
	if m.IsApplication != nil && !*m.IsApplication {
		return false
	}
	if m.IsHidden != nil && *m.IsHidden {
		return false
	}
	return true
}

func epicManifestGames() []epicGame {
	out := []epicGame{}
	seen := map[string]bool{}
	for _, dir := range epicCandidateManifestDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".item") {
				continue
			}
			b, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			var m epicManifest
			if err := json.Unmarshal(b, &m); err != nil {
				continue
			}
			if !epicIsGame(m) {
				continue
			}
			appKey := strings.TrimSpace(m.MainGameAppName)
			if appKey == "" {
				appKey = strings.TrimSpace(m.AppName)
			}
			key := m.CatalogItemId
			if key == "" {
				key = appKey
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, epicGame{
				Game: Game{
					Store:       "epic",
					ID:          appKey,
					Title:       strings.TrimSpace(m.DisplayName),
					InstallPath: strings.TrimSpace(m.InstallLocation),
				},
				ns:  strings.TrimSpace(m.CatalogNamespace),
				cid: strings.TrimSpace(m.CatalogItemId),
			})
		}
	}
	return out
}

type epicLauncherDat struct {
	InstallationList []struct {
		InstallLocation string `json:"InstallLocation"`
		AppName         string `json:"AppName"`
	} `json:"InstallationList"`
}

func epicDatGames() []epicGame {
	out := []epicGame{}
	seen := map[string]bool{}
	for _, p := range epicDatPaths() {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var d epicLauncherDat
		if err := json.Unmarshal(b, &d); err != nil {
			continue
		}
		for _, e := range d.InstallationList {
			loc := strings.TrimSpace(e.InstallLocation)
			if loc == "" {
				continue
			}
			title := epicDatSuffixRe.ReplaceAllString(filepath.Base(strings.TrimRight(loc, "\\/")), "")
			if title == "" {
				continue
			}
			key := strings.ToLower(title)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, epicGame{Game: Game{Store: "epic", Title: title, InstallPath: loc}})
		}
	}
	return out
}

type epicKeyImage struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

type epicCatalogResp struct {
	Data struct {
		Catalog struct {
			CatalogItem struct {
				KeyImages []epicKeyImage `json:"keyImages"`
			} `json:"catalogItem"`
		} `json:"catalog"`
	} `json:"data"`
}

const epicCoverQuery = "query GameArt($namespace:String!,$id:String!){Catalog{catalogItem(namespace:$namespace,id:$id){keyImages{type url}}}}"

var epicCoverPreferred = []string{"DieselStoreFrontWide", "OfferImageWide", "OfferImageTall", "Thumbnail", "ProductLogo"}

type epicCoverEntry struct {
	url string
	at  time.Time
}

var (
	epicCoverMu    sync.Mutex
	epicCoverCache = map[string]epicCoverEntry{}
	epicCoverHTTP  = &http.Client{Timeout: 4 * time.Second}
)

func coverRank(t string) int {
	for i, p := range epicCoverPreferred {
		if p == t {
			return len(epicCoverPreferred) - i
		}
	}
	return -1
}

func fetchEpicCover(namespace, itemID string) string {
	enc, err := json.Marshal(map[string]any{
		"query": epicCoverQuery,
		"variables": map[string]string{
			"namespace": namespace,
			"id":        itemID,
		},
	})
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://store.epicgames.com/graphql", strings.NewReader(string(enc)))
	if err != nil {
		return ""
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, err := epicCoverHTTP.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 256<<10))
	if err != nil || res.StatusCode != http.StatusOK {
		return ""
	}
	var data epicCatalogResp
	if err := json.Unmarshal(b, &data); err != nil {
		return ""
	}
	best := ""
	bestScore := -1
	for _, img := range data.Data.Catalog.CatalogItem.KeyImages {
		u := strings.TrimSpace(img.URL)
		if u == "" || !strings.HasPrefix(u, "https://") {
			continue
		}
		if score := coverRank(img.Type); score > bestScore {
			best = u
			bestScore = score
		}
	}
	return best
}

func epicState(allowFetch bool) (StoreStatus, []Game) {
	games := epicManifestGames()
	if len(games) == 0 {
		games = epicDatGames()
	}
	launcher := ""
	for _, p := range epicLauncherPaths() {
		if _, err := os.Stat(p); err == nil {
			launcher = p
			break
		}
	}
	st := StoreStatus{Installed: launcher != "" || len(games) > 0, Path: launcher}
	if st.Installed && len(games) == 0 {
		st.Hint = "Epic Games Launcher kurulu ama yüklü oyun bulunamadı."
	}
	type coverJob struct {
		i   int
		ns  string
		cid string
	}
	var jobs []coverJob
	for i, g := range games {
		if g.ns == "" || g.cid == "" {
			continue
		}
		epicCoverMu.Lock()
		e, ok := epicCoverCache[g.ns+"|"+g.cid]
		epicCoverMu.Unlock()
		if ok {
			if e.url != "" {
				games[i].CoverURL = e.url
			}
			continue
		}
		if allowFetch {
			jobs = append(jobs, coverJob{i: i, ns: g.ns, cid: g.cid})
		}
	}
	if len(jobs) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		sem := make(chan struct{}, 8)
		var wg sync.WaitGroup
		for _, j := range jobs {
			j := j
			wg.Add(1)
			go func() {
				defer wg.Done()
				select {
				case sem <- struct{}{}:
				case <-ctx.Done():
					return
				}
				defer func() { <-sem }()
				u := fetchEpicCover(j.ns, j.cid)
				epicCoverMu.Lock()
				epicCoverCache[j.ns+"|"+j.cid] = epicCoverEntry{url: u, at: time.Now()}
				epicCoverMu.Unlock()
				if u != "" {
					games[j.i].CoverURL = u
				}
			}()
		}
		done := make(chan struct{})
		go func() {
			wg.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-ctx.Done():
		}
	}
	out := make([]Game, len(games))
	for i, g := range games {
		out[i] = g.Game
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	if len(out) > steamMaxGames {
		out = out[:steamMaxGames]
	}
	return st, out
}

func openProtocolURL(ctx context.Context, raw string) (string, error) {
	t := strings.TrimSpace(raw)
	if t == "" || len(t) > 300 {
		return "", fmt.Errorf("invalid protocol url")
	}
	u, err := url.Parse(t)
	if err != nil || len(u.Scheme) > 24 {
		return "", fmt.Errorf("invalid protocol url")
	}
	switch strings.ToLower(u.Scheme) {
	case "steam", "com.epicgames.launcher":
	default:
		return "", fmt.Errorf("unsupported protocol")
	}
	clean := u.String()
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", clean)
	case "linux":
		cmd = exec.Command("xdg-open", clean)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", clean)
	default:
		return "", fmt.Errorf("unsupported os")
	}
	wincompat.HideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return "", err
	}
	if err := cmd.Process.Release(); err != nil {
		return "", err
	}
	return clean, nil
}

func steamHintStatus(hint string) StoreStatus {
	return StoreStatus{Installed: true, Hint: hint}
}

func (s *Server) handleGamesStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, false) {
		return
	}
	ss, libs := steamState()
	status := GamesStatus{}
	if ss.Installed && len(steamGames(libs)) == 0 {
		status.Steam = steamHintStatus("Steam kurulu ama yüklü oyun bulunamadı.")
		status.Steam.Path = ss.Path
	} else {
		status.Steam = ss
	}
	es, games := epicState(false)
	if es.Installed && len(games) == 0 {
		es.Hint = "Epic Games Launcher kurulu ama yüklü oyun bulunamadı."
	}
	status.Epic = es
	writeJSON(w, 200, status)
}

func (s *Server) handleGames(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, false) {
		return
	}
	scope := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("store")))
	if scope != "" && scope != "steam" && scope != "epic" {
		writeErr(w, 400, "store must be steam or epic")
		return
	}
	games := []Game{}
	if scope == "" || scope == "steam" {
		ss, libs := steamState()
		games = append(games, steamGames(libs)...)
		_ = ss
	}
	if scope == "" || scope == "epic" {
		_, ep := epicState(true)
		games = append(games, ep...)
	}
	writeJSON(w, 200, map[string]any{"store": scope, "games": games})
}

func (s *Server) handleGamesLaunch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	var req struct {
		Store string `json:"store"`
		ID    string `json:"id"`
	}
	if !decodeJSON(w, r, 2<<10, &req) {
		return
	}
	store := strings.ToLower(strings.TrimSpace(req.Store))
	id := strings.TrimSpace(req.ID)
	var protocol string
	switch store {
	case "steam":
		if ss, _ := steamState(); !ss.Installed {
			writeErr(w, 409, "Steam bu bilgisayarda kurulu değil")
			return
		}
		if !validSteamID(id) {
			writeErr(w, 400, "invalid game id")
			return
		}
		protocol = "steam://rungameid/" + id
	case "epic":
		if es, _ := epicState(false); !es.Installed {
			writeErr(w, 409, "Epic Games Launcher bu bilgisayarda kurulu değil")
			return
		}
		if !validEpicID(id) {
			writeErr(w, 400, "invalid game id")
			return
		}
		protocol = "com.epicgames.launcher://apps/" + id + "?action=launch&silent=true"
	default:
		writeErr(w, 400, "store must be steam or epic")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	opened, err := openProtocolURL(ctx, protocol)
	if err != nil {
		s.log.Error("game launch failed", "store", store, "err", err)
		writeErr(w, 500, "launch failed")
		return
	}
	s.log.Info("game launched", "store", store, "id", id, "protocol", logClean(opened))
	writeJSON(w, 200, map[string]bool{"ok": true})
}
