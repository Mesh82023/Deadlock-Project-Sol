# Changelog

Every release, what changed in it, and why.

## 1.01-Hotfix

This one is only about the installer. **The maps are the exact same files as 1.0**, so the game will look and run the same. If 1.0 works for you, you don't need to reinstall.

### The installer is now a script instead of an .exe

- **What changed:** `Project Sol Installer.exe` is gone. You run `Install.bat` or `Uninstall.bat` now, and they start one script, `files\project_sol.ps1`.
- **Why:** A lot of you didn't want to run an .exe you couldn't look inside, and that's fair. It also didn't open at all for some people.
- **What it does for you:** You can open the script in Notepad and read exactly what it does before you run it. The same files are in the [installer folder](installer).

### It asks before it changes anything

- **What changed:** The script lists everything it's about to do and waits for you to say yes. There's also a preview mode that only shows the list.
- **Why:** You should know what's being changed in your game folder before it happens.
- **What it does for you:** If you don't like something on the list, type `n` and nothing is touched.

### It doesn't delete other mods' maps anymore

- **What changed:** If another mod already has its own Midtown or Hideout map, that file gets moved to `project_sol_backup` and comes back when you uninstall. Uninstalling also checks that a map is really ours before deleting it.
- **Why:** 1.0 replaced whatever map was there without telling you, and uninstalling deleted whatever was in that spot. That was a bug. Thanks to TheProtagon for finding the problem and testing it ([#5](../../issues/5)).
- **What it does for you:** Your other map mods are safe. If 1.0 already replaced one, I can't bring that file back, so you'd have to download that mod again. Sorry about that.

### It only copies the two maps

- **What changed:** 1.0 could also copy extra files into your `addons` folder if a release had any. That's been taken out.
- **Why:** It never got used, and it could have replaced another mod's file with the same name. That's the bug in [#5](../../issues/5).
- **What it does for you:** The script can't overwrite your skins, HUDs or sounds, because it never writes to them.

### It warns you about mods that are switched off

- **What changed:** If you have mods in your `addons` folder that the game isn't loading right now, it lists them before installing.
- **Why:** Project Sol needs that folder switched on, and that switches on everything else in it too. An old HUD or menu mod can crash Deadlock when it starts, with an error about a "layout file". Project Sol doesn't have any menu files in it, so this looked like our maps crashing the game.
- **What it does for you:** If you see that error, you'll know where to look.

### Smaller changes

- The options to clear out your other mods and to skip checking the maps are gone. Your other mods are always left alone, and the maps are always checked.
- The installer doesn't open a browser window, run a local web page or offer to close Deadlock for you anymore. If the game is open, it asks you to close it.
- It doesn't make a `ProjectSolInstaller` folder in `%LOCALAPPDATA%` anymore. Uninstalling removes the one 1.0 made.
- It tells you if `gameinfo.gi` is set to read-only, before changing anything.
- `Uninstall.bat` can remove a 1.0 install too.
- The installer's license is in the download now.

## 1.0

The first release. Daytime versions of Midtown and the Hideout for the winter update, with path-traced lighting, a new winter sky, new reflections and indoor lamps.
