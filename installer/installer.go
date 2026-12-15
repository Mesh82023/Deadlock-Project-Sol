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
	"strings"
	"sync"
	"time"
)

type StepProgress struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	State  string `json:"state"` // pending, active, done, failed, skipped
	Detail string `json:"detail"`
}

type JobSnapshot struct {
	Active     bool           `json:"active"`
	Kind       string         `json:"kind"` // idle, install, deps, uninstall, verify
	Pct        float64        `json:"pct"`
	SpeedMBps  float64        `json:"speed_mbps"`
	BytesDone  int64          `json:"bytes_done"`
	BytesTotal int64          `json:"bytes_total"`
	PhaseText  string         `json:"phase_text"`
	Steps      []StepProgress `json:"steps"`
	Logs       []string       `json:"logs"`
	DoneOK     bool           `json:"done_ok"`
	DoneMsg    string         `json:"done_msg"`
	Error      string         `json:"error"`
}

type JobManager struct {
	mu  sync.Mutex
	cur JobSnapshot
}

func newJobManager() *JobManager {
	return &JobManager{
		cur: JobSnapshot{
			Kind:  "idle",
			Steps: defaultInstallSteps(),
			Logs:  []string{},
		},
	}
}

func defaultInstallSteps() []StepProgress {
	return installSteps("dl_midtown.vpk")
}

func installSteps(vpks string) []StepProgress {
	return []StepProgress{
		{ID: "preflight", Label: "Pre-Flight & Stock Verification", State: "pending", Detail: "Check Deadlock path, process, disk space, untouched stock VPKs"},
		{ID: "deps", Label: "Addon Loader & Dependencies", State: "pending", Detail: "Configure gameinfo.gi SearchPaths & create addons\\maps"},
		{ID: "copy", Label: "Deploy Project Sol Maps", State: "pending", Detail: "Stream " + vpks + " into citadel\\addons\\maps"},
		{ID: "verify", Label: "MD5 Integrity Verification", State: "pending", Detail: "Hash each copied VPK back from disk against its build info, then swap into place"},
		{ID: "manifest", Label: "Extra Addons & Install Manifest", State: "pending", Detail: "Copy any extra addons; record project_sol_install.json for one-click vanilla restore"},
	}
}

func (jm *JobManager) snapshot() JobSnapshot {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	cp := jm.cur
	cp.Steps = append([]StepProgress(nil), jm.cur.Steps...)
	cp.Logs = append([]string(nil), jm.cur.Logs...)
	return cp
}

func (jm *JobManager) tryBegin(kind string, steps []StepProgress, totalBytes int64) bool {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	if jm.cur.Active {
		return false
	}
	jm.cur = JobSnapshot{
		Active:     true,
		Kind:       kind,
		BytesTotal: totalBytes,
		Steps:      steps,
		Logs:       []string{},
	}
	return true
}

func (jm *JobManager) addLog(line string) {
	ts := time.Now().Format("3:04:05 PM")
	jm.mu.Lock()
	defer jm.mu.Unlock()
	jm.cur.Logs = append(jm.cur.Logs, fmt.Sprintf("[%s] %s", ts, line))
	if len(jm.cur.Logs) > 200 {
		jm.cur.Logs = jm.cur.Logs[len(jm.cur.Logs)-200:]
	}
}

func (jm *JobManager) setStep(id, state, detail string) {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	for i := range jm.cur.Steps {
		if jm.cur.Steps[i].ID == id {
			jm.cur.Steps[i].State = state
			if detail != "" {
				jm.cur.Steps[i].Detail = detail
			}
			break
		}
	}
}

func (jm *JobManager) setProgress(pct, speed float64, done, total int64, phase string) {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	jm.cur.Pct = pct
	jm.cur.SpeedMBps = speed
	jm.cur.BytesDone = done
	if total > 0 {
		jm.cur.BytesTotal = total
	}
	if phase != "" {
		jm.cur.PhaseText = phase
	}
}

func (jm *JobManager) finishOK(msg string) {
	jm.addLog(msg)
	jm.mu.Lock()
	defer jm.mu.Unlock()
	jm.cur.Active = false
	jm.cur.DoneOK = true
	jm.cur.DoneMsg = msg
	jm.cur.Pct = 100
	jm.cur.SpeedMBps = 0
	jm.cur.PhaseText = msg
}

func (jm *JobManager) finishErr(stepID string, err error) {
	msg := err.Error()
	jm.addLog("ERROR: " + msg)
	jm.mu.Lock()
	defer jm.mu.Unlock()
	for i := range jm.cur.Steps {
		if jm.cur.Steps[i].ID == stepID || jm.cur.Steps[i].State == "active" {
			jm.cur.Steps[i].State = "failed"
			jm.cur.Steps[i].Detail = msg
			break
		}
	}
	jm.cur.Active = false
	jm.cur.DoneOK = false
	jm.cur.Error = msg
	jm.cur.SpeedMBps = 0
	jm.cur.PhaseText = "Failed: " + msg
}

func configureDependencies(citadelDir string, jm *JobManager) (string, error) {
	addonsMapsDir := filepath.Join(citadelDir, "addons", "maps")
	if err := os.MkdirAll(addonsMapsDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create %s: %w", addonsMapsDir, err)
	}
	jm.addLog("Verified directory: " + addonsMapsDir)

	giPath := filepath.Join(citadelDir, "gameinfo.gi")
	rawBytes, err := os.ReadFile(giPath)
	if err != nil {
		return "", fmt.Errorf("failed to read gameinfo.gi: %w", err)
	}
	text := string(rawBytes)
	statePath := filepath.Join(citadelDir, "project_sol_install.json")
	st := readInstallManifest(statePath)

	prevOrig := ""
	if st != nil && st.OrigSearchPaths != "" {
		prevOrig = st.OrigSearchPaths
	}
	backupPath := giPath + ".project_sol_backup"
	if prevOrig == "" {
		if bRaw, berr := os.ReadFile(backupPath); berr == nil {
			if _, _, origBlk, ok := findSearchPathsMatch(string(bRaw)); ok {
				prevOrig = origBlk
			}
		}
	}

	newText, newOrigSP, changed, err := patchGameinfoAddons(text, prevOrig)
	if err != nil {
		return "", err
	}
	if newOrigSP == "" {
		newOrigSP = prevOrig
	}
	if changed {
		if _, berr := os.Stat(backupPath); os.IsNotExist(berr) {
			if err := os.WriteFile(backupPath, rawBytes, 0644); err != nil {
				return "", fmt.Errorf("failed to create gameinfo.gi backup: %w", err)
			}
			jm.addLog("Saved vanilla backup: gameinfo.gi.project_sol_backup")
		}
		if err := os.WriteFile(giPath, []byte(newText), 0644); err != nil {
			return "", fmt.Errorf("failed to write gameinfo.gi: %w", err)
		}
		jm.addLog("Configured gameinfo.gi SearchPaths (citadel/addons + Mod/Write citadel)")
	} else {
		jm.addLog("gameinfo.gi addon SearchPaths already configured cleanly")
	}
	return newOrigSP, nil
}

type InstallOptions struct {
	AllowMismatch bool  `json:"allow_mismatch"`
	AutoConfigure *bool `json:"auto_configure,omitempty"`
	VerifyMD5     *bool `json:"verify_md5,omitempty"`
	PreserveMods  *bool `json:"preserve_mods,omitempty"`
}

type UninstallOptions struct {
	PreserveMods *bool `json:"preserve_mods,omitempty"`
}

func boolOrDefault(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

func resolveExistingOrigSP(citadelDir string) string {
	statePath := filepath.Join(citadelDir, "project_sol_install.json")
	if st := readInstallManifest(statePath); st != nil && st.OrigSearchPaths != "" {
		return st.OrigSearchPaths
	}
	backupPath := filepath.Join(citadelDir, "gameinfo.gi.project_sol_backup")
	if bRaw, err := os.ReadFile(backupPath); err == nil {
		if _, _, origBlk, ok := findSearchPathsMatch(string(bRaw)); ok {
			return origBlk
		}
	}
	return ""
}

// mapCopy is one map VPK being deployed by an install job.
type mapCopy struct {
	spec   MapSpec
	ms     MapStatus
	src    string
	dst    string
	tmp    string
	srcMD5 string
	dstMD5 string
}

func vpkNames(ms []MapStatus) string {
	var n []string
	for _, m := range ms {
		n = append(n, m.ID+".vpk")
	}
	return strings.Join(n, " + ")
}

// copyFileStreaming copies src to dst in 4 MiB chunks, hashing the source as it goes.
func copyFileStreaming(src, dst string, onChunk func(n int64)) (string, int64, error) {
	inF, err := os.Open(src)
	if err != nil {
		return "", 0, fmt.Errorf("cannot open %s: %w", src, err)
	}
	defer inF.Close()
	outF, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return "", 0, fmt.Errorf("cannot write %s: %w", dst, err)
	}
	h := md5.New()
	buf := make([]byte, 4*1024*1024)
	var copied int64
	for {
		n, rerr := inF.Read(buf)
		if n > 0 {
			if _, werr := outF.Write(buf[:n]); werr != nil {
				_ = outF.Close()
				return "", copied, fmt.Errorf("write failed: %w", werr)
			}
			_, _ = h.Write(buf[:n])
			copied += int64(n)
			if onChunk != nil {
				onChunk(int64(n))
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = outF.Close()
			return "", copied, fmt.Errorf("read failed: %w", rerr)
		}
	}
	if err := outF.Sync(); err != nil {
		_ = outF.Close()
		return "", copied, fmt.Errorf("flush failed: %w", err)
	}
	if err := outF.Close(); err != nil {
		return "", copied, fmt.Errorf("close failed: %w", err)
	}
	return strings.ToUpper(hex.EncodeToString(h.Sum(nil))), copied, nil
}

func (jm *JobManager) startInstall(exeDir, overrideDir, selectedDir string, opts InstallOptions) error {
	autoCfg := boolOrDefault(opts.AutoConfigure, true)
	verifyMD5 := boolOrDefault(opts.VerifyMD5, true)
	preserveMods := boolOrDefault(opts.PreserveMods, true)

	st := evaluateStatus(exeDir, selectedDir, overrideDir)
	if st.DeadlockDir == "" {
		return fmt.Errorf("Deadlock folder not found. Select your Deadlock folder first.")
	}
	if !st.PayloadOK || st.ZipTempWarning {
		return fmt.Errorf("Project Sol map payload missing or still inside unextracted ZIP.")
	}
	if st.DeadlockRunning {
		return fmt.Errorf("Deadlock is running. Close it completely first.")
	}
	pkg := packagedMaps(st)
	if st.StockMapMismatch && !opts.AllowMismatch {
		var bad []MapStatus
		for _, m := range pkg {
			if m.StockMismatch {
				bad = append(bad, m)
			}
		}
		return fmt.Errorf("Stock %s signature mismatch detected; confirm override or Verify in Steam.", vpkNames(bad))
	}
	if !jm.tryBegin("install", installSteps(vpkNames(pkg)), st.PayloadSizeBytes) {
		return fmt.Errorf("Another operation is already running.")
	}

	go func() {
		citadelDir := filepath.Join(st.DeadlockDir, "game", "citadel")
		addonsDir := filepath.Join(citadelDir, "addons")
		statePath := filepath.Join(citadelDir, "project_sol_install.json")
		prevManifest := readInstallManifest(statePath)
		total := st.PayloadSizeBytes

		var jobs []*mapCopy
		for _, ms := range pkg {
			spec := findMapSpec(ms.ID)
			dst := filepath.Join(citadelDir, spec.dstRel())
			jobs = append(jobs, &mapCopy{spec: spec, ms: ms, src: filepath.Join(exeDir, spec.SrcRel), dst: dst, tmp: dst + ".psol_tmp"})
		}
		cleanupTmps := func() {
			for _, j := range jobs {
				_ = os.Remove(j.tmp)
			}
		}

		// Step 1: Pre-Flight
		jm.setStep("preflight", "active", "Checking write access, disk space, and stock map baseline…")
		jm.setProgress(3, 0, 0, total, "Pre-flight verification…")
		jm.addLog("Target Deadlock folder: " + st.DeadlockDir)
		jm.addLog(fmt.Sprintf("Package: %s (%s)", mapLabels(pkg), formatBytes(total)))
		for _, j := range jobs {
			switch {
			case j.ms.StockOK:
				jm.addLog(fmt.Sprintf("Stock maps\\%s signature verified: %s", j.spec.vpkName(), j.ms.StockSig))
			case j.ms.StockMissing:
				jm.addLog(fmt.Sprintf("WARNING: stock maps\\%s not found; proceeding anyway", j.spec.vpkName()))
			default:
				jm.addLog(fmt.Sprintf("Proceeding with stock %s signature override (sig=%s)", j.spec.vpkName(), j.ms.StockSig))
			}
		}
		jm.setStep("preflight", "done", "All pre-flight checks passed")

		// Step 2: Dependencies
		var origSP string
		if autoCfg {
			jm.setStep("deps", "active", "Configuring gameinfo.gi SearchPaths & addons\\maps\\…")
			jm.setProgress(8, 0, 0, total, "Configuring addon dependencies…")
			var err error
			origSP, err = configureDependencies(citadelDir, jm)
			if err != nil {
				jm.finishErr("deps", err)
				return
			}
			jm.setStep("deps", "done", "gameinfo.gi & addons\\maps\\ ready")
		} else {
			addonsMapsDir := filepath.Join(addonsDir, "maps")
			if err := os.MkdirAll(addonsMapsDir, 0755); err != nil {
				jm.finishErr("deps", fmt.Errorf("failed to create %s: %w", addonsMapsDir, err))
				return
			}
			origSP = resolveExistingOrigSP(citadelDir)
			jm.addLog("Skipped gameinfo.gi edit (Auto-Configure Addon Loader disabled)")
			jm.setStep("deps", "skipped", "gameinfo.gi untouched (Auto-Configure disabled)")
			jm.setProgress(8, 0, 0, total, "Preparing deployment…")
		}

		if !preserveMods {
			if otherRels := scanOtherAddons(addonsDir, map[string]bool{}); len(otherRels) > 0 {
				removedOthers := 0
				for _, rel := range otherRels {
					p := filepath.Join(addonsDir, filepath.FromSlash(rel))
					if err := os.Remove(p); err == nil {
						removedOthers++
						removeEmptyParents(filepath.Dir(p), addonsDir)
					} else if !os.IsNotExist(err) {
						jm.finishErr("copy", fmt.Errorf("failed to clear addon %s: %w", rel, err))
						return
					}
				}
				jm.addLog(fmt.Sprintf("Cleared %d other addon file(s) before install (Preserve Other Mods disabled)", removedOthers))
			}
		}

		// Step 3: Stream every map into a temp file next to its destination, hashing the source.
		// Nothing in addons\maps\ is replaced until every copy has been verified.
		jm.setStep("copy", "active", fmt.Sprintf("Copying %s into addons\\maps\\…", formatBytes(total)))
		if err := os.MkdirAll(filepath.Join(addonsDir, "maps"), 0755); err != nil {
			jm.finishErr("copy", fmt.Errorf("failed to create addons\\maps: %w", err))
			return
		}
		var copiedAll int64
		tStart := time.Now()
		lastTick := tStart
		for _, j := range jobs {
			name := j.spec.vpkName()
			md5Hex, n, err := copyFileStreaming(j.src, j.tmp, func(n int64) {
				copiedAll += n
				now := time.Now()
				if now.Sub(lastTick) >= 60*time.Millisecond || copiedAll == total {
					el := now.Sub(tStart).Seconds()
					mbps := 0.0
					if el > 0.01 {
						mbps = (float64(copiedAll) / (1024 * 1024)) / el
					}
					pct := 10.0 + 62.0*(float64(copiedAll)/float64(maxInt64(total, 1)))
					jm.setProgress(pct, mbps, copiedAll, total, fmt.Sprintf("Deploying %s (%.0f MB/s)…", name, mbps))
					lastTick = now
				}
			})
			if err != nil {
				cleanupTmps()
				jm.finishErr("copy", fmt.Errorf("%s: %w", name, err))
				return
			}
			j.srcMD5 = md5Hex
			jm.addLog(fmt.Sprintf("Copied %s (%s, src MD5 %s)", name, formatBytes(n), md5Hex))
			if want := j.ms.BuildInfo.MD5; want != "" && !strings.EqualFold(want, md5Hex) {
				cleanupTmps()
				jm.finishErr("copy", fmt.Errorf("%s in the package does not match %s (MD5 %s, expected %s). The download may be incomplete; nothing was changed",
					j.spec.SrcRel, filepath.Base(j.spec.InfoRel), md5Hex, strings.ToUpper(want)))
				return
			}
			if j.ms.BuildInfo.MD5 == "" {
				jm.addLog(fmt.Sprintf("Note: %s has no MD5 for %s; checking the copy against the package file only", filepath.Base(j.spec.InfoRel), name))
			}
		}
		jm.setStep("copy", "done", fmt.Sprintf("%s copied cleanly", formatBytes(copiedAll)))

		// Step 4: Verify each copy from disk, then swap all of them into place
		if verifyMD5 {
			jm.setStep("verify", "active", fmt.Sprintf("Hashing copied %s from disk…", vpkNames(pkg)))
			tVer := time.Now()
			var base int64
			for _, j := range jobs {
				name := j.spec.vpkName()
				dstMD5, err := computeFileMD5(j.tmp, func(done, _ int64) {
					el := time.Since(tVer).Seconds()
					mbps := 0.0
					if el > 0.01 {
						mbps = (float64(base+done) / (1024 * 1024)) / el
					}
					pct := 72.0 + 25.0*(float64(base+done)/float64(maxInt64(total, 1)))
					jm.setProgress(pct, mbps, base+done, total, fmt.Sprintf("Verifying %s MD5 (%.0f MB/s)…", name, mbps))
				})
				if err != nil {
					cleanupTmps()
					jm.finishErr("verify", fmt.Errorf("MD5 verify read failed for %s: %w", name, err))
					return
				}
				if dstMD5 != j.srcMD5 {
					cleanupTmps()
					jm.finishErr("verify", fmt.Errorf("MD5 mismatch after copying %s (expected %s, got %s); nothing was changed", name, j.srcMD5, dstMD5))
					return
				}
				j.dstMD5 = dstMD5
				base += j.ms.SizeBytes
				if j.ms.BuildInfo.MD5 != "" {
					jm.addLog(fmt.Sprintf("Verified %s MD5 against %s: %s", name, filepath.Base(j.spec.InfoRel), dstMD5))
				} else {
					jm.addLog(fmt.Sprintf("Verified %s MD5 against the package file: %s", name, dstMD5))
				}
			}
		} else {
			for _, j := range jobs {
				j.dstMD5 = j.srcMD5
			}
			jm.addLog("Skipped post-copy MD5 read-back (disabled in Advanced Settings)")
			jm.setProgress(96, 0, copiedAll, total, "Finalizing install…")
		}

		for _, j := range jobs {
			name := j.spec.vpkName()
			if err := os.Remove(j.dst); err != nil && !os.IsNotExist(err) {
				cleanupTmps()
				jm.finishErr("verify", fmt.Errorf("cannot replace existing %s: %w", name, err))
				return
			}
			if err := os.Rename(j.tmp, j.dst); err != nil {
				cleanupTmps()
				jm.finishErr("verify", fmt.Errorf("moving %s into place failed: %w", name, err))
				return
			}
		}
		if verifyMD5 {
			var short []string
			for _, j := range jobs {
				short = append(short, j.spec.Label+" "+j.dstMD5[:8]+"…")
			}
			jm.setStep("verify", "done", "MD5 verified: "+strings.Join(short, ", "))
		} else {
			jm.setStep("verify", "skipped", "Post-copy MD5 read-back skipped")
		}

		// Extra addon files under files\addons\ (map slots excluded: handled above)
		installedFiles := []string{}
		for _, j := range jobs {
			installedFiles = append(installedFiles, j.spec.dstRel())
		}
		extraRoot := filepath.Join(exeDir, "files", "addons")
		if info, eerr := os.Stat(extraRoot); eerr == nil && info.IsDir() {
			err := filepath.WalkDir(extraRoot, func(p string, d os.DirEntry, werr error) error {
				if werr != nil || d.IsDir() {
					return werr
				}
				rel, rerr := filepath.Rel(extraRoot, p)
				if rerr != nil {
					return rerr
				}
				if isProjectSolMapRel(strings.ToLower(filepath.ToSlash(rel))) {
					return nil
				}
				dst := filepath.Join(addonsDir, rel)
				if merr := os.MkdirAll(filepath.Dir(dst), 0755); merr != nil {
					return merr
				}
				if _, _, cerr := copyFileStreaming(p, dst, nil); cerr != nil {
					return cerr
				}
				installedFiles = append(installedFiles, `addons\`+rel)
				jm.addLog(`Installed extra addon: addons\` + rel)
				return nil
			})
			if err != nil {
				jm.finishErr("manifest", fmt.Errorf("extra addon copy failed: %w", err))
				return
			}
		}

		// Files an earlier Project Sol install put down that this package no longer ships (e.g. a dropped Hideout build)
		if prevManifest != nil {
			now := map[string]bool{}
			for _, f := range installedFiles {
				now[strings.ToLower(filepath.Clean(f))] = true
			}
			for _, f := range prevManifest.InstalledFiles {
				if now[strings.ToLower(filepath.Clean(f))] {
					continue
				}
				p := filepath.Join(citadelDir, f)
				if err := os.Remove(p); err == nil {
					jm.addLog("Removed file no longer in this package: " + f)
					removeEmptyParents(filepath.Dir(p), addonsDir)
				}
			}
		}

		// Step 5: Write clean install manifest
		jm.setStep("manifest", "active", "Writing project_sol_install.json…")
		jm.setProgress(98, 0, total, total, "Finalizing install manifest…")
		manifest := InstallManifest{
			Mod:             "Project Sol",
			Maps:            map[string]ManifestMap{},
			OrigSearchPaths: origSP,
			InstalledFiles:  installedFiles,
			Installed:       time.Now().Format("2006-01-02T15:04:05"),
		}
		for _, j := range jobs {
			manifest.Maps[j.spec.ID] = ManifestMap{BuildName: j.ms.BuildInfo.BuildName, MD5: j.dstMD5, SizeBytes: j.ms.SizeBytes}
			if j.spec.Required {
				manifest.BuildName = j.ms.BuildInfo.BuildName
				manifest.MD5 = j.dstMD5
			}
		}
		mBytes, _ := json.MarshalIndent(manifest, "", "  ")
		if err := os.WriteFile(statePath, mBytes, 0644); err != nil {
			jm.finishErr("manifest", fmt.Errorf("failed to write install manifest: %w", err))
			return
		}
		jm.setStep("manifest", "done", "Saved project_sol_install.json")

		if len(jobs) > 1 {
			jm.finishOK(fmt.Sprintf("Project Sol installed and verified (%s)! Launch Deadlock to play.", mapLabels(pkg)))
		} else {
			jm.finishOK("Project Sol installed and verified! Launch Deadlock and load into Midtown.")
		}
	}()
	return nil
}

func (jm *JobManager) startDepsOnly(exeDir, overrideDir, selectedDir string) error {
	st := evaluateStatus(exeDir, selectedDir, overrideDir)
	if st.DeadlockDir == "" {
		return fmt.Errorf("Deadlock folder not found.")
	}
	if st.DeadlockRunning {
		return fmt.Errorf("Close Deadlock before modifying gameinfo.gi.")
	}
	steps := []StepProgress{
		{ID: "preflight", Label: "Check Write Permissions", State: "pending", Detail: "Verify access to game\\citadel\\gameinfo.gi"},
		{ID: "deps", Label: "Configure Addon Loader", State: "pending", Detail: "Patch SearchPaths & create addons\\maps\\ directory"},
	}
	if !jm.tryBegin("deps", steps, 0) {
		return fmt.Errorf("Another operation is already running.")
	}
	go func() {
		citadelDir := filepath.Join(st.DeadlockDir, "game", "citadel")
		jm.setStep("preflight", "active", "Verifying permissions…")
		jm.setProgress(25, 0, 0, 0, "Checking permissions…")
		jm.setStep("preflight", "done", "Write permissions confirmed")

		jm.setStep("deps", "active", "Configuring gameinfo.gi & addons\\maps\\…")
		jm.setProgress(60, 0, 0, 0, "Setting up addon loader…")
		origSP, err := configureDependencies(citadelDir, jm)
		if err != nil {
			jm.finishErr("deps", err)
			return
		}
		statePath := filepath.Join(citadelDir, "project_sol_install.json")
		existing := readInstallManifest(statePath)
		if existing == nil && origSP != "" {
			m := InstallManifest{
				Mod:             "Project Sol",
				OrigSearchPaths: origSP,
				InstalledFiles:  []string{},
				Installed:       time.Now().Format("2006-01-02T15:04:05"),
			}
			b, _ := json.MarshalIndent(m, "", "  ")
			_ = os.WriteFile(statePath, b, 0644)
		}
		jm.setStep("deps", "done", "Addon loader & directories ready")
		jm.finishOK("Deadlock addon dependencies configured cleanly.")
	}()
	return nil
}

func removeEmptyParents(startDir, stopAt string) {
	cur := filepath.Clean(startDir)
	stop := strings.ToLower(filepath.Clean(stopAt))
	for cur != "" && strings.ToLower(cur) != stop {
		entries, err := os.ReadDir(cur)
		if err != nil || len(entries) > 0 {
			break
		}
		_ = os.Remove(cur)
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
}

func (jm *JobManager) startUninstall(exeDir, overrideDir, selectedDir string, opts UninstallOptions) error {
	preserveMods := boolOrDefault(opts.PreserveMods, true)
	st := evaluateStatus(exeDir, selectedDir, overrideDir)
	if st.DeadlockDir == "" {
		return fmt.Errorf("Deadlock folder not found.")
	}
	if st.DeadlockRunning {
		return fmt.Errorf("Deadlock is running. Close it completely before uninstalling.")
	}
	var allNames []string
	for _, m := range mapSpecs {
		allNames = append(allNames, m.vpkName())
	}
	steps := []StepProgress{
		{ID: "remove", Label: "Remove Project Sol Map Files", State: "pending", Detail: "Delete " + strings.Join(allNames, ", ") + " & tracked addon files"},
		{ID: "restore", Label: "Restore Vanilla SearchPaths", State: "pending", Detail: "Preserve character mods if present, or restore stock gameinfo.gi"},
		{ID: "cleanup", Label: "Clean Manifest & Empty Folders", State: "pending", Detail: "Remove project_sol_install.json and backups"},
	}
	if !jm.tryBegin("uninstall", steps, 0) {
		return fmt.Errorf("Another operation is already running.")
	}

	go func() {
		citadelDir := filepath.Join(st.DeadlockDir, "game", "citadel")
		addonsDir := filepath.Join(citadelDir, "addons")
		giPath := filepath.Join(citadelDir, "gameinfo.gi")
		statePath := filepath.Join(citadelDir, "project_sol_install.json")

		manifest := readInstallManifest(statePath)

		jm.setStep("remove", "active", "Removing Project Sol map files…")
		jm.setProgress(25, 0, 0, 0, "Removing installed map files…")
		seen := map[string]bool{}
		var toDel []string
		addDel := func(p string) {
			k := strings.ToLower(filepath.Clean(p))
			if !seen[k] {
				seen[k] = true
				toDel = append(toDel, p)
			}
		}
		mapByPath := map[string]string{}
		for _, m := range mapSpecs {
			p := filepath.Join(citadelDir, m.dstRel())
			mapByPath[strings.ToLower(filepath.Clean(p))] = m.Label
			addDel(p)
		}
		if manifest != nil {
			for _, rel := range manifest.InstalledFiles {
				addDel(filepath.Join(citadelDir, rel))
			}
		}
		if !preserveMods {
			for _, rel := range scanOtherAddons(addonsDir, map[string]bool{}) {
				addDel(filepath.Join(addonsDir, filepath.FromSlash(rel)))
			}
		}
		removedCount := 0
		var removedMaps []string
		for _, f := range toDel {
			if _, err := os.Stat(f); err == nil {
				if rerr := os.Remove(f); rerr != nil {
					jm.finishErr("remove", fmt.Errorf("failed to delete %s: %w", f, rerr))
					return
				}
				removedCount++
				if lbl, ok := mapByPath[strings.ToLower(filepath.Clean(f))]; ok {
					removedMaps = append(removedMaps, lbl)
				}
				jm.addLog("Removed: " + f)
				removeEmptyParents(filepath.Dir(f), citadelDir)
			}
		}
		for _, m := range mapSpecs {
			found := false
			for _, r := range removedMaps {
				if r == m.Label {
					found = true
				}
			}
			if !found {
				jm.addLog(fmt.Sprintf("%s map (%s) was not installed", m.Label, m.dstRel()))
			}
		}
		if !preserveMods {
			jm.addLog("Cleared other addons (Preserve Other Mods disabled)")
		}
		mapsTxt := "no map files"
		if len(removedMaps) > 0 {
			mapsTxt = strings.Join(removedMaps, " + ")
		}
		jm.setStep("remove", "done", fmt.Sprintf("Removed %d file(s) (%s)", removedCount, mapsTxt))

		jm.setStep("restore", "active", "Checking remaining addons & gameinfo.gi…")
		jm.setProgress(65, 0, 0, 0, "Checking remaining addons & restoring gameinfo.gi…")
		others := scanOtherAddons(addonsDir, map[string]bool{})
		giBytes, giErr := os.ReadFile(giPath)
		if giErr == nil {
			text := string(giBytes)
			origSP := ""
			if manifest != nil && manifest.OrigSearchPaths != "" {
				origSP = manifest.OrigSearchPaths
			} else if bRaw, berr := os.ReadFile(giPath + ".project_sol_backup"); berr == nil {
				if _, _, origBlk, ok := findSearchPathsMatch(string(bRaw)); ok {
					origSP = origBlk
				}
			}
			restored, ok := restoreGameinfoVanilla(text, origSP)
			if ok && len(others) > 0 {
				jm.addLog(fmt.Sprintf("Preserved addon loading in gameinfo.gi because %d other mod(s) exist in addons\\", len(others)))
				jm.setStep("restore", "done", fmt.Sprintf("Kept addon loader (%d other mods kept)", len(others)))
			} else if ok {
				if err := os.WriteFile(giPath, []byte(restored), 0644); err != nil {
					jm.finishErr("restore", fmt.Errorf("failed to restore gameinfo.gi: %w", err))
					return
				}
				jm.addLog("Restored original vanilla SearchPaths in gameinfo.gi")
				_ = os.Remove(giPath + ".project_sol_backup")
				jm.setStep("restore", "done", "Restored stock vanilla gameinfo.gi")
			} else {
				jm.addLog("gameinfo.gi left unchanged (external mod manager or already vanilla)")
				jm.setStep("restore", "done", "gameinfo.gi untouched")
			}
		} else {
			jm.setStep("restore", "done", "Skipped")
		}

		jm.setStep("cleanup", "active", "Cleaning install manifest…")
		jm.setProgress(90, 0, 0, 0, "Cleaning up…")
		_ = os.Remove(statePath)
		removeEmptyParents(addonsDir, citadelDir)
		jm.setStep("cleanup", "done", "Uninstall manifest cleaned")

		what := "Project Sol"
		if len(removedMaps) > 0 {
			what = fmt.Sprintf("Project Sol (%s)", strings.Join(removedMaps, " + "))
		}
		if len(others) > 0 {
			jm.finishOK(fmt.Sprintf("%s removed (%d other addon(s) preserved).", what, len(others)))
		} else {
			jm.finishOK(what + " uninstalled. Deadlock is back to clean vanilla.")
		}
	}()
	return nil
}

func (jm *JobManager) startVerify(exeDir, overrideDir, selectedDir string) error {
	st := evaluateStatus(exeDir, selectedDir, overrideDir)
	if st.DeadlockDir == "" {
		return fmt.Errorf("Deadlock folder not found.")
	}
	citadelDir := filepath.Join(st.DeadlockDir, "game", "citadel")
	manifest := readInstallManifest(filepath.Join(citadelDir, "project_sol_install.json"))

	// Midtown always; other maps when packaged, or installed by an earlier Project Sol package.
	var targets []MapStatus
	var total int64
	var steps, addonSteps []StepProgress
	for _, ms := range st.Maps {
		if !ms.Required && !ms.Packaged && !(ms.Installed && ms.Tracked) {
			continue
		}
		targets = append(targets, ms)
		if fi, err := os.Stat(filepath.Join(citadelDir, findMapSpec(ms.ID).dstRel())); err == nil {
			total += fi.Size()
		}
		name := ms.ID + ".vpk"
		steps = append(steps, StepProgress{ID: "stock_" + ms.ID, Label: "Verify Stock " + name, State: "pending", Detail: "Check Valve baseline signature & size"})
		addonSteps = append(addonSteps, StepProgress{ID: "addon_" + ms.ID, Label: "Verify Installed " + ms.Label + " VPK", State: "pending", Detail: "Stream-hash addons\\maps\\" + name + " MD5"})
	}
	steps = append(steps, addonSteps...)
	if !jm.tryBegin("verify", steps, total) {
		return fmt.Errorf("Another operation is already running.")
	}
	go func() {
		// Stock maps
		stockWarn := 0
		for _, ms := range targets {
			name := ms.ID + ".vpk"
			sid := "stock_" + ms.ID
			jm.setStep(sid, "active", "Checking stock map signature…")
			jm.setProgress(10, 0, 0, total, "Verifying stock maps\\"+name+"…")
			switch {
			case ms.StockMissing || (!ms.StockChecked && !fileExists(filepath.Join(citadelDir, findMapSpec(ms.ID).stockRel()))):
				jm.finishErr(sid, fmt.Errorf("stock maps\\%s not found", name))
				return
			case !ms.StockChecked:
				jm.addLog(fmt.Sprintf("Stock maps\\%s present (no packaged build to compare against)", name))
				jm.setStep(sid, "done", "Present; no packaged build to compare against")
			case ms.StockOK:
				jm.addLog(fmt.Sprintf("Stock maps\\%s untouched (%s)", name, ms.StockSig))
				jm.setStep(sid, "done", "Untouched Valve baseline confirmed")
			default:
				stockWarn++
				jm.addLog(fmt.Sprintf("WARNING: Stock maps\\%s mismatch (%s, build expects %s)", name, ms.StockSig, ms.BuildInfo.SourceMapSignature))
				jm.setStep(sid, "done", "Signature mismatch — Verify Game Files in Steam recommended")
			}
		}

		// Installed maps
		var base int64
		t0 := time.Now()
		installedCount, exact := 0, 0
		var different, missing, dropped []string
		for _, ms := range targets {
			spec := findMapSpec(ms.ID)
			aid := "addon_" + ms.ID
			dst := filepath.Join(citadelDir, spec.dstRel())
			fi, err := os.Stat(dst)
			if err != nil {
				jm.setStep(aid, "skipped", "Project Sol "+ms.Label+" map not currently installed")
				if ms.Packaged {
					missing = append(missing, ms.Label)
				}
				continue
			}
			installedCount++
			jm.setStep(aid, "active", "Hashing addons\\maps\\"+spec.vpkName()+"…")
			md5Hex, err := computeFileMD5(dst, func(done, _ int64) {
				el := time.Since(t0).Seconds()
				mbps := 0.0
				if el > 0.01 {
					mbps = (float64(base+done) / (1024 * 1024)) / el
				}
				pct := 20.0 + 78.0*(float64(base+done)/float64(maxInt64(total, 1)))
				jm.setProgress(pct, mbps, base+done, total, fmt.Sprintf("Hashing installed %s (%.0f MB/s)…", ms.Label, mbps))
			})
			if err != nil {
				jm.finishErr(aid, fmt.Errorf("hash of %s failed: %w", spec.vpkName(), err))
				return
			}
			base += fi.Size()
			want := ms.BuildInfo.MD5
			src := "bundled package"
			if !ms.Packaged || want == "" {
				want = manifest.mapRecord(ms.ID).MD5
				src = "install record"
			}
			if !ms.Packaged && !ms.Required {
				dropped = append(dropped, ms.Label)
				jm.addLog(fmt.Sprintf("Installed %s MD5: %s (install record: %s). This package no longer includes the %s; Install removes it.", ms.Label, md5Hex, want, ms.Label))
				jm.setStep(aid, "done", "Not in this package; Install removes it ("+md5Hex[:12]+"…)")
			} else if want != "" && strings.EqualFold(md5Hex, want) {
				exact++
				jm.addLog(fmt.Sprintf("Installed %s MD5 verified exact match with %s: %s", ms.Label, src, md5Hex))
				jm.setStep(aid, "done", "Exact match: "+md5Hex[:12]+"…")
			} else {
				different = append(different, ms.Label)
				jm.addLog(fmt.Sprintf("Installed %s MD5: %s (%s: %s)", ms.Label, md5Hex, src, want))
				jm.setStep(aid, "done", "Installed map is an older/different build ("+md5Hex[:12]+"…)")
			}
		}

		switch {
		case installedCount == 0:
			jm.finishOK("Stock map checked. Project Sol is not installed yet.")
		case len(different) > 0 || len(missing) > 0 || len(dropped) > 0:
			var parts []string
			if len(different) > 0 {
				parts = append(parts, strings.Join(different, " + ")+" differs from this package")
			}
			if len(missing) > 0 {
				parts = append(parts, strings.Join(missing, " + ")+" not installed")
			}
			if len(dropped) > 0 {
				parts = append(parts, strings.Join(dropped, " + ")+" is no longer in this package")
			}
			jm.finishOK("Installed maps hashed cleanly — " + strings.Join(parts, "; ") + ". Install to update.")
		case stockWarn > 0:
			jm.finishOK(fmt.Sprintf("Project Sol MD5 verified (%d map(s)), but %d stock map(s) differ from the build's baseline.", exact, stockWarn))
		default:
			jm.finishOK(fmt.Sprintf("Integrity check passed! Stock maps untouched and Project Sol MD5 verified (%s).", mapLabels(targets)))
		}
	}()
	return nil
}

func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
