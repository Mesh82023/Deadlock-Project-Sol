# Project Sol 1.3 - installer and uninstaller for Deadlock
#
# This one script is the whole installer. Install.bat and Uninstall.bat only start it.
# It never connects to the internet and it doesn't need to run as administrator.
#
# Everything it can change (all of it inside Deadlock\game\citadel):
#
#   addons\maps\dl_midtown.vpk         the Project Sol maps get copied here
#   addons\maps\dl_hideout.vpk
#   gameinfo.gi                        gets a few lines so the game loads the addons folder
#   gameinfo.gi.project_sol_backup     a copy of gameinfo.gi from before that edit
#   project_sol_install.json           a record of what was done, so uninstalling can undo it
#   project_sol_backup\                only if another mod already had a map in the same spot:
#                                      its file is moved here and put back when you uninstall
#
# Uninstalling also removes the small %LOCALAPPDATA%\ProjectSolInstaller folder if the old 1.0
# installer left one. Valve's own map files are only ever read, never changed.
#
# You can run it yourself from PowerShell:
#   powershell -ExecutionPolicy Bypass -File project_sol.ps1              install
#   powershell -ExecutionPolicy Bypass -File project_sol.ps1 -Uninstall   uninstall
# Add -Preview to either one to see what it would do without changing anything.
# Add -Deadlock "D:\...\Deadlock" if it can't find your game.
#
# MIT license. Get-DeadlockDir and Get-MapSignature come from Daylock by NotMurPh (also MIT,
# see DAYLOCK_LICENSE.txt). https://github.com/Mesh82023/Deadlock-Project-Sol

param(
    [switch]$Uninstall,
    [switch]$Preview,       # show the plan, then stop
    [switch]$Yes,           # answer yes to every question
    [string]$Deadlock       # path to the Deadlock folder
)

# Some PCs (Smart App Control, work computers) only let downloaded scripts do very little. Say so instead of failing halfway.
if ($ExecutionContext.SessionState.LanguageMode -ne 'FullLanguage') {
    Write-Host 'Windows is limiting scripts on this PC, so this one can''t run. Nothing was changed.' -ForegroundColor Red
    Write-Host 'You can copy the files yourself instead. The steps are on the GitHub page, under Install.' -ForegroundColor Red
    exit 1
}

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$Version = '1.3'

# The maps from 1.0, 1.01-Hotfix, 1.1, and 1.2, so updating never mistakes them for another mod's map.
$OlderMaps = '5554476A9AA86BC918E95131E9B3B043', '48CE07161ED879804B890EFCBAE5DE55', 'C95FB9A074C03F2DC4C3B3B78442AFE7', '667D25C79EEBFCF89B97F1AF3EDD63B8',
    '15ABF03786A274696C23818D6E351F0D', 'CB31F07B19036527110798D6E01F3330'
$Here = Split-Path -Parent $MyInvocation.MyCommand.Path

# The two maps in the download. "File" and "Info" are next to this script.
$Maps = @(
    @{ Id = 'dl_midtown'; Name = 'Midtown'; File = 'dl_midtown.vpk';             Info = 'build_info.json' }
    @{ Id = 'dl_hideout'; Name = 'Hideout'; File = 'addons\maps\dl_hideout.vpk'; Info = 'hideout_build_info.json' }
)

# ---------------------------------------------------------------- small helpers

function Say($text, $color = 'Gray') { Write-Host $text -ForegroundColor $color }

function Ask($question) {
    if ($Yes) { return $true }
    return ((Read-Host "$question [y/n]") -match '^\s*y')
}

function Get-MD5($path) { (Get-FileHash -LiteralPath $path -Algorithm MD5).Hash.ToUpper() }

# gameinfo.gi is read and written one byte per character, so nothing in it changes except our edit.
$Bytes = [Text.Encoding]::GetEncoding(28591)
function Read-GameInfo($path) { [IO.File]::ReadAllText($path, $Bytes) }
function Write-GameInfo($path, $text) { [IO.File]::WriteAllText($path, $text, $Bytes) }

function Stop-IfReadOnly($path) {
    if ((Get-Item -LiteralPath $path -Force).IsReadOnly) { throw "$path is set to read-only. Right-click it, choose Properties, untick Read-only, and try again. Nothing was changed." }
}

function Read-Json($path) {
    if (-not (Test-Path -LiteralPath $path)) { return $null }
    try { return ([IO.File]::ReadAllText($path) | ConvertFrom-Json) } catch { return $null }
}

# Deletes a folder, then its parent and so on, but only while they are empty. Never goes past $stopAt.
function Remove-EmptyFolders($folder, $stopAt) {
    $stop = [IO.Path]::GetFullPath($stopAt).TrimEnd('\')
    $cur = [IO.Path]::GetFullPath($folder).TrimEnd('\')
    while ($cur.Length -gt $stop.Length -and (Test-Path -LiteralPath $cur)) {
        if (Get-ChildItem -LiteralPath $cur -Force) { break }
        Remove-Item -LiteralPath $cur -Force
        $cur = Split-Path -Parent $cur
    }
}

# ---------------------------------------------------------------- finding Deadlock

function Test-DeadlockDir($dir) {
    return ($dir -and (Test-Path -LiteralPath (Join-Path $dir 'game\citadel\gameinfo.gi')))
}

# Reads where Steam is from the registry, then Steam's own list of library folders.
function Get-DeadlockDir {
    if ($Deadlock) {
        if (Test-DeadlockDir $Deadlock) { return [IO.Path]::GetFullPath($Deadlock) }
        throw "There's no game\citadel\gameinfo.gi in $Deadlock, so that isn't a Deadlock folder."
    }
    $libs = New-Object System.Collections.Generic.List[string]
    $user = (Get-ItemProperty 'HKCU:\Software\Valve\Steam' -Name SteamPath -ErrorAction SilentlyContinue).SteamPath
    $pc = (Get-ItemProperty 'HKLM:\SOFTWARE\WOW6432Node\Valve\Steam' -Name InstallPath -ErrorAction SilentlyContinue).InstallPath
    foreach ($p in @($user, $pc, 'C:\Program Files (x86)\Steam', 'C:\Program Files\Steam')) {
        if ($p -and (Test-Path -LiteralPath $p)) { $libs.Add([IO.Path]::GetFullPath($p)) }
    }
    foreach ($steam in @($libs)) {
        $list = Join-Path $steam 'steamapps\libraryfolders.vdf'
        if (Test-Path -LiteralPath $list) {
            foreach ($m in [regex]::Matches([IO.File]::ReadAllText($list), '"path"\s+"([^"]+)"')) {
                $libs.Add($m.Groups[1].Value.Replace('\\', '\'))
            }
        }
    }
    foreach ($lib in $libs) {
        $d = "$($lib.TrimEnd('\'))\steamapps\common\Deadlock"
        if (Test-DeadlockDir $d) { return [IO.Path]::GetFullPath($d) }
    }
    if ($Yes) { throw "Couldn't find Deadlock. Add -Deadlock with the path to it." }
    Say "Couldn't find Deadlock on its own." Yellow
    Say 'In Steam, right-click Deadlock, then Manage, then Browse local files, and copy that folder''s path.'
    $p = (Read-Host 'Paste the path here').Trim().Trim('"')
    if (Test-DeadlockDir $p) { return [IO.Path]::GetFullPath($p) }
    throw "There's no game\citadel\gameinfo.gi in there, so that isn't a Deadlock folder."
}

# A quick fingerprint of one of Valve's maps: MD5 of the first 1 MB, plus the file size.
function Get-MapSignature($path) {
    $file = [IO.File]::OpenRead($path)
    try { $buf = New-Object byte[] 1048576; $n = $file.Read($buf, 0, $buf.Length) } finally { $file.Close() }
    $md5 = [BitConverter]::ToString([Security.Cryptography.MD5]::Create().ComputeHash($buf, 0, $n)).Replace('-', '').ToLower()
    return "${md5}_$((Get-Item -LiteralPath $path).Length)"
}

# ---------------------------------------------------------------- gameinfo.gi
# The game only loads mods if the SearchPaths block in gameinfo.gi lists citadel/addons. Our version of the
# block goes between two marker comments, and the original block is saved in project_sol_install.json.

$MarkStart = '// Project Sol - Start'
$MarkEnd = '// Project Sol - End'

function Get-SearchPaths($text) {
    $m = [regex]::Match($text, '(?s)(?m:^)[ \t]*SearchPaths\s*\{.*?\}')
    if (-not $m.Success) { throw 'gameinfo.gi has no SearchPaths block, so it can''t be set up. Verify Deadlock in Steam and try again.' }
    return $m
}

function Test-AddonsOn($text) {
    $block = (Get-SearchPaths $text).Value
    return ($block -match '(?m)^[ \t]*Game[ \t]+"?citadel[/\\]addons"?[ \t]*(//.*)?\r?$' -and
            $block -match '(?m)^[ \t]*Mod[ \t]+"?citadel"?[ \t]*(//.*)?\r?$')
}

function Add-AddonPaths($text) {
    $nl = if ($text.Contains("`r`n")) { "`r`n" } else { "`n" }
    $m = Get-SearchPaths $text
    $original = $m.Value
    $indent = [regex]::Match($original, '^[ \t]*').Value
    $inside = $original.Substring($original.IndexOf('{') + 1)
    $inside = $inside.Substring(0, $inside.LastIndexOf('}'))
    # keep every line that isn't one of the basic paths, then add the full list in the right order
    $inside = [regex]::Replace($inside, '(?m)^[ \t]*(Game|Mod|Write)[ \t]+"?(citadel|core|citadel[/\\]addons)"?[ \t]*(//.*)?\r?$\n?', '')
    $paths = foreach ($p in 'Game citadel/addons', 'Mod citadel', 'Write citadel', 'Game citadel', 'Mod core', 'Write core', 'Game core') {
        $kind, $where = $p.Split(' ')
        $indent + "`t" + $kind.PadRight(20) + $where + $nl
    }
    $block = $MarkStart + $nl + $indent + 'SearchPaths' + $nl + $indent + '{' + $inside.TrimEnd() + $nl + ($paths -join '') + $indent + '}' + $nl + $MarkEnd
    return $text.Substring(0, $m.Index) + $block + $text.Substring($m.Index + $m.Length)
}

# Puts the original block back where ours is. Returns nothing if our block isn't there.
function Restore-SearchPaths($text, $original) {
    $i = $text.IndexOf($MarkStart); $j = $text.IndexOf($MarkEnd)
    if (-not $original -or $i -lt 0 -or $j -lt $i) { return $null }
    return $text.Substring(0, $i) + $original + $text.Substring($j + $MarkEnd.Length)
}

# ---------------------------------------------------------------- whose file is it?

# The MD5 of every map Project Sol has put on this PC: the ones in this download, plus the ones in the record.
function Get-OurMD5s {
    $list = @($Maps | ForEach-Object { if ($_.Build) { $_.Build.md5 } }) + $OlderMaps
    if ($Record) {
        $list += $Record.md5        # how 1.0 saved it
        $list += $Record.our_md5s
        if ($Record.maps) { $list += $Maps | ForEach-Object { $Record.maps.($_.Id).md5 } }
    }
    return @($list | Where-Object { $_ } | Select-Object -Unique)
}

# True only if the file is exactly one of our maps. Anything else belongs to somebody else and is never deleted.
function Test-OurMap($path) { return ((Get-OurMD5s) -contains (Get-MD5 $path)) }

# Everything in addons that isn't one of our two maps. Replays (.dem) and Mod Manager's own note don't count as mods.
function Get-OtherMods {
    if (-not (Test-Path -LiteralPath $Addons)) { return @() }
    $ours = $Maps | ForEach-Object { $_.Target }
    return @(Get-ChildItem -LiteralPath $Addons -Recurse -File -Force |
        Where-Object { $ours -notcontains $_.FullName -and $_.Extension -ne '.dem' -and $_.Name -ne '.dmm.json' -and $_.Extension -ne '.psol_tmp' })
}

# ---------------------------------------------------------------- start

function Start-Install {
    # ---- look at everything first, change nothing ----
    foreach ($m in $Maps) {
        $m.Source = Join-Path $Here $m.File
        if (-not (Test-Path -LiteralPath $m.Source) -or -not $m.Build -or -not $m.Build.md5) {
            throw "$($m.File) or $($m.Info) is missing from the files folder. Extract the whole zip again."
        }
    }
    foreach ($m in $Maps) {
        $stock = Join-Path $Citadel "maps\$($m.Id).vpk"
        if (-not (Test-Path -LiteralPath $stock)) { throw "Valve's own $($m.Id).vpk is missing. Verify Deadlock in Steam and try again." }
        if ((Get-MapSignature $stock) -ne $m.Build.source_map_signature) {
            Say "Valve has changed $($m.Name) since this version of Project Sol was made, so it might not match the game anymore." Yellow
            Say 'Check the GitHub page for a newer version first.' Yellow
            if (-not (Ask 'Install anyway?')) { Say 'Stopped. Nothing was changed.'; return }
        }
    }

    $backups = @{}      # map id -> where another mod's file was moved to
    if ($Record -and $Record.replaced_files) {
        foreach ($p in $Record.replaced_files.PSObject.Properties) { if (Test-Path -LiteralPath (Join-Path $Citadel $p.Value)) { $backups[$p.Name] = $p.Value } }
    }
    Say 'Checking what is already in the addons folder...'
    $space = 100MB
    foreach ($m in $Maps) {
        $space += (Get-Item -LiteralPath $m.Source).Length
        $m.SomeoneElses = (Test-Path -LiteralPath $m.Target) -and -not (Test-OurMap $m.Target)
        if ($m.SomeoneElses) {
            $name = "project_sol_backup\$($m.Id).vpk"; $n = 2
            while (Test-Path -LiteralPath (Join-Path $Citadel $name)) { $name = "project_sol_backup\$($m.Id) ($n).vpk"; $n++ }
            $backups[$m.Id] = $name
        }
    }
    $free = (New-Object IO.DriveInfo ([IO.Path]::GetPathRoot($Citadel))).AvailableFreeSpace
    if ($free -lt $space) { throw ('Not enough free space on the drive Deadlock is on. It needs about {0:N1} GB.' -f ($space / 1GB)) }

    $oldInfo = Read-GameInfo $GameInfo
    $addonsWereOn = Test-AddonsOn $oldInfo
    $newInfo = $oldInfo; $original = $null
    if ($Record) { $original = $Record.orig_searchpaths }
    if (-not $addonsWereOn) {
        Stop-IfReadOnly $GameInfo
        $original = (Get-SearchPaths $oldInfo).Value
        $newInfo = Add-AddonPaths $oldInfo
        if (-not (Test-AddonsOn $newInfo)) { throw 'The edit to gameinfo.gi came out wrong, so nothing was changed.' }
    }

    # ---- say what is about to happen ----
    Say ''
    Say 'This will:' Cyan
    foreach ($m in $Maps) {
        if ($m.SomeoneElses) { Say "  - move another mod's $($m.Id).vpk to $($backups[$m.Id]) (uninstalling puts it back)" Yellow }
        Say ('  - copy the {0} map to addons\maps\{1}.vpk ({2:N1} GB)' -f $m.Name, $m.Id, ((Get-Item -LiteralPath $m.Source).Length / 1GB))
    }
    if ($addonsWereOn) { Say '  - leave gameinfo.gi alone, since it already loads the addons folder' }
    else { Say '  - edit gameinfo.gi so the game loads the addons folder, and save a copy of it first' }
    Say '  - write project_sol_install.json, so uninstalling knows what to undo'

    $sleeping = @(Get-OtherMods | Where-Object { $_.DirectoryName -eq $Addons -and $_.Name -match '^pak\d+_dir\.vpk$' })
    if (-not $addonsWereOn -and $sleeping.Count -gt 0) {
        Say ''
        Say "Heads up: you have $($sleeping.Count) other mod(s) in the addons folder that are switched off right now:" Yellow
        foreach ($f in $sleeping) { Say "  $($f.Name)" Yellow }
        Say 'Project Sol needs the addons folder switched on, and that switches those on too. If one is out of date,' Yellow
        Say 'Deadlock can crash when it starts with an error about a "layout file". Old HUD and menu mods do this.' Yellow
        Say 'Update or remove the old ones if that happens.' Yellow
    }
    Say ''
    if ($Preview) { Say 'This was only a preview. Nothing was changed.' Green; return }
    if (-not (Ask 'Go ahead?')) { Say 'Stopped. Nothing was changed.'; return }

    # ---- copy next to where the maps go, and check the copies before touching anything ----
    New-Item -ItemType Directory -Force (Join-Path $Addons 'maps') | Out-Null
    try {
        foreach ($m in $Maps) {
            Say "Copying $($m.Name). This can take a minute..."
            Copy-Item -LiteralPath $m.Source -Destination "$($m.Target).psol_tmp" -Force
            if ((Get-MD5 "$($m.Target).psol_tmp") -ne $m.Build.md5) {
                throw "The $($m.Name) map is damaged (its MD5 doesn't match). Download Project Sol again. Nothing was changed."
            }
        }

        # ---- write the record first, so even an interrupted install can be undone ----
        $mapRecord = @{}
        foreach ($m in $Maps) { $mapRecord[$m.Id] = @{ build_name = $m.Build.build_name; md5 = $m.Build.md5; size_bytes = $m.Build.size_bytes } }
        $newRecord = [ordered]@{
            mod = 'Project Sol'; version = $Version; maps = $mapRecord
            our_md5s = @(Get-OurMD5s)
            installed_files = @($Maps | ForEach-Object { "addons\maps\$($_.Id).vpk" })
            replaced_files = $backups; orig_searchpaths = $original; installed = (Get-Date).ToString('s')
        }
        [IO.File]::WriteAllText($RecordFile, ($newRecord | ConvertTo-Json -Depth 5))

        # ---- swap the maps in ----
        foreach ($m in $Maps) {
            if ($m.SomeoneElses) {
                $to = Join-Path $Citadel $backups[$m.Id]
                New-Item -ItemType Directory -Force (Split-Path -Parent $to) | Out-Null
                Move-Item -LiteralPath $m.Target -Destination $to
                Say "Moved another mod's $($m.Id).vpk to $($backups[$m.Id])"
            }
            Move-Item -LiteralPath "$($m.Target).psol_tmp" -Destination $m.Target -Force
            Say "Installed $($m.Name)"
        }
    } finally {
        foreach ($m in $Maps) { if (Test-Path -LiteralPath "$($m.Target).psol_tmp") { Remove-Item -LiteralPath "$($m.Target).psol_tmp" -Force } }
        Remove-EmptyFolders (Join-Path $Addons 'maps') $Citadel
    }

    if (-not $addonsWereOn) {
        Write-GameInfo "$GameInfo.project_sol_backup" $oldInfo
        Write-GameInfo $GameInfo $newInfo
        Say 'Edited gameinfo.gi (the old one is saved as gameinfo.gi.project_sol_backup)'
    }
    Say ''
    Say 'Project Sol is installed. Start Deadlock and have fun!' Green
    Say 'If a Deadlock update turns the map back to normal, run Install.bat again.'
}

function Start-Uninstall {
    # ---- look first ----
    Say 'Checking what is installed...'
    foreach ($m in $Maps) {
        $m.There = Test-Path -LiteralPath $m.Target
        $m.Ours = $m.There -and (Test-OurMap $m.Target)
        $m.Backup = $null
        if ($Record -and $Record.replaced_files -and $Record.replaced_files.($m.Id)) {
            $b = Join-Path $Citadel $Record.replaced_files.($m.Id)
            if (Test-Path -LiteralPath $b) { $m.Backup = $b }
        }
    }
    $oldInfo = Read-GameInfo $GameInfo
    $original = $null
    if ($Record) { $original = $Record.orig_searchpaths }
    if (-not $original -and (Test-Path -LiteralPath "$GameInfo.project_sol_backup")) { $original = (Get-SearchPaths (Read-GameInfo "$GameInfo.project_sol_backup")).Value }
    $newInfo = Restore-SearchPaths $oldInfo $original
    # other mods still need the addons folder switched on, and that includes any map we're leaving or putting back
    $othersLeft = (Get-OtherMods).Count -gt 0 -or @($Maps | Where-Object { $_.Backup -or ($_.There -and -not $_.Ours) }).Count -gt 0
    if ($newInfo -and -not $othersLeft) { Stop-IfReadOnly $GameInfo }
    $oldFolder = if ($env:LOCALAPPDATA) { Join-Path $env:LOCALAPPDATA 'ProjectSolInstaller' }

    # ---- say what is about to happen ----
    $plan = New-Object System.Collections.Generic.List[string]
    foreach ($m in $Maps) {
        if ($m.Ours) { $plan.Add("delete addons\maps\$($m.Id).vpk") }
        if ($m.Backup -and ($m.Ours -or -not $m.There)) { $plan.Add("put the $($m.Id).vpk from your other mod back") }
    }
    if ($newInfo -and -not $othersLeft) { $plan.Add('put the original lines back in gameinfo.gi') }
    if ($Record) { $plan.Add('delete project_sol_install.json') }
    if ($oldFolder -and (Test-Path -LiteralPath $oldFolder)) { $plan.Add("delete $oldFolder (left by the 1.0 installer)") }
    foreach ($m in $Maps) {
        if ($m.There -and -not $m.Ours) {
            Say "addons\maps\$($m.Id).vpk isn't a Project Sol map, so it will be left alone." Yellow
            if ($m.Backup) { Say "An older file from another mod is still saved in $($m.Backup)" Yellow }
        }
    }
    if ($newInfo -and $othersLeft) { Say 'You have other mods in the addons folder, so gameinfo.gi stays as it is to keep them working.' }
    if ($plan.Count -eq 0) { Say 'Project Sol is not installed. There is nothing to remove.' Green; return }
    Say ''
    Say 'This will:' Cyan
    foreach ($line in $plan) { Say "  - $line" }
    Say ''
    if ($Preview) { Say 'This was only a preview. Nothing was changed.' Green; return }
    if (-not (Ask 'Go ahead?')) { Say 'Stopped. Nothing was changed.'; return }

    # ---- do it ----
    foreach ($m in $Maps) {
        if ($m.Ours) { Remove-Item -LiteralPath $m.Target -Force; Say "Deleted $($m.Name)" }
        if ($m.Backup -and ($m.Ours -or -not $m.There)) {
            New-Item -ItemType Directory -Force (Split-Path -Parent $m.Target) | Out-Null
            Move-Item -LiteralPath $m.Backup -Destination $m.Target
            Say "Put the $($m.Id).vpk from your other mod back"
        }
    }
    if ($newInfo -and -not $othersLeft) {
        Write-GameInfo $GameInfo $newInfo
        if (Test-Path -LiteralPath "$GameInfo.project_sol_backup") { Remove-Item -LiteralPath "$GameInfo.project_sol_backup" -Force }
        Say 'Put the original lines back in gameinfo.gi'
    }
    if (Test-Path -LiteralPath $RecordFile) { Remove-Item -LiteralPath $RecordFile -Force }
    if ($oldFolder -and (Test-Path -LiteralPath $oldFolder)) { Remove-Item -LiteralPath $oldFolder -Recurse -Force }
    Remove-EmptyFolders (Join-Path $Addons 'maps') $Citadel
    Remove-EmptyFolders (Join-Path $Citadel 'project_sol_backup') $Citadel
    Say ''
    Say 'Project Sol is uninstalled.' Green
}

try {
    Say ''
    Say "Project Sol $Version" Cyan
    if (Get-Process -Name deadlock, project8 -ErrorAction SilentlyContinue) { throw 'Deadlock is running. Close it and try again.' }

    $game = Get-DeadlockDir
    Say "Found Deadlock: $game"
    $Citadel = Join-Path $game 'game\citadel'
    $Addons = Join-Path $Citadel 'addons'
    $GameInfo = Join-Path $Citadel 'gameinfo.gi'
    $RecordFile = Join-Path $Citadel 'project_sol_install.json'
    $Record = Read-Json $RecordFile
    foreach ($m in $Maps) {
        $m.Target = Join-Path $Addons "maps\$($m.Id).vpk"
        $m.Build = Read-Json (Join-Path $Here $m.Info)
    }
    if ($Uninstall) { Start-Uninstall } else { Start-Install }
    exit 0
} catch [UnauthorizedAccessException] {
    Say "Windows wouldn't let the script change a file: $($_.Exception.Message)" Red
    Say 'Make sure Deadlock and Steam are closed, then try again.' Red
    exit 1
} catch {
    Say $_.Exception.Message Red
    exit 1
}
