//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")
	modAdvapi32 = syscall.NewLazyDLL("advapi32.dll")
	modUser32   = syscall.NewLazyDLL("user32.dll")
	modShell32  = syscall.NewLazyDLL("shell32.dll")

	procGetLogicalDrives     = modKernel32.NewProc("GetLogicalDrives")
	procGetDriveTypeW        = modKernel32.NewProc("GetDriveTypeW")
	procGetDiskFreeSpaceExW  = modKernel32.NewProc("GetDiskFreeSpaceExW")
	procGetTokenInformation  = modAdvapi32.NewProc("GetTokenInformation")
	procRegOpenKeyExW        = modAdvapi32.NewProc("RegOpenKeyExW")
	procRegQueryValueExW     = modAdvapi32.NewProc("RegQueryValueExW")
	procRegCloseKey          = modAdvapi32.NewProc("RegCloseKey")
	procEnumWindows          = modUser32.NewProc("EnumWindows")
	procIsWindowVisible      = modUser32.NewProc("IsWindowVisible")
	procIsIconic             = modUser32.NewProc("IsIconic")
	procIsWindow             = modUser32.NewProc("IsWindow")
	procGetWindowTextW       = modUser32.NewProc("GetWindowTextW")
	procGetClassNameW        = modUser32.NewProc("GetClassNameW")
	procGetSystemMetrics     = modUser32.NewProc("GetSystemMetrics")
	procLoadImageW           = modUser32.NewProc("LoadImageW")
	procSendMessageW         = modUser32.NewProc("SendMessageW")
	procSetWindowPos         = modUser32.NewProc("SetWindowPos")
	procGetWindowRect        = modUser32.NewProc("GetWindowRect")
	procGetDpiForWindow      = modUser32.NewProc("GetDpiForWindow")
	procSystemParametersInfo = modUser32.NewProc("SystemParametersInfoW")
	procShellExecuteW        = modShell32.NewProc("ShellExecuteW")
	procSetCurrentAUMID      = modShell32.NewProc("SetCurrentProcessExplicitAppUserModelID")
	procSHGetPropertyStoreFn = modShell32.NewProc("SHGetPropertyStoreForWindow")
)

const (
	hkeyCurrentUser  = uintptr(0x80000001)
	hkeyLocalMachine = uintptr(0x80000002)
	keyRead          = 0x20019
	driveFixed       = 3
)

func regReadString(root uintptr, subkey, valueName string) string {
	sk, err := syscall.UTF16PtrFromString(subkey)
	if err != nil {
		return ""
	}
	vn, err := syscall.UTF16PtrFromString(valueName)
	if err != nil {
		return ""
	}
	var hKey uintptr
	r0, _, _ := procRegOpenKeyExW.Call(root, uintptr(unsafe.Pointer(sk)), 0, keyRead, uintptr(unsafe.Pointer(&hKey)))
	if r0 != 0 {
		return ""
	}
	defer procRegCloseKey.Call(hKey)

	var typ, size uint32
	r1, _, _ := procRegQueryValueExW.Call(hKey, uintptr(unsafe.Pointer(vn)), 0, uintptr(unsafe.Pointer(&typ)), 0, uintptr(unsafe.Pointer(&size)))
	if r1 != 0 || size < 2 || size > 65536 {
		return ""
	}
	buf := make([]uint16, (size+1)/2)
	r2, _, _ := procRegQueryValueExW.Call(hKey, uintptr(unsafe.Pointer(vn)), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r2 != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func listFixedDrives() []string {
	mask, _, _ := procGetLogicalDrives.Call()
	var drives []string
	for i := 0; i < 26; i++ {
		if (mask & (1 << uint(i))) == 0 {
			continue
		}
		root := fmt.Sprintf("%c:\\", 'A'+i)
		ptr, err := syscall.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		dt, _, _ := procGetDriveTypeW.Call(uintptr(unsafe.Pointer(ptr)))
		if dt == driveFixed {
			drives = append(drives, root)
		}
	}
	return drives
}

func diskFreeBytes(dir string) (uint64, error) {
	vol := filepath.VolumeName(dir)
	if vol == "" {
		return 0, fmt.Errorf("no volume name for %s", dir)
	}
	root := vol + `\`
	ptr, err := syscall.UTF16PtrFromString(root)
	if err != nil {
		return 0, err
	}
	var avail, total, free uint64
	r, _, callErr := procGetDiskFreeSpaceExW.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&avail)),
		uintptr(unsafe.Pointer(&total)),
		uintptr(unsafe.Pointer(&free)),
	)
	if r == 0 {
		return 0, callErr
	}
	return avail, nil
}

func findDeadlockPIDs() []uint32 {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer syscall.CloseHandle(snap)

	var pe syscall.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	if err := syscall.Process32First(snap, &pe); err != nil {
		return nil
	}
	var pids []uint32
	for {
		exe := strings.ToLower(syscall.UTF16ToString(pe.ExeFile[:]))
		if exe == "deadlock.exe" || exe == "project8.exe" {
			pids = append(pids, pe.ProcessID)
		}
		if err := syscall.Process32Next(snap, &pe); err != nil {
			break
		}
	}
	return pids
}

func killDeadlockProcesses() error {
	pids := findDeadlockPIDs()
	if len(pids) == 0 {
		return nil
	}
	var firstErr error
	for _, pid := range pids {
		h, err := syscall.OpenProcess(syscall.PROCESS_TERMINATE|syscall.SYNCHRONIZE, false, pid)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if err := syscall.TerminateProcess(h, 0); err != nil && firstErr == nil {
			firstErr = err
		} else {
			_, _ = syscall.WaitForSingleObject(h, 3000)
		}
		_ = syscall.CloseHandle(h)
	}
	time.Sleep(300 * time.Millisecond)
	return firstErr
}

func isProcessElevated() bool {
	var token syscall.Token
	hProc, err := syscall.GetCurrentProcess()
	if err != nil {
		return false
	}
	if err := syscall.OpenProcessToken(hProc, syscall.TOKEN_QUERY, &token); err != nil {
		return false
	}
	defer token.Close()

	var elevation uint32
	var outLen uint32
	// TokenElevation = 20
	r, _, _ := procGetTokenInformation.Call(
		uintptr(token),
		20,
		uintptr(unsafe.Pointer(&elevation)),
		4,
		uintptr(unsafe.Pointer(&outLen)),
	)
	return r != 0 && elevation != 0
}

func shellExecute(verb, file, args, dir string, showCmd int32) error {
	var vPtr, fPtr, aPtr, dPtr *uint16
	var err error
	if verb != "" {
		if vPtr, err = syscall.UTF16PtrFromString(verb); err != nil {
			return err
		}
	}
	if fPtr, err = syscall.UTF16PtrFromString(file); err != nil {
		return err
	}
	if args != "" {
		if aPtr, err = syscall.UTF16PtrFromString(args); err != nil {
			return err
		}
	}
	if dir != "" {
		if dPtr, err = syscall.UTF16PtrFromString(dir); err != nil {
			return err
		}
	}
	r, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(vPtr)),
		uintptr(unsafe.Pointer(fPtr)),
		uintptr(unsafe.Pointer(aPtr)),
		uintptr(unsafe.Pointer(dPtr)),
		uintptr(showCmd),
	)
	if r <= 32 {
		if callErr != nil && callErr != syscall.Errno(0) {
			return callErr
		}
		return fmt.Errorf("ShellExecuteW failed (%d)", r)
	}
	return nil
}

func relaunchAsAdmin() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return shellExecute("runas", exe, "", filepath.Dir(exe), 1)
}

func browseFolderDialog(initialDir string) (string, error) {
	escaped := strings.ReplaceAll(initialDir, "'", "''")
	script := fmt.Sprintf(`
Add-Type -AssemblyName System.Windows.Forms
[System.Windows.Forms.Application]::EnableVisualStyles()
$d = New-Object System.Windows.Forms.FolderBrowserDialog
$d.Description = 'Select your Deadlock installation folder (contains "game\citadel")'
$d.ShowNewFolderButton = $false
if ('%s' -and (Test-Path '%s')) { $d.SelectedPath = '%s' }
$top = New-Object System.Windows.Forms.Form
$top.TopMost = $true
$top.StartPosition = 'Manual'
$top.Location = New-Object System.Drawing.Point(-32000, -32000)
$top.Show()
$top.Hide()
if ($d.ShowDialog($top) -eq 'OK') { [Console]::Write($d.SelectedPath) }
$top.Dispose()
`, escaped, escaped, escaped)

	cmd := exec.Command("powershell.exe", "-NoProfile", "-STA", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

const (
	compactWinW  = 520
	compactWinH  = 490
	expandedWinH = 770
)

type winRect struct {
	Left, Top, Right, Bottom int32
}

func getMonitorWorkArea() winRect {
	var rc winRect
	const spiGetWorkArea = 0x0030
	r, _, _ := procSystemParametersInfo.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&rc)), 0)
	if r != 0 && rc.Right > rc.Left && rc.Bottom > rc.Top {
		return rc
	}
	sw, _, _ := procGetSystemMetrics.Call(0)
	sh, _, _ := procGetSystemMetrics.Call(1)
	if sw == 0 || sh == 0 {
		return winRect{0, 0, 1920, 1040}
	}
	return winRect{0, 0, int32(sw), int32(sh)}
}

func getCompactWindowSize() (int, int) {
	wa := getMonitorWorkArea()
	workH := int(wa.Bottom - wa.Top)
	h := compactWinH
	if workH > 120 && h > workH-60 {
		h = workH - 60
	}
	return compactWinW, h
}

func scaleLogicalPx(hwnd uintptr, logPx int) int {
	dpi := 96
	if hwnd != 0 && procGetDpiForWindow.Find() == nil {
		if d, _, _ := procGetDpiForWindow.Call(hwnd); d >= 96 && d <= 480 {
			dpi = int(d)
		}
	}
	return (logPx*dpi + 48) / 96
}

func centerAppWindow(hwnd uintptr, logW, logH int) {
	const (
		swpNoZOrder   = 0x0004
		swpNoActivate = 0x0010
	)
	wa := getMonitorWorkArea()
	workW := int(wa.Right - wa.Left)
	workH := int(wa.Bottom - wa.Top)
	physW := scaleLogicalPx(hwnd, logW)
	physH := scaleLogicalPx(hwnd, logH)
	if workW > 120 && physW > workW-24 {
		physW = workW - 24
	}
	if workH > 120 && physH > workH-24 {
		physH = workH - 24
	}
	x := int(wa.Left) + (workW-physW)/2
	y := int(wa.Top) + (workH-physH)/2
	if x < int(wa.Left) {
		x = int(wa.Left)
	}
	if y < int(wa.Top) {
		y = int(wa.Top)
	}
	procSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), uintptr(physW), uintptr(physH), swpNoZOrder|swpNoActivate)
}

func resizeAppWindow(titleSubstr string, logW, logH int) {
	const (
		swpNoZOrder   = 0x0004
		swpNoActivate = 0x0010
	)
	wa := getMonitorWorkArea()
	workW := int(wa.Right - wa.Left)
	workH := int(wa.Bottom - wa.Top)
	for _, hwnd := range findAppWindowHWNDs(titleSubstr) {
		var rc winRect
		procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		physW := scaleLogicalPx(hwnd, logW)
		physH := scaleLogicalPx(hwnd, logH)
		if workW > 120 && physW > workW-24 {
			physW = workW - 24
		}
		if workH > 120 && physH > workH-24 {
			physH = workH - 24
		}
		x := int(rc.Left)
		y := int(rc.Top)
		if x+physW > int(wa.Right)-8 {
			x = int(wa.Right) - 8 - physW
		}
		if x < int(wa.Left)+8 {
			x = int(wa.Left) + 8
		}
		if y+physH > int(wa.Bottom)-8 {
			y = int(wa.Bottom) - 8 - physH
		}
		if y < int(wa.Top)+8 {
			y = int(wa.Top) + 8
		}
		procSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), uintptr(physW), uintptr(physH), swpNoZOrder|swpNoActivate)
	}
}

func setProcessAUMID(aumid string) {
	if p, err := syscall.UTF16PtrFromString(aumid); err == nil {
		procSetCurrentAUMID.Call(uintptr(unsafe.Pointer(p)))
	}
}

type winGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type propertyKey struct {
	Fmtid winGUID
	Pid   uint32
}

type propVariant struct {
	Vt         uint16
	W1, W2, W3 uint16
	Val        uintptr
	Pad        uint64
}

func findAppWindowHWNDs(titleSubstr string) []uintptr {
	var found []uintptr
	cb := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		ico, _, _ := procIsIconic.Call(hwnd)
		if vis == 0 && ico == 0 {
			return 1
		}
		var tbuf [256]uint16
		procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&tbuf[0])), 256)
		title := syscall.UTF16ToString(tbuf[:])
		if !strings.Contains(title, titleSubstr) {
			return 1
		}
		var cbuf [128]uint16
		procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&cbuf[0])), 128)
		cls := syscall.UTF16ToString(cbuf[:])
		if strings.Contains(cls, "Chrome_WidgetWin") || strings.Contains(cls, "ApplicationFrame") {
			found = append(found, hwnd)
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	return found
}

func applyWindowBranding(hwnd uintptr, icoPath string) {
	const (
		imageIcon      = 1
		lrLoadFromFile = 0x0010
		wmSetIcon      = 0x0080
	)
	if icoPtr, err := syscall.UTF16PtrFromString(icoPath); err == nil {
		cxBig, _, _ := procGetSystemMetrics.Call(11)
		cyBig, _, _ := procGetSystemMetrics.Call(12)
		cxSm, _, _ := procGetSystemMetrics.Call(49)
		cySm, _, _ := procGetSystemMetrics.Call(50)
		if cxBig == 0 {
			cxBig, cyBig = 32, 32
		}
		if cxSm == 0 {
			cxSm, cySm = 16, 16
		}
		hBig, _, _ := procLoadImageW.Call(0, uintptr(unsafe.Pointer(icoPtr)), imageIcon, cxBig, cyBig, lrLoadFromFile)
		hSm, _, _ := procLoadImageW.Call(0, uintptr(unsafe.Pointer(icoPtr)), imageIcon, cxSm, cySm, lrLoadFromFile)
		if hBig != 0 {
			procSendMessageW.Call(hwnd, wmSetIcon, 1, hBig)
		}
		if hSm != 0 {
			procSendMessageW.Call(hwnd, wmSetIcon, 0, hSm)
			procSendMessageW.Call(hwnd, wmSetIcon, 2, hSm)
		}
	}

	iidPS := winGUID{0x886D8EEB, 0x8CF2, 0x4446, [8]byte{0x8D, 0x02, 0xCD, 0xBA, 0x1D, 0xBD, 0xCF, 0x99}}
	aumidFmt := winGUID{0x9F4C2855, 0x9F79, 0x4B39, [8]byte{0xA8, 0xD0, 0xE1, 0xD4, 0x2D, 0xE1, 0xD5, 0xF3}}
	var psPtr uintptr
	hr, _, _ := procSHGetPropertyStoreFn.Call(hwnd, uintptr(unsafe.Pointer(&iidPS)), uintptr(unsafe.Pointer(&psPtr)))
	if hr == 0 && psPtr != 0 {
		vtblPtr := *(*uintptr)(unsafe.Pointer(psPtr))
		vtbl := (*[16]uintptr)(unsafe.Pointer(vtblPtr))
		setValFn := vtbl[6]
		commitFn := vtbl[7]
		releaseFn := vtbl[2]

		exe, _ := os.Executable()
		props := []struct {
			pid uint32
			val string
		}{
			{5, "ProjectSol.Installer"},
			{4, icoPath + ",0"},
			{3, "Project Sol Installer"},
			{2, `"` + exe + `"`},
		}
		for _, pr := range props {
			if p16, err := syscall.UTF16PtrFromString(pr.val); err == nil {
				pk := propertyKey{Fmtid: aumidFmt, Pid: pr.pid}
				pv := propVariant{Vt: 31, Val: uintptr(unsafe.Pointer(p16))}
				syscall.SyscallN(setValFn, psPtr, uintptr(unsafe.Pointer(&pk)), uintptr(unsafe.Pointer(&pv)))
			}
		}
		syscall.SyscallN(commitFn, psPtr)
		syscall.SyscallN(releaseFn, psPtr)
	}
}

func brandAppWindowAsync(titleSubstr, icoPath string, stopCh <-chan struct{}) {
	if icoPath == "" {
		return
	}
	go func() {
		applied := map[uintptr]bool{}
		for i := 0; i < 100; i++ {
			select {
			case <-stopCh:
				return
			default:
			}
			for _, h := range findAppWindowHWNDs(titleSubstr) {
				if !applied[h] {
					applyWindowBranding(h, icoPath)
					centerAppWindow(h, compactWinW, compactWinH)
					applied[h] = true
				}
			}
			if len(applied) > 0 {
				for _, delay := range []time.Duration{1500 * time.Millisecond, 3 * time.Second} {
					select {
					case <-stopCh:
						return
					case <-time.After(delay):
					}
					for h := range applied {
						ok, _, _ := procIsWindow.Call(h)
						if ok != 0 {
							applyWindowBranding(h, icoPath)
						}
					}
				}
				return
			}
			time.Sleep(150 * time.Millisecond)
		}
	}()
}
