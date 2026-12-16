# Project Sol installer

This folder is everything in the [download](../../../releases/latest) except the two map files, which are too big to keep here.

There's no program to install with, just one script you can read: [`files/project_sol.ps1`](files/project_sol.ps1). `Install.bat` and `Uninstall.bat` only start it.

## What it does

Installing:

1. Finds Deadlock through Steam
2. Checks that Valve's maps are the version this build was made for
3. Checks if another mod already has a file where our maps go
4. Shows you everything it's about to change and asks before doing it
5. Copies the maps, then checks their MD5 before putting them in place
6. If another mod's map was there, moves it to `project_sol_backup`
7. Edits `gameinfo.gi` so the game loads the `addons` folder, and saves a copy first
8. Writes `project_sol_install.json` so uninstalling knows what to undo

Uninstalling deletes our maps, puts back any map it moved, and puts the original lines back in `gameinfo.gi`. If you have other mods, it leaves `gameinfo.gi` alone so they keep working. A map is only deleted if its MD5 matches one of ours.

## What it doesn't do

- It doesn't connect to the internet
- It doesn't ask for administrator
- It doesn't change Valve's map files
- It doesn't change the registry (it reads it once to find Steam)
- It doesn't stay running after it's done

## See what it would do first

Open PowerShell in the extracted folder and run:

```powershell
powershell -ExecutionPolicy Bypass -File files\project_sol.ps1 -Preview
```

It shows the plan and stops there. Add `-Uninstall` to preview uninstalling.

## Check that your download matches

The files here are the exact same ones that are in the zip. To compare one, run `Get-FileHash` on your copy and on the one from here:

```powershell
Get-FileHash files\project_sol.ps1
```

The MD5 of each map is in [`build_info.json`](files/build_info.json) and [`hideout_build_info.json`](files/hideout_build_info.json). The script checks them for you.

## License

[MIT](LICENSE.txt). Two small functions in the script come from [Daylock](https://github.com/NotMurPh/daylock), which is also MIT ([its license](DAYLOCK_LICENSE.txt)). This covers the installer, not the maps or anything that belongs to Valve.
