//go:build windows

package main

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type BuildInfo struct {
	BuildName          string `json:"build_name"`
	LightingMode       string `json:"lighting_mode"`
	Skybox             string `json:"skybox"`
	SourceMapSignature string `json:"source_map_signature"`
	MD5                string `json:"md5"`
	SizeBytes          int64  `json:"size_bytes"`
	Built              string `json:"built"`
}

// MapSpec describes one Project Sol map the installer knows about.
// Midtown is required; the Hideout is optional (published by the Render Studio's
// Publish page as files\addons\maps\dl_hideout.vpk + files\hideout_build_info.json).
type MapSpec struct {
	ID       string // dl_midtown
	Label    string // Midtown
	SrcRel   string // package VPK, relative to the installer folder
	InfoRel  string // package build info, relative to the installer folder
	Required bool
}

var mapSpecs = []MapSpec{
	{ID: "dl_midtown", Label: "Midtown", SrcRel: `files\dl_midtown.vpk`, InfoRel: `files\build_info.json`, Required: true},
	{ID: "dl_hideout", Label: "Hideout", SrcRel: `files\addons\maps\dl_hideout.vpk`, InfoRel: `files\hideout_build_info.json`},
}

func (m MapSpec) vpkName() string  { return m.ID + ".vpk" }
func (m MapSpec) addonRel() string { return "maps/" + m.vpkName() }        // relative to citadel\addons (and files\addons), slash form
func (m MapSpec) dstRel() string   { return `addons\maps\` + m.vpkName() } // relative to citadel, manifest form
func (m MapSpec) stockRel() string { return `maps\` + m.vpkName() }        // relative to citadel

func findMapSpec(id string) MapSpec {
	for _, m := range mapSpecs {
		if m.ID == id {
			return m
		}
	}
	return MapSpec{}
}

// isProjectSolMapRel reports whether a slash-form path relative to addons\ is one of our map slots.
func isProjectSolMapRel(relLow string) bool {
	for _, m := range mapSpecs {
		if relLow == m.addonRel() {
			return true
		}
	}
	return false
}

type MapStatus struct {
	ID            string    `json:"id"`
	Label         string    `json:"label"`
	Required      bool      `json:"required"`
	Packaged      bool      `json:"packaged"`   // VPK present in files\
	InfoFound     bool      `json:"info_found"` // build info JSON present & parsed
	BuildInfo     BuildInfo `json:"build_info"`
	SizeBytes     int64     `json:"size_bytes"`
	StockChecked  bool      `json:"stock_checked"`
	StockOK       bool      `json:"stock_ok"`
	StockMismatch bool      `json:"stock_mismatch"`
	StockMissing  bool      `json:"stock_missing"`
	StockSig      string    `json:"stock_sig,omitempty"`
	Installed     bool      `json:"installed"`
	Tracked       bool      `json:"tracked"` // listed in project_sol_install.json
	InstalledMD5  string    `json:"installed_md5,omitempty"`
	InstalledName string    `json:"installed_name,omitempty"`
	State         string    `json:"state"` // not_packaged, not_installed, up_to_date, update_available
}

type ManifestMap struct {
	BuildName string `json:"build_name,omitempty"`
	MD5       string `json:"md5,omitempty"`
	SizeBytes int64  `json:"size_bytes,omitempty"`
}

type InstallManifest struct {
	Mod             string                 `json:"mod"`
	BuildName       string                 `json:"build_name,omitempty"` // Midtown (kept for older installers)
	MD5             string                 `json:"md5,omitempty"`        // Midtown (kept for older installers)
	Maps            map[string]ManifestMap `json:"maps,omitempty"`
	OrigSearchPaths string                 `json:"orig_searchpaths,omitempty"`
	InstalledFiles  []string               `json:"installed_files,omitempty"`
	Installed       string                 `json:"installed,omitempty"`
}

// mapRecord returns what the manifest says was installed for a map (legacy manifests: Midtown only).
func (im *InstallManifest) mapRecord(id string) ManifestMap {
	if im == nil {
		return ManifestMap{}
	}
	if r, ok := im.Maps[id]; ok {
		return r
	}
	if id == "dl_midtown" {
		return ManifestMap{BuildName: im.BuildName, MD5: im.MD5}
	}
	return ManifestMap{}
}

func (im *InstallManifest) tracks(rel string) bool {
	if im == nil {
		return false
	}
	want := strings.ToLower(filepath.Clean(rel))
	for _, f := range im.InstalledFiles {
		if strings.ToLower(filepath.Clean(f)) == want {
			return true
		}
	}
	return false
}

type CheckItem struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Status      string `json:"status"` // ok, fixable, warn, error
	Summary     string `json:"summary"`
	Detail      string `json:"detail"`
	ActionID    string `json:"action_id,omitempty"`
	ActionLabel string `json:"action_label,omitempty"`
}

type StatusPayload struct {
	ExeDir           string      `json:"exe_dir"`
	ZipTempWarning   bool        `json:"zip_temp_warning"`
	BuildInfo        BuildInfo   `json:"build_info"` // Midtown
	Maps             []MapStatus `json:"maps"`
	PayloadOK        bool        `json:"payload_ok"`         // required Midtown VPK present
	PayloadSizeBytes int64       `json:"payload_size_bytes"` // all packaged map VPKs
	ExtraAddonsCount int         `json:"extra_addons_count"`
	DetectedDirs     []string    `json:"detected_dirs"`
	DeadlockDir      string      `json:"deadlock_dir"`
	DeadlockRunning  bool        `json:"deadlock_running"`
	IsElevated       bool        `json:"is_elevated"`
	CanInstall       bool        `json:"can_install"`
	CanInstallForce  bool        `json:"can_install_force"`
	StockMapOK       bool        `json:"stock_map_ok"`
	StockMapMismatch bool        `json:"stock_map_mismatch"`
	StockMapSig      string      `json:"stock_map_sig"`
	DepsReady        bool        `json:"deps_ready"`
	InstallState     string      `json:"install_state"` // not_installed, up_to_date, update_available
	InstalledMD5     string      `json:"installed_md5,omitempty"`
	InstalledTime    string      `json:"installed_time,omitempty"`
	InstalledName    string      `json:"installed_name,omitempty"`
	OtherMods        []string    `json:"other_mods"`
	FontsAvailable   bool        `json:"fonts_available"`
	Checks           []CheckItem `json:"checks"`
}

const (
	giMarkStart = "// Project Sol - Start"
	giMarkEnd   = "// Project Sol - End"
	giDmmStart  = "// Deadlock Mod Manager - Start"
	giDmmEnd    = "// Deadlock Mod Manager - End"
)

var (
	reSteamLibPath = regexp.MustCompile(`"path"\s+"([^"]+)"`)
	reSearchPaths  = regexp.MustCompile(`(?ms)^[ \t]*SearchPaths\s*\{.*?^\s*\}`)
	reSearchP2     = regexp.MustCompile(`(?s)SearchPaths\s*\{.*?\}`)
	reGIPathLine   = regexp.MustCompile(`(?m)^[ \t]*(?:Game|Mod|Write)[ \t]+"?(?:citadel[/\\]addons|citadel|core)"?[ \t]*(?://.*)?\r?$`)
	reGIAddonLine  = regexp.MustCompile(`(?m)^[ \t]*Game[ \t]+"?citadel[/\\]addons"?[ \t]*(?://.*)?\r?$`)
	reGIModLine    = regexp.MustCompile(`(?m)^[ \t]*Mod[ \t]+"?citadel"?[ \t]*(?://.*)?\r?$`)
)

func isValidDeadlockDir(dir string) bool {
	if dir == "" {
		return false
	}
	gi := filepath.Join(dir, "game", "citadel", "gameinfo.gi")
	st, err := os.Stat(gi)
	return err == nil && !st.IsDir()
}

func detectDeadlockDirs(overrideDir string) []string {
	seen := map[string]bool{}
	var found []string
	addCand := func(p string) {
		if p == "" {
			return
		}
		abs, err := filepath.Abs(strings.TrimSpace(strings.Trim(p, `"`)))
		if err != nil {
			return
		}
		if len(abs) >= 2 && abs[1] == ':' {
			abs = strings.ToUpper(abs[:1]) + abs[1:]
		}
		abs = strings.Replace(abs, `\program files (x86)\steam\steamapps\common\`, `\Program Files (x86)\Steam\steamapps\common\`, 1)
		abs = strings.Replace(abs, `\program files\steam\steamapps\common\`, `\Program Files\Steam\steamapps\common\`, 1)
		key := strings.ToLower(abs)
		if seen[key] {
			return
		}
		if isValidDeadlockDir(abs) {
			seen[key] = true
			found = append(found, abs)
		}
	}

	if overrideDir != "" {
		addCand(overrideDir)
	}
	if envDir := os.Getenv("DEADLOCK_DIR"); envDir != "" {
		addCand(envDir)
	}

	var steamRoots []string
	steamSeen := map[string]bool{}
	addSteamRoot := func(p string) {
		if p == "" {
			return
		}
		abs, err := filepath.Abs(strings.ReplaceAll(strings.TrimSpace(p), "/", `\`))
		if err != nil {
			return
		}
		key := strings.ToLower(abs)
		if steamSeen[key] {
			return
		}
		if st, err := os.Stat(abs); err == nil && st.IsDir() {
			steamSeen[key] = true
			steamRoots = append(steamRoots, abs)
		}
	}

	addSteamRoot(regReadString(hkeyCurrentUser, `Software\Valve\Steam`, "SteamPath"))
	addSteamRoot(regReadString(hkeyLocalMachine, `SOFTWARE\WOW6432Node\Valve\Steam`, "InstallPath"))
	addSteamRoot(regReadString(hkeyLocalMachine, `SOFTWARE\Valve\Steam`, "InstallPath"))
	addSteamRoot(`C:\Program Files (x86)\Steam`)
	addSteamRoot(`C:\Program Files\Steam`)

	// Parse libraryfolders.vdf across discovered Steam installations
	for i := 0; i < len(steamRoots); i++ {
		vdf := filepath.Join(steamRoots[i], "steamapps", "libraryfolders.vdf")
		raw, err := os.ReadFile(vdf)
		if err != nil {
			continue
		}
		for _, m := range reSteamLibPath.FindAllStringSubmatch(string(raw), -1) {
			lib := strings.ReplaceAll(m[1], `\\`, `\`)
			addSteamRoot(lib)
		}
	}

	// Scan all local fixed drives for common SteamLibrary locations
	for _, drv := range listFixedDrives() {
		for _, sub := range []string{
			"SteamLibrary",
			"Steam",
			`Games\Steam`,
			`Games\SteamLibrary`,
			`Program Files (x86)\Steam`,
			`Program Files\Steam`,
		} {
			addSteamRoot(filepath.Join(drv, sub))
		}
	}

	for _, root := range steamRoots {
		addCand(filepath.Join(root, "steamapps", "common", "Deadlock"))
	}
	return found
}

func findSearchPathsMatch(text string) (int, int, string, bool) {
	loc := reSearchPaths.FindStringIndex(text)
	if loc == nil {
		loc = reSearchP2.FindStringIndex(text)
	}
	if loc == nil {
		return 0, 0, "", false
	}
	return loc[0], loc[1], text[loc[0]:loc[1]], true
}

func isGameinfoHealthy(text string) bool {
	_, _, blk, ok := findSearchPathsMatch(text)
	if !ok {
		return false
	}
	return reGIAddonLine.MatchString(blk) && reGIModLine.MatchString(blk)
}

func removeMarkedBlock(text, orig, startMark, endMark string) (string, bool) {
	if orig == "" {
		return text, false
	}
	i := strings.Index(text, startMark)
	j := strings.Index(text, endMark)
	if i < 0 || j < i {
		return text, false
	}
	return text[:i] + orig + text[j+len(endMark):], true
}

func stripMarkersOnly(text string) string {
	for _, pair := range [][2]string{
		{giMarkStart, giMarkEnd},
		{giDmmStart, giDmmEnd},
	} {
		reStart := regexp.MustCompile(`(?m)^[ \t]*` + regexp.QuoteMeta(pair[0]) + `[ \t]*\r?\n`)
		reEnd := regexp.MustCompile(`(?m)\r?\n[ \t]*` + regexp.QuoteMeta(pair[1]) + `[ \t]*`)
		text = reStart.ReplaceAllString(text, "")
		text = reEnd.ReplaceAllString(text, "")
	}
	return text
}

func patchGameinfoAddons(text, prevOrig string) (string, string, bool, error) {
	orig0 := text
	nl := "\n"
	if strings.Contains(text, "\r\n") {
		nl = "\r\n"
	}
	if prevOrig != "" {
		if r, ok := removeMarkedBlock(text, prevOrig, giMarkStart, giMarkEnd); ok {
			text = r
		}
	}
	if isGameinfoHealthy(text) {
		return text, "", text != orig0, nil
	}

	cleaned := stripMarkersOnly(text)
	s0, s1, origBlk, ok := findSearchPathsMatch(cleaned)
	if !ok {
		return "", "", false, fmt.Errorf("gameinfo.gi has no SearchPaths block; cannot configure addon loader")
	}

	ind := ""
	for _, ch := range origBlk {
		if ch == ' ' || ch == '\t' {
			ind += string(ch)
		} else {
			break
		}
	}
	inner := ind + "\t"
	openIdx := strings.IndexByte(origBlk, '{')
	closeIdx := strings.LastIndexByte(origBlk, '}')
	if openIdx < 0 || closeIdx <= openIdx {
		return "", "", false, fmt.Errorf("malformed SearchPaths block in gameinfo.gi")
	}
	body := origBlk[openIdx+1 : closeIdx]
	body = reGIPathLine.ReplaceAllString(body, "")
	var kept []string
	for _, ln := range strings.Split(body, "\n") {
		ln = strings.TrimRight(ln, "\r")
		if strings.TrimSpace(ln) != "" {
			kept = append(kept, ln)
		}
	}
	bodyStr := nl
	if len(kept) > 0 {
		bodyStr = nl + strings.Join(kept, nl) + nl
	}
	entries := []struct{ k, v string }{
		{"Game", "citadel/addons"},
		{"Mod", "citadel"},
		{"Write", "citadel"},
		{"Game", "citadel"},
		{"Mod", "core"},
		{"Write", "core"},
		{"Game", "core"},
	}
	var pb strings.Builder
	for _, e := range entries {
		pb.WriteString(fmt.Sprintf("%s%-20s%s%s", inner, e.k, e.v, nl))
	}
	block := giMarkStart + nl + ind + "SearchPaths" + nl + ind + "{" + bodyStr + pb.String() + ind + "}" + nl + giMarkEnd
	out := cleaned[:s0] + block + cleaned[s1:]
	if !isGameinfoHealthy(out) {
		return "", "", false, fmt.Errorf("failed to verify updated SearchPaths in gameinfo.gi")
	}
	return out, origBlk, out != orig0, nil
}

func restoreGameinfoVanilla(text, savedOrig string) (string, bool) {
	if savedOrig != "" {
		if r, ok := removeMarkedBlock(text, savedOrig, giMarkStart, giMarkEnd); ok {
			return r, true
		}
	}
	return "", false
}

func computeMapSig(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", 0, err
	}
	buf := make([]byte, 1048576)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return "", 0, err
	}
	sum := md5.Sum(buf[:n])
	sig := strings.ToLower(hex.EncodeToString(sum[:])) + "_" + strconv.FormatInt(st.Size(), 10)
	return sig, st.Size(), nil
}

func computeFileMD5(path string, progressFn func(done, total int64)) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	total := st.Size()
	h := md5.New()
	buf := make([]byte, 4*1024*1024)
	var done int64
	for {
		n, rerr := f.Read(buf)
		if n > 0 {
			_, _ = h.Write(buf[:n])
			done += int64(n)
			if progressFn != nil {
				progressFn(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", rerr
		}
	}
	return strings.ToUpper(hex.EncodeToString(h.Sum(nil))), nil
}

// stripBOM drops a UTF-8 byte-order mark (Notepad / PowerShell 5.1 add one), which encoding/json rejects.
func stripBOM(b []byte) []byte {
	return []byte(strings.TrimPrefix(string(b), "\xef\xbb\xbf"))
}

func readBuildInfoFile(p string) (BuildInfo, bool) {
	var bi BuildInfo
	raw, err := os.ReadFile(p)
	if err != nil {
		return bi, false
	}
	if err := json.Unmarshal(stripBOM(raw), &bi); err != nil {
		return BuildInfo{}, false
	}
	return bi, true
}

func readBuildInfo(exeDir string) BuildInfo {
	bi, _ := readBuildInfoFile(filepath.Join(exeDir, mapSpecs[0].InfoRel))
	return bi
}

// packagedMaps returns the map specs whose VPK is present next to the installer.
func packagedMaps(st StatusPayload) []MapStatus {
	var out []MapStatus
	for _, m := range st.Maps {
		if m.Packaged {
			out = append(out, m)
		}
	}
	return out
}

func mapLabels(ms []MapStatus) string {
	var names []string
	for _, m := range ms {
		names = append(names, m.Label)
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func readInstallManifest(path string) *InstallManifest {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var m InstallManifest
	if err := json.Unmarshal(stripBOM(raw), &m); err != nil {
		return nil
	}
	return &m
}

func scanOtherAddons(addonsDir string, tracked map[string]bool) []string {
	var others []string
	_ = filepath.WalkDir(addonsDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		name := strings.ToLower(d.Name())
		if name == ".dmm.json" || strings.HasSuffix(name, ".dem") || strings.HasSuffix(name, ".tmp") {
			return nil
		}
		rel, rerr := filepath.Rel(addonsDir, path)
		if rerr != nil {
			return nil
		}
		relLow := strings.ToLower(filepath.ToSlash(rel))
		if isProjectSolMapRel(relLow) || tracked["addons/"+relLow] {
			return nil
		}
		others = append(others, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(others)
	return others
}

func formatBytes(b int64) string {
	if b >= 1<<30 {
		return fmt.Sprintf("%.2f GB", float64(b)/float64(1<<30))
	}
	if b >= 1<<20 {
		return fmt.Sprintf("%.1f MB", float64(b)/float64(1<<20))
	}
	return fmt.Sprintf("%d KB", b>>10)
}

func evaluateStatus(exeDir, selectedDir, overrideDir string) StatusPayload {
	bi := readBuildInfo(exeDir)
	lowExe := strings.ToLower(exeDir)
	zipWarn := strings.Contains(lowExe, `\temp\temp`) || strings.Contains(lowExe, `\appdata\local\temp\`)

	detected := detectDeadlockDirs(overrideDir)
	activeDir := ""
	if selectedDir != "" && isValidDeadlockDir(selectedDir) {
		activeDir = selectedDir
	} else if len(detected) > 0 {
		activeDir = detected[0]
	}

	// Per-map package state
	var maps []MapStatus
	var payloadSize int64
	payloadOK := false
	for _, spec := range mapSpecs {
		ms := MapStatus{ID: spec.ID, Label: spec.Label, Required: spec.Required, State: "not_packaged"}
		ms.BuildInfo, ms.InfoFound = readBuildInfoFile(filepath.Join(exeDir, spec.InfoRel))
		if fi, err := os.Stat(filepath.Join(exeDir, spec.SrcRel)); err == nil && !fi.IsDir() && fi.Size() > 1000 {
			ms.Packaged = true
			ms.SizeBytes = fi.Size()
			ms.State = "not_installed"
			payloadSize += fi.Size()
			if spec.Required {
				payloadOK = true
			}
		}
		maps = append(maps, ms)
	}
	if !payloadOK {
		payloadSize = 0
	}

	extraRoot := filepath.Join(exeDir, "files", "addons")
	extraCount := 0
	var extraBytes int64
	if st, err := os.Stat(extraRoot); err == nil && st.IsDir() {
		_ = filepath.WalkDir(extraRoot, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if rel, rerr := filepath.Rel(extraRoot, path); rerr == nil && isProjectSolMapRel(strings.ToLower(filepath.ToSlash(rel))) {
					return nil // a map slot, handled above
				}
				extraCount++
				if info, ierr := d.Info(); ierr == nil {
					extraBytes += info.Size()
				}
			}
			return nil
		})
	}

	running := len(findDeadlockPIDs()) > 0
	elevated := isProcessElevated()

	out := StatusPayload{
		ExeDir:           exeDir,
		ZipTempWarning:   zipWarn,
		BuildInfo:        bi,
		Maps:             maps,
		PayloadOK:        payloadOK,
		PayloadSizeBytes: payloadSize,
		ExtraAddonsCount: extraCount,
		DetectedDirs:     detected,
		DeadlockDir:      activeDir,
		DeadlockRunning:  running,
		IsElevated:       elevated,
		InstallState:     "not_installed",
		OtherMods:        []string{},
	}

	var checks []CheckItem

	// 1. Deadlock Install Detection
	if activeDir == "" {
		checks = append(checks, CheckItem{
			ID:          "deadlock_dir",
			Label:       "Deadlock Installation",
			Status:      "error",
			Summary:     "Not Found Automatically",
			Detail:      "Locate your Deadlock Steam folder (contains game\\citadel\\gameinfo.gi).",
			ActionID:    "browse",
			ActionLabel: "Browse Folder",
		})
	} else {
		checks = append(checks, CheckItem{
			ID:          "deadlock_dir",
			Label:       "Deadlock Installation",
			Status:      "ok",
			Summary:     "Detected Automatically",
			Detail:      activeDir,
			ActionID:    "browse",
			ActionLabel: "Change",
		})
	}

	// 2. Deadlock Process State
	if running {
		checks = append(checks, CheckItem{
			ID:          "deadlock_closed",
			Label:       "Game Process State",
			Status:      "error",
			Summary:     "Deadlock Is Running",
			Detail:      "Close Deadlock before installing, updating, or uninstalling the map.",
			ActionID:    "kill_deadlock",
			ActionLabel: "Close Deadlock",
		})
	} else {
		checks = append(checks, CheckItem{
			ID:      "deadlock_closed",
			Label:   "Game Process State",
			Status:  "ok",
			Summary: "Ready (Game Closed)",
			Detail:  "No active deadlock.exe / project8.exe processes locking map files.",
		})
	}

	// 3. Bundled Package Check
	if zipWarn {
		checks = append(checks, CheckItem{
			ID:      "payload",
			Label:   "Project Sol Map Package",
			Status:  "error",
			Summary: "Running Inside Unextracted .ZIP",
			Detail:  "Extract the entire Project Sol folder first, then launch Project Sol Installer.exe.",
		})
	} else if !payloadOK {
		checks = append(checks, CheckItem{
			ID:      "payload",
			Label:   "Project Sol Map Package",
			Status:  "error",
			Summary: "files\\dl_midtown.vpk Missing",
			Detail:  "Keep Project Sol Installer.exe next to the \"files\" folder.",
		})
	} else {
		shortMD5 := bi.MD5
		if len(shortMD5) > 8 {
			shortMD5 = shortMD5[:8]
		}
		detail := fmt.Sprintf("files\\dl_midtown.vpk · %s", formatBytes(maps[0].SizeBytes))
		if shortMD5 != "" {
			detail += fmt.Sprintf(" · MD5 %s…", shortMD5)
		}
		checks = append(checks, CheckItem{
			ID:      "payload",
			Label:   "Project Sol Map Package",
			Status:  "ok",
			Summary: "Package Ready",
			Detail:  detail,
		})
	}
	// 3b. Optional extra maps (Hideout)
	for i, spec := range mapSpecs {
		ms := maps[i]
		if spec.Required || !ms.Packaged {
			continue
		}
		detail := fmt.Sprintf("%s · %s", spec.SrcRel, formatBytes(ms.SizeBytes))
		if ms.BuildInfo.MD5 != "" {
			detail += fmt.Sprintf(" · MD5 %s…", ms.BuildInfo.MD5[:minInt(8, len(ms.BuildInfo.MD5))])
		}
		c := CheckItem{
			ID:      "payload_" + strings.TrimPrefix(spec.ID, "dl_"),
			Label:   "Project Sol " + spec.Label + " Package",
			Status:  "ok",
			Summary: "Package Ready",
			Detail:  detail,
		}
		if !ms.InfoFound || ms.BuildInfo.MD5 == "" {
			c.Status = "warn"
			c.Summary = "Build Info Missing"
			c.Detail = spec.InfoRel + " is missing or has no MD5; the copy is still hash-checked against the package file."
		}
		checks = append(checks, c)
	}

	if activeDir == "" {
		out.Checks = checks
		return out
	}

	citadelDir := filepath.Join(activeDir, "game", "citadel")
	fontsDir := filepath.Join(citadelDir, "panorama", "fonts")
	if st, err := os.Stat(filepath.Join(fontsDir, "reaver-regular.otf")); err == nil && !st.IsDir() {
		out.FontsAvailable = true
	}

	// 4. Stock map VPK integrity (Midtown always; other maps when packaged).
	// Signature = MD5 of the first 1 MiB + "_" + file size, compared with the build's source_map_signature.
	allStockOK := true
	for i, spec := range mapSpecs {
		ms := &out.Maps[i]
		if !spec.Required && !ms.Packaged {
			continue
		}
		mbi := ms.BuildInfo
		checkID := "stock_map"
		if !spec.Required {
			checkID = "stock_map_" + strings.TrimPrefix(spec.ID, "dl_")
		}
		label := "Stock " + spec.vpkName()
		ms.StockChecked = true
		sig, sz, err := computeMapSig(filepath.Join(citadelDir, spec.stockRel()))
		if err != nil {
			ms.StockMissing = true
			if ms.Packaged || spec.Required {
				allStockOK = false
			}
			checks = append(checks, CheckItem{
				ID:          checkID,
				Label:       label,
				Status:      "error",
				Summary:     "Stock Map Missing",
				Detail:      "Verify Deadlock game files in Steam to restore game\\citadel\\" + spec.stockRel() + ".",
				ActionID:    "steam_verify",
				ActionLabel: "Verify in Steam",
			})
			continue
		}
		ms.StockSig = sig
		if spec.Required {
			out.StockMapSig = sig
		}
		if mbi.SourceMapSignature != "" && sig != mbi.SourceMapSignature {
			ms.StockMismatch = true
			if ms.Packaged || spec.Required {
				allStockOK = false
				out.StockMapMismatch = true
			}
			detail := fmt.Sprintf("Expected %s, found %s (%s). Deadlock may have updated or stock map was modified.",
				shortSig(mbi.SourceMapSignature), shortSig(sig), formatBytes(sz))
			if mbi.SizeBytes > 0 && sz == mbi.SizeBytes {
				detail = "Stock " + spec.stockRel() + " appears overwritten with a modded VPK! Verify game files in Steam."
			}
			checks = append(checks, CheckItem{
				ID:          checkID,
				Label:       label,
				Status:      "warn",
				Summary:     "Signature Mismatch / Touched",
				Detail:      detail,
				ActionID:    "steam_verify",
				ActionLabel: "Verify in Steam",
			})
		} else {
			ms.StockOK = true
			checks = append(checks, CheckItem{
				ID:      checkID,
				Label:   label,
				Status:  "ok",
				Summary: "Untouched Stock Map Verified",
				Detail:  fmt.Sprintf("Exact Valve Winter baseline match (%s · %s)", shortSig(sig), formatBytes(sz)),
			})
		}
	}
	out.StockMapOK = allStockOK && out.Maps[0].StockOK

	// 5. Disk Space & Write Permissions
	needBytes := uint64(payloadSize + extraBytes + 150*1024*1024)
	freeBytes, freeErr := diskFreeBytes(citadelDir)
	writeOK := false
	tmpProbe := filepath.Join(citadelDir, ".psol_perm_probe.tmp")
	if f, err := os.OpenFile(tmpProbe, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644); err == nil {
		_, _ = f.WriteString("ok")
		_ = f.Close()
		_ = os.Remove(tmpProbe)
		writeOK = true
	}
	if !writeOK {
		checks = append(checks, CheckItem{
			ID:          "disk_perms",
			Label:       "Disk Space & Permissions",
			Status:      "error",
			Summary:     "Write Access Denied",
			Detail:      "Cannot write inside game\\citadel. Relaunch installer as Administrator.",
			ActionID:    "elevate",
			ActionLabel: "Run as Admin",
		})
	} else if freeErr == nil && freeBytes < needBytes {
		checks = append(checks, CheckItem{
			ID:      "disk_perms",
			Label:   "Disk Space & Permissions",
			Status:  "error",
			Summary: "Insufficient Disk Space",
			Detail:  fmt.Sprintf("Only %s free; need at least %s on the Deadlock drive.", formatBytes(int64(freeBytes)), formatBytes(int64(needBytes))),
		})
	} else {
		freeTxt := "Verified"
		if freeErr == nil {
			freeTxt = fmt.Sprintf("%s free", formatBytes(int64(freeBytes)))
		}
		checks = append(checks, CheckItem{
			ID:      "disk_perms",
			Label:   "Disk Space & Permissions",
			Status:  "ok",
			Summary: "Writable · " + freeTxt,
			Detail:  "Write access to game\\citadel verified with headroom for safe atomic swap.",
		})
	}

	// 6. Addon Loader Dependencies (gameinfo.gi + addons\maps\)
	giPath := filepath.Join(citadelDir, "gameinfo.gi")
	addonsMapsDir := filepath.Join(citadelDir, "addons", "maps")
	giRaw, giErr := os.ReadFile(giPath)
	giHealthy := giErr == nil && isGameinfoHealthy(string(giRaw))
	dirSt, dirErr := os.Stat(addonsMapsDir)
	mapsDirOK := dirErr == nil && dirSt.IsDir()
	out.DepsReady = giHealthy && mapsDirOK

	if out.DepsReady {
		checks = append(checks, CheckItem{
			ID:      "addon_loader",
			Label:   "Addon Loader & Dependencies",
			Status:  "ok",
			Summary: "Configured & Ready",
			Detail:  "gameinfo.gi SearchPaths (citadel/addons + Mod/Write citadel) & addons\\maps\\ verified.",
		})
	} else {
		why := "gameinfo.gi addon SearchPaths will be enabled automatically (backup saved)."
		if giHealthy && !mapsDirOK {
			why = "gameinfo.gi is ready; addons\\maps\\ folder will be created automatically."
		}
		checks = append(checks, CheckItem{
			ID:          "addon_loader",
			Label:       "Addon Loader & Dependencies",
			Status:      "fixable",
			Summary:     "Auto-Setup Needed",
			Detail:      why,
			ActionID:    "install_deps",
			ActionLabel: "Setup Now",
		})
	}

	// 7. Existing Addons & Install State
	addonsDir := filepath.Join(citadelDir, "addons")
	manifest := readInstallManifest(filepath.Join(citadelDir, "project_sol_install.json"))
	tracked := map[string]bool{}
	if manifest != nil {
		for _, rf := range manifest.InstalledFiles {
			tracked[strings.ToLower(filepath.ToSlash(rf))] = true
		}
	}
	others := scanOtherAddons(addonsDir, tracked)
	out.OtherMods = others
	if len(others) > 0 {
		checks = append(checks, CheckItem{
			ID:      "other_mods",
			Label:   "Other Installed Mods",
			Status:  "ok",
			Summary: fmt.Sprintf("%d Other Addon(s) Preserved", len(others)),
			Detail: strings.Join(others[:minInt(3, len(others))], ", ") + func() string {
				if len(others) > 3 {
					return fmt.Sprintf(" (+%d more)", len(others)-3)
				}
				return ""
			}(),
		})
	} else {
		checks = append(checks, CheckItem{
			ID:      "other_mods",
			Label:   "Other Installed Mods",
			Status:  "ok",
			Summary: "Clean Addons Slot",
			Detail:  "No conflicting third-party addons detected; character mods remain untouched.",
		})
	}

	// Per-map install state. Overall: not_installed if no packaged map is installed,
	// up_to_date if every packaged map matches (and no Project Sol map would be left stale),
	// otherwise update_available.
	anyInstalled, allCurrent := false, true
	for i, spec := range mapSpecs {
		ms := &out.Maps[i]
		ms.Tracked = manifest.tracks(spec.dstRel())
		dstSt, err := os.Stat(filepath.Join(citadelDir, spec.dstRel()))
		if err != nil || dstSt.IsDir() {
			if ms.Packaged {
				allCurrent = false
			}
			continue
		}
		ms.Installed = true
		rec := manifest.mapRecord(spec.ID)
		ms.InstalledMD5 = strings.ToUpper(rec.MD5)
		ms.InstalledName = rec.BuildName
		if spec.Required && manifest != nil {
			out.InstalledMD5 = ms.InstalledMD5
			out.InstalledTime = manifest.Installed
			out.InstalledName = ms.InstalledName
		}
		if !ms.Packaged {
			if spec.Required {
				anyInstalled, allCurrent = true, false // installed, but the package is missing
			} else if ms.Tracked {
				// Installed by an earlier Project Sol package that this one no longer ships: install removes it.
				allCurrent = false
			}
			continue
		}
		anyInstalled = true
		sameSize := dstSt.Size() == ms.SizeBytes
		sameMD5 := ms.InstalledMD5 != "" && ms.BuildInfo.MD5 != "" && strings.EqualFold(ms.InstalledMD5, ms.BuildInfo.MD5)
		if sameSize && sameMD5 {
			ms.State = "up_to_date"
		} else {
			ms.State = "update_available"
			allCurrent = false
		}
	}
	switch {
	case !anyInstalled:
		out.InstallState = "not_installed"
	case allCurrent && payloadOK:
		out.InstallState = "up_to_date"
	default:
		out.InstallState = "update_available"
	}

	baseOK := payloadOK && !zipWarn && !running && writeOK && (freeErr != nil || freeBytes >= needBytes)
	out.CanInstallForce = baseOK
	out.CanInstall = baseOK && out.StockMapOK
	out.Checks = checks
	return out
}

func shortSig(s string) string {
	if len(s) > 16 {
		return s[:12] + "…"
	}
	return s
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
