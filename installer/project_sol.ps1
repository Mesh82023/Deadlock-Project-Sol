# Project Sol - Portable Installer & Uninstaller for Deadlock
#   Install:   double-click "Install Project Sol.bat"   (or: powershell -ExecutionPolicy Bypass -File project_sol.ps1)
#   Uninstall: double-click "Uninstall Project Sol.bat" (or: ... -File project_sol.ps1 -Uninstall)
#
# What it changes in your Deadlock folder (game\citadel):
#   addons\maps\dl_midtown.vpk       the Project Sol Midtown map (plus any extra files placed in files\addons\)
#   gameinfo.gi                      adds the standard citadel/addons SearchPaths block if not already configured
#                                    (saves a backup as gameinfo.gi.project_sol_backup)
#   project_sol_install.json         tracks exactly what was changed so Uninstall restores a clean vanilla install
param([switch]$Uninstall, [switch]$Yes)
$ErrorActionPreference = 'Stop'
$here = Split-Path -Parent $MyInvocation.MyCommand.Path

function Say($msg, $color = 'Gray') { Write-Host $msg -ForegroundColor $color }

function Ask($question) {
    if ($Yes) { return $true }
    $a = Read-Host "$question [y/n]"
    return ($a -match '^\s*y')
}

function Get-DeadlockDir {
    if ($env:DEADLOCK_DIR) {
        if (Test-Path (Join-Path $env:DEADLOCK_DIR 'game\citadel\gameinfo.gi')) { return [IO.Path]::GetFullPath($env:DEADLOCK_DIR) }
        throw "DEADLOCK_DIR=$env:DEADLOCK_DIR is not a Deadlock folder (no game\citadel\gameinfo.gi)"
    }
    $libs = New-Object System.Collections.Generic.List[string]
    $steamHKCU = (Get-ItemProperty 'HKCU:\Software\Valve\Steam' -Name SteamPath -ErrorAction SilentlyContinue).SteamPath
    $steamHKLM = (Get-ItemProperty 'HKLM:\SOFTWARE\WOW6432Node\Valve\Steam' -Name InstallPath -ErrorAction SilentlyContinue).InstallPath
    foreach ($cand in @($steamHKCU, $steamHKLM, 'C:\Program Files (x86)\Steam', 'C:\Program Files\Steam')) {
        if ($cand -and (Test-Path $cand)) {
            $full = [IO.Path]::GetFullPath($cand)
            if (-not $libs.Contains($full)) { $libs.Add($full) }
        }
    }
    foreach ($s in @($libs)) {
        $vdf = Join-Path $s 'steamapps\libraryfolders.vdf'
        if (Test-Path $vdf) {
            $raw = Get-Content $vdf -Raw -ErrorAction SilentlyContinue
            if ($raw) {
                foreach ($m in [regex]::Matches($raw, '"path"\s+"([^"]+)"')) {
                    $p = $m.Groups[1].Value -replace '\\\\', '\'
                    if ($p -and (Test-Path $p)) {
                        $full = [IO.Path]::GetFullPath($p)
                        if (-not $libs.Contains($full)) { $libs.Add($full) }
                    }
                }
            }
        }
    }
    # Also scan common SteamLibrary folders on local fixed drives
    foreach ($drv in (Get-PSDrive -PSProvider FileSystem -ErrorAction SilentlyContinue | Where-Object { $_.Root -match '^[A-Z]:\\$' })) {
        foreach ($sub in @('SteamLibrary', 'Steam', 'Games\Steam', 'Program Files (x86)\Steam')) {
            $cand = Join-Path $drv.Root $sub
            if (Test-Path $cand) {
                $full = [IO.Path]::GetFullPath($cand)
                if (-not $libs.Contains($full)) { $libs.Add($full) }
            }
        }
    }
    foreach ($lib in $libs) {
        $d = Join-Path $lib 'steamapps\common\Deadlock'
        if (Test-Path (Join-Path $d 'game\citadel\gameinfo.gi')) { return [IO.Path]::GetFullPath($d) }
    }
    Say 'Could not find Deadlock automatically.' Yellow
    if ($Yes) { throw 'Deadlock not found.' }
    $p = Read-Host 'Paste (or drag & drop) your Deadlock folder (the one containing "game", e.g. D:\SteamLibrary\steamapps\common\Deadlock)'
    $p = $p.Trim().Trim('"')
    if ($p -and (Test-Path (Join-Path $p 'game\citadel\gameinfo.gi'))) { return [IO.Path]::GetFullPath($p) }
    throw "That folder is not a Deadlock install (no game\citadel\gameinfo.gi): $p"
}

function Get-MapSig($path) {
    $fs = [IO.File]::OpenRead($path)
    try { $buf = New-Object byte[] 1048576; $n = $fs.Read($buf, 0, $buf.Length) } finally { $fs.Close() }
    if ($n -lt $buf.Length) { $buf = $buf[0..($n - 1)] }
    $md5 = [BitConverter]::ToString([Security.Cryptography.MD5]::Create().ComputeHash($buf)).Replace('-', '').ToLower()
    "${md5}_$((Get-Item $path).Length)"
}

function Get-FileMD5($path) {
    (Get-FileHash -Path $path -Algorithm MD5).Hash.ToUpper()
}

function Read-Text($path) { [IO.File]::ReadAllText($path) }
function Write-Text($path, $text) { [IO.File]::WriteAllText($path, $text, (New-Object Text.UTF8Encoding $false)) }

# --- gameinfo.gi ---
# Vanilla Deadlock only lists "Game citadel" / "Game core". Adding "Game citadel/addons" alone breaks clean installs
# because Source 2 treats the first Game entry as the default MOD/Write path when Mod/Write aren't set explicitly.
# We write the standard SearchPaths block (addons first, explicit Mod/Write citadel + core) inside Project Sol markers
# and preserve the exact original SearchPaths block so Uninstall restores vanilla gameinfo.gi cleanly.
$MARK_START = '// Project Sol - Start'
$MARK_END = '// Project Sol - End'
$SP_RE = '(?s)(?m:^)[ \t]*SearchPaths\s*\{.*?\}'
$PATH_LINE = '(?m)^[ \t]*(Game|Mod|Write)[ \t]+"?(citadel|core|citadel[/\\]addons)"?[ \t]*(?://.*)?\r?$'

function Get-SearchPaths($text) {
    $m = [regex]::Match($text, $SP_RE)
    if (-not $m.Success) { throw 'gameinfo.gi has no SearchPaths block; cannot patch it.' }
    return $m
}

function Test-Healthy($text) {
    $b = (Get-SearchPaths $text).Value
    return ([regex]::IsMatch($b, '(?m)^[ \t]*Game[ \t]+"?citadel[/\\]addons"?[ \t]*(//.*)?\r?$') -and
            [regex]::IsMatch($b, '(?m)^[ \t]*Mod[ \t]+"?citadel"?[ \t]*(//.*)?\r?$'))
}

function Add-AddonsBlock($text) {
    $nl = if ($text.Contains("`r`n")) { "`r`n" } else { "`n" }
    $m = Get-SearchPaths $text
    $orig = $m.Value
    $ind = [regex]::Match($orig, '^[ \t]*').Value
    $inner = $ind + "`t"
    $open = $orig.IndexOf('{'); $close = $orig.LastIndexOf('}')
    $body = $orig.Substring($open + 1, $close - $open - 1)
    $body = [regex]::Replace($body, $PATH_LINE + '\n?', '')
    $body = $body.TrimEnd() + $nl
    $paths = @(('Game', 'citadel/addons'), ('Mod', 'citadel'), ('Write', 'citadel'), ('Game', 'citadel'),
               ('Mod', 'core'), ('Write', 'core'), ('Game', 'core')) | ForEach-Object { $inner + ('{0,-20}{1}' -f $_[0], $_[1]) + $nl }
    $new = $MARK_START + $nl + $ind + 'SearchPaths' + $nl + $ind + '{' + $body + ($paths -join '') + $ind + '}' + $nl + $MARK_END
    return @{ text = $text.Substring(0, $m.Index) + $new + $text.Substring($m.Index + $m.Length); orig = $orig }
}

function Remove-MarkedBlock($text, $orig, $startMark, $endMark) {
    if (-not $orig) { return $null }
    $i = $text.IndexOf($startMark); $j = $text.IndexOf($endMark)
    if ($i -lt 0 -or $j -lt $i) { return $null }
    return $text.Substring(0, $i) + $orig + $text.Substring($j + $endMark.Length)
}

function Read-State($path) {
    if (Test-Path $path) { try { return (Get-Content $path -Raw | ConvertFrom-Json) } catch { } }
    return $null
}

function Remove-EmptyDirs($path, $stopAt) {
    $cur = $path
    $stop = [IO.Path]::GetFullPath($stopAt).TrimEnd('\')
    while ($cur -and ([IO.Path]::GetFullPath($cur).TrimEnd('\') -ne $stop)) {
        if ((Test-Path $cur) -and -not (Get-ChildItem $cur -Force -ErrorAction SilentlyContinue)) {
            Remove-Item $cur -Force
            $cur = Split-Path -Parent $cur
        } else {
            break
        }
    }
}

try {
    Say ''
    Say '=== Project Sol ===' Cyan
    $running = [bool](Get-Process -Name deadlock, project8 -ErrorAction SilentlyContinue)
    if ($running) {
        Say 'Deadlock is currently running. Close it completely, then run this again.' Yellow
        exit 1
    }

    $D = Get-DeadlockDir
    $G = Join-Path $D 'game\citadel'
    Say "Deadlock found: $D"
    $gi = Join-Path $G 'gameinfo.gi'
    $addonsDir = Join-Path $G 'addons'
    $mapDst = Join-Path $addonsDir 'maps\dl_midtown.vpk'
    $state = Join-Path $G 'project_sol_install.json'
    $backupGi = "$gi.project_sol_backup"

    # Verify write access early
    try {
        New-Item -ItemType Directory -Force $addonsDir | Out-Null
        $wt = Join-Path $addonsDir '.psol_write_test.tmp'
        Set-Content $wt 'ok' -Encoding ASCII
        Remove-Item $wt -Force
    } catch {
        throw "Cannot write to $G. Try right-clicking the .bat file and choosing 'Run as administrator'."
    }

    if ($Uninstall) {
        $st = Read-State $state
        $removedAny = $false

        # Remove tracked files (plus default map path)
        $toRemove = New-Object System.Collections.Generic.List[string]
        $toRemove.Add($mapDst)
        if ($st -and $st.installed_files) {
            foreach ($rel in $st.installed_files) {
                $full = Join-Path $G $rel
                if (-not $toRemove.Contains($full)) { $toRemove.Add($full) }
            }
        }
        foreach ($f in $toRemove) {
            if (Test-Path $f) {
                Remove-Item $f -Force
                Say "Removed: $f"
                $removedAny = $true
                Remove-EmptyDirs (Split-Path -Parent $f) $G
            }
        }
        if (-not $removedAny) { Say 'Project Sol map was not installed.' }

        # Restore gameinfo.gi only if we patched it and no other mods remain in addons
        $text = Read-Text $gi
        $other = @(Get-ChildItem $addonsDir -Recurse -File -ErrorAction SilentlyContinue | Where-Object { $_.Name -notlike '*.dem' -and $_.Name -ne '.dmm.json' })
        $restored = $null
        if ($st -and $st.orig_searchpaths) { $restored = Remove-MarkedBlock $text $st.orig_searchpaths $MARK_START $MARK_END }

        if ($null -ne $restored -and $other.Count -gt 0) {
            Say 'Other mods are still in game\citadel\addons, so gameinfo.gi addon loading was left enabled.' Yellow
        } elseif ($null -ne $restored) {
            Write-Text $gi $restored
            Say 'gameinfo.gi: restored original vanilla SearchPaths.'
            if (Test-Path $backupGi) { Remove-Item $backupGi -Force }
        }

        if (Test-Path $state) { Remove-Item $state -Force }
        Remove-EmptyDirs $addonsDir $G

        Say ''
        Say 'Project Sol uninstalled. Deadlock is back to vanilla.' Green
        exit 0
    }

    # ---------- install ----------
    $src = Join-Path $here 'dl_midtown.vpk'
    if (-not (Test-Path $src)) {
        throw "dl_midtown.vpk is missing next to this script ($here). Extract and keep the whole Project Sol folder together."
    }

    # Verify source map version against the player's installed Deadlock Midtown map
    $infoP = Join-Path $here 'build_info.json'
    $infoObj = if (Test-Path $infoP) { try { Get-Content $infoP -Raw | ConvertFrom-Json } catch { $null } } else { $null }
    $gameMap = Join-Path $G 'maps\dl_midtown.vpk'
    if ($infoObj -and $infoObj.source_map_signature -and (Test-Path $gameMap)) {
        $liveSig = Get-MapSig $gameMap
        if ($liveSig -ne $infoObj.source_map_signature) {
            Say 'Warning: Deadlock has updated Midtown since this Project Sol build was made.' Yellow
            Say 'The map in this folder was built from an older Midtown and may not match the current game.' Yellow
            if (-not (Ask 'Install anyway?')) { Say 'Cancelled. Nothing was changed.'; exit 1 }
        }
    }

    # Check free disk space for dl_midtown.vpk + any extra files in files\addons\
    $extraRoot = Join-Path $here 'addons'
    $extraFiles = if (Test-Path $extraRoot) { @(Get-ChildItem $extraRoot -Recurse -File) } else { @() }
    $needBytes = (Get-Item $src).Length
    foreach ($ef in $extraFiles) { $needBytes += $ef.Length }
    try {
        $drvInfo = New-Object System.IO.DriveInfo ((Split-Path -Qualifier $G))
        $free = $drvInfo.AvailableFreeSpace
        if ($free -gt 0 -and $free -lt $needBytes + 100MB) {
            throw ('Not enough free disk space on the Deadlock drive (need about {0:N1} GB).' -f (($needBytes + 100MB) / 1GB))
        }
    } catch [System.Management.Automation.RuntimeException] {
        throw
    } catch { }

    # Patch gameinfo.gi cleanly (replacing any previous Project Sol block)
    $text = Read-Text $gi
    $orig0 = $text
    $st = Read-State $state
    $origSP = $null

    if ($st -and $st.orig_searchpaths) {
        $r = Remove-MarkedBlock $text $st.orig_searchpaths $MARK_START $MARK_END
        if ($null -ne $r) { $text = $r }
    }

    if (Test-Healthy $text) {
        Say 'gameinfo.gi already configured to load addons; left unchanged.'
    } else {
        $p = Add-AddonsBlock $text
        $text = $p.text; $origSP = $p.orig
        Say 'gameinfo.gi: enabled citadel/addons loading (backup: gameinfo.gi.project_sol_backup).'
    }
    if ($text -ne $orig0) {
        if (-not (Test-Path $backupGi)) { Copy-Item $gi $backupGi -Force }
        Write-Text $gi $text
    }
    if (-not (Test-Healthy (Read-Text $gi))) { throw 'gameinfo.gi could not be configured to load addons.' }

    # Copy map + any optional extra addon files
    $installedFiles = New-Object System.Collections.Generic.List[string]
    New-Item -ItemType Directory -Force (Split-Path -Parent $mapDst) | Out-Null
    Say ('Installing Project Sol map ({0:N2} GB)...' -f ((Get-Item $src).Length / 1GB))
    Copy-Item $src $mapDst -Force
    if ((Get-Item $mapDst).Length -ne (Get-Item $src).Length) {
        throw 'Copied map size mismatch. Please check disk space and try again.'
    }
    if ($infoObj -and $infoObj.md5) {
        Say 'Verifying map integrity (MD5)...'
        $dstMd5 = Get-FileMD5 $mapDst
        if ($dstMd5 -ne $infoObj.md5.ToUpper()) {
            Say "Note: MD5 ($dstMd5) differs from build_info.json ($($infoObj.md5)); verifying against source file..." Yellow
            if ($dstMd5 -ne (Get-FileMD5 $src)) {
                throw 'Copied map failed integrity check. Try running the installer again.'
            }
        }
    }
    $installedFiles.Add('addons\maps\dl_midtown.vpk')

    foreach ($ef in $extraFiles) {
        $rel = $ef.FullName.Substring($extraRoot.Length).TrimStart('\')
        $dst = Join-Path $addonsDir $rel
        New-Item -ItemType Directory -Force (Split-Path -Parent $dst) | Out-Null
        Copy-Item $ef.FullName $dst -Force
        $installedFiles.Add("addons\$rel")
        Say "Installed extra addon file: addons\$rel"
    }

    # Save install manifest
    (@{
        mod              = 'Project Sol'
        orig_searchpaths = $origSP
        installed_files  = @($installedFiles)
        installed        = (Get-Date).ToString('s')
    } | ConvertTo-Json) | Set-Content $state -Encoding UTF8

    Say ''
    Say 'Project Sol installed! Launch Deadlock and load into Midtown.' Green
    Say 'Tip: If a Deadlock update resets gameinfo.gi and Midtown goes back to night, just run this installer again.'
    exit 0
} catch {
    Say ''
    Say ("Error: " + $_.Exception.Message) Red
    exit 1
}
