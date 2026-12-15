//go:build windows

package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

//go:embed ui/*
var uiAssets embed.FS

func findBrowser() string {
	cands := []string{
		`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe`,
	}
	for _, p := range cands {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	for _, name := range []string{"msedge.exe", "chrome.exe", "brave.exe"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

func sendJSON(w http.ResponseWriter, status int, v any) {
	b, _ := json.Marshal(v)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func readJSONBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	return dec.Decode(dst)
}

func main() {
	portFlag := flag.Int("port", 0, "bind port (0 = ephemeral)")
	noOpen := flag.Bool("no-open", false, "do not launch browser window")
	mockDir := flag.String("mock-dir", "", "optional override Deadlock directory for testing")
	flag.Parse()

	setProcessAUMID("ProjectSol.Installer")

	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)
	// Fallback when executed via `go run`
	if _, err := os.Stat(filepath.Join(exeDir, "files", "dl_midtown.vpk")); os.IsNotExist(err) {
		if wd, werr := os.Getwd(); werr == nil {
			if _, err2 := os.Stat(filepath.Join(wd, "files", "dl_midtown.vpk")); err2 == nil {
				exeDir = wd
			}
		}
	}

	localApp := os.Getenv("LOCALAPPDATA")
	if localApp == "" {
		localApp = os.TempDir()
	}
	appCacheDir := filepath.Join(localApp, "ProjectSolInstaller")
	_ = os.MkdirAll(appCacheDir, 0755)
	icoPath := filepath.Join(appCacheDir, "installer_icon_green.ico")
	if icoBytes, err := uiAssets.ReadFile("ui/favicon.ico"); err == nil {
		_ = os.WriteFile(icoPath, icoBytes, 0644)
	}

	var dirMu sync.RWMutex
	selectedDir := *mockDir
	if selectedDir == "" {
		if dirs := detectDeadlockDirs(""); len(dirs) > 0 {
			selectedDir = dirs[0]
		}
	}

	getDir := func() string {
		dirMu.RLock()
		defer dirMu.RUnlock()
		return selectedDir
	}
	setDir := func(p string) {
		dirMu.Lock()
		selectedDir = p
		dirMu.Unlock()
	}

	jm := newJobManager()
	var lastPing atomic.Int64
	lastPing.Store(time.Now().Unix())
	shutdownCh := make(chan struct{})
	var shutdownOnce sync.Once
	triggerShutdown := func() {
		shutdownOnce.Do(func() { close(shutdownCh) })
	}

	subUI, _ := fs.Sub(uiAssets, "ui")
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		lastPing.Store(time.Now().Unix())
		if r.URL.Path == "/" {
			r.URL.Path = "/index.html"
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		data, err := fs.ReadFile(subUI, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		switch filepath.Ext(name) {
		case ".html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
		case ".css":
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
		case ".js":
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
		case ".png":
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Cache-Control", "max-age=86400")
		case ".ico":
			w.Header().Set("Content-Type", "image/x-icon")
			w.Header().Set("Cache-Control", "max-age=86400")
		}
		_, _ = w.Write(data)
	})

	mux.HandleFunc("/fonts/", func(w http.ResponseWriter, r *http.Request) {
		fn := filepath.Base(strings.TrimPrefix(r.URL.Path, "/fonts/"))
		if !strings.HasSuffix(fn, ".otf") && !strings.HasSuffix(fn, ".ttf") {
			http.NotFound(w, r)
			return
		}
		dlDir := getDir()
		if dlDir == "" {
			if dirs := detectDeadlockDirs(*mockDir); len(dirs) > 0 {
				dlDir = dirs[0]
			}
		}
		if dlDir == "" {
			http.NotFound(w, r)
			return
		}
		fp := filepath.Join(dlDir, "game", "citadel", "panorama", "fonts", fn)
		data, err := os.ReadFile(fp)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if strings.HasSuffix(fn, ".otf") {
			w.Header().Set("Content-Type", "font/otf")
		} else {
			w.Header().Set("Content-Type", "font/ttf")
		}
		w.Header().Set("Cache-Control", "max-age=86400")
		_, _ = w.Write(data)
	})

	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		lastPing.Store(time.Now().Unix())
		qDir := r.URL.Query().Get("dir")
		cur := getDir()
		if qDir != "" && isValidDeadlockDir(qDir) {
			cur = qDir
			setDir(qDir)
		}
		st := evaluateStatus(exeDir, cur, *mockDir)
		if cur == "" && st.DeadlockDir != "" {
			setDir(st.DeadlockDir)
		}
		sendJSON(w, 200, map[string]any{
			"status": st,
			"job":    jm.snapshot(),
		})
	})

	mux.HandleFunc("/api/job", func(w http.ResponseWriter, r *http.Request) {
		lastPing.Store(time.Now().Unix())
		sendJSON(w, 200, jm.snapshot())
	})

	mux.HandleFunc("/api/browse", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		chosen, err := browseFolderDialog(getDir())
		if err != nil {
			sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if chosen == "" {
			sendJSON(w, 200, map[string]any{"ok": false, "cancelled": true})
			return
		}
		// Allow choosing either Deadlock root or Deadlock\game\citadel
		cand := chosen
		if !isValidDeadlockDir(cand) {
			if strings.EqualFold(filepath.Base(cand), "citadel") {
				cand = filepath.Dir(filepath.Dir(cand))
			} else if strings.EqualFold(filepath.Base(cand), "game") {
				cand = filepath.Dir(cand)
			}
		}
		if !isValidDeadlockDir(cand) {
			sendJSON(w, 400, map[string]any{
				"ok":    false,
				"error": fmt.Sprintf("Not a valid Deadlock folder (missing game\\citadel\\gameinfo.gi): %s", chosen),
			})
			return
		}
		setDir(cand)
		sendJSON(w, 200, map[string]any{
			"ok":     true,
			"status": evaluateStatus(exeDir, cand, *mockDir),
		})
	})

	mux.HandleFunc("/api/set-dir", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		var body struct {
			Dir string `json:"dir"`
		}
		if err := readJSONBody(r, &body); err != nil {
			sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		cand := strings.TrimSpace(strings.Trim(body.Dir, `"`))
		if !isValidDeadlockDir(cand) {
			sendJSON(w, 400, map[string]any{"ok": false, "error": "Invalid Deadlock directory"})
			return
		}
		setDir(cand)
		sendJSON(w, 200, map[string]any{"ok": true, "status": evaluateStatus(exeDir, cand, *mockDir)})
	})

	mux.HandleFunc("/api/kill-deadlock", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		if err := killDeadlockProcesses(); err != nil {
			sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		sendJSON(w, 200, map[string]any{"ok": true, "status": evaluateStatus(exeDir, getDir(), *mockDir)})
	})

	mux.HandleFunc("/api/install", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		var body InstallOptions
		_ = readJSONBody(r, &body)
		if err := jm.startInstall(exeDir, *mockDir, getDir(), body); err != nil {
			sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		sendJSON(w, 200, map[string]any{"ok": true, "job": jm.snapshot()})
	})

	mux.HandleFunc("/api/resize", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		var body struct {
			Expanded bool `json:"expanded"`
		}
		_ = readJSONBody(r, &body)
		h := compactWinH
		if body.Expanded {
			h = expandedWinH
		}
		resizeAppWindow("Project Sol Installer", compactWinW, h)
		sendJSON(w, 200, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/install-deps", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		if err := jm.startDepsOnly(exeDir, *mockDir, getDir()); err != nil {
			sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		sendJSON(w, 200, map[string]any{"ok": true, "job": jm.snapshot()})
	})

	mux.HandleFunc("/api/uninstall", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		var body UninstallOptions
		_ = readJSONBody(r, &body)
		if err := jm.startUninstall(exeDir, *mockDir, getDir(), body); err != nil {
			sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		sendJSON(w, 200, map[string]any{"ok": true, "job": jm.snapshot()})
	})

	mux.HandleFunc("/api/verify", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		if err := jm.startVerify(exeDir, *mockDir, getDir()); err != nil {
			sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		sendJSON(w, 200, map[string]any{"ok": true, "job": jm.snapshot()})
	})

	mux.HandleFunc("/api/open", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		var body struct {
			Kind string `json:"kind"`
		}
		_ = readJSONBody(r, &body)
		dlDir := getDir()
		var target string
		switch body.Kind {
		case "deadlock_dir":
			target = dlDir
		case "addons_dir":
			if dlDir != "" {
				target = filepath.Join(dlDir, "game", "citadel", "addons")
				_ = os.MkdirAll(target, 0755)
			}
		case "steam_launch":
			target = "steam://rungameid/1422450"
		case "steam_verify":
			target = "steam://validate/1422450"
		default:
			sendJSON(w, 400, map[string]any{"ok": false, "error": "Unknown open target"})
			return
		}
		if target == "" {
			sendJSON(w, 400, map[string]any{"ok": false, "error": "Deadlock directory not set"})
			return
		}
		if err := shellExecute("open", target, "", "", 1); err != nil {
			sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		sendJSON(w, 200, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/elevate", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		if err := relaunchAsAdmin(); err != nil {
			sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		sendJSON(w, 200, map[string]any{"ok": true})
		go func() {
			time.Sleep(350 * time.Millisecond)
			triggerShutdown()
		}()
	})

	mux.HandleFunc("/api/heartbeat", func(w http.ResponseWriter, r *http.Request) {
		lastPing.Store(time.Now().Unix())
		sendJSON(w, 200, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/shutdown", func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, 200, map[string]any{"ok": true})
		go triggerShutdown()
	})

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *portFlag))
	if err != nil {
		os.Exit(1)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	url := fmt.Sprintf("http://127.0.0.1:%d/", port)

	srv := &http.Server{Handler: mux}
	go func() {
		_ = srv.Serve(ln)
	}()

	if !*noOpen {
		browser := findBrowser()
		var browserCmd *exec.Cmd
		if browser != "" {
			prof := filepath.Join(appCacheDir, "EdgeProfile")
			_ = os.MkdirAll(prof, 0755)
			winW, winH := getCompactWindowSize()
			browserCmd = exec.Command(
				browser,
				"--app="+url,
				"--user-data-dir="+prof,
				fmt.Sprintf("--window-size=%d,%d", winW, winH),
				"--new-window",
				"--no-first-run",
				"--disable-extensions",
				"--force-dark-mode",
				"--disable-background-timer-throttling",
				"--disable-backgrounding-occluded-windows",
				"--disable-renderer-backgrounding",
			)
			browserCmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: false}
			if err := browserCmd.Start(); err == nil {
				brandAppWindowAsync("Project Sol Installer", icoPath, shutdownCh)
			} else {
				_ = shellExecute("open", url, "", "", 1)
			}
		} else {
			_ = shellExecute("open", url, "", "", 1)
		}

		go func() {
			time.Sleep(8 * time.Second)
			sawWin := false
			t := time.NewTicker(2 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-shutdownCh:
					return
				case <-t.C:
					hwnds := findAppWindowHWNDs("Project Sol Installer")
					if len(hwnds) > 0 {
						sawWin = true
					}
					idle := time.Now().Unix() - lastPing.Load()
					if browser != "" {
						if sawWin && len(hwnds) == 0 && idle > 6 {
							triggerShutdown()
							return
						}
						if !sawWin && idle > 20 {
							triggerShutdown()
							return
						}
					} else if idle > 120 {
						triggerShutdown()
						return
					}
				}
			}
		}()
	}

	<-shutdownCh
	_ = srv.Close()
}
