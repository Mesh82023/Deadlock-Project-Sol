# Project Sol installer

This is the source code for `Project Sol Installer.exe`, the one in the [download](../../../releases/latest).

It's written in Go and only uses the standard library. The window is a web page that the installer runs on your own PC at `127.0.0.1`, opened in Edge, Chrome or Brave. The installer doesn't download or upload anything.

## What it does

Installing:

1. Finds Deadlock through Steam
2. Checks that Valve's maps are the version this build was made for
3. Edits `gameinfo.gi` so the game loads the `addons` folder, and saves a backup first
4. Copies the maps to `addons\maps` and checks their MD5
5. Writes `project_sol_install.json` so uninstalling knows what to remove

Uninstalling deletes the maps and puts `gameinfo.gi` back. If you have other mods in `addons`, it leaves the addon setting on so they keep working.

It also makes a `ProjectSolInstaller` folder in `%LOCALAPPDATA%` for its icon and window settings. You can delete that any time.

## Where to look

- `installer.go`: installing, uninstalling and verifying
- `detect.go`: finding Deadlock, editing `gameinfo.gi`, and the checks
- `main.go`: starts the window and handles the buttons
- `win32_windows.go`: Windows stuff like the registry, the folder picker and closing the game
- `ui`: the window itself
- `make_syso.py`: makes `rsrc_windows_amd64.syso`, which is the icon and app info
- `project_sol.ps1`: backup script that installs without the exe

## Build it yourself

You need [Go](https://go.dev/dl/). In this folder, run this in PowerShell:

```powershell
$env:CGO_ENABLED = "0"; go build -trimpath -ldflags "-s -w -H windowsgui" -o "Project Sol Installer.exe" .
```

With Go 1.27.4 on 64-bit Windows you should get the exact same file as the one in the 1.0 download. Its SHA-256 is:

```
24A79DD88543BA3B9ED59722A6BB49BCED00CA347AFE1E8D5CF8AC30C6C325B9
```

You can check yours with `Get-FileHash "Project Sol Installer.exe"`.

## License

[MIT](LICENSE). Two small functions in `project_sol.ps1` come from [Daylock](https://github.com/NotMurPh/daylock), which is also MIT ([its license](../DAYLOCK_LICENSE.txt)). This covers the installer's code in this folder, not the maps or anything that belongs to Valve.
