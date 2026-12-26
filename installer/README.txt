Project Sol 1.3
===============

Daytime Midtown and Hideout for Deadlock.

INSTALL
  1. Extract the whole zip first. Don't run anything from inside it.
  2. Close Deadlock.
  3. Double-click Install.bat.
  It shows you everything it's about to change and waits for you to type y.

UNINSTALL
  Double-click Uninstall.bat. It also removes 1.0, 1.01-Hotfix, 1.1, and 1.2.

WHAT'S IN THIS FOLDER
  Install.bat, Uninstall.bat      start the script below, nothing else
  files\project_sol.ps1           the whole installer. It's plain text, open it in Notepad
  files\dl_midtown.vpk            the Midtown map
  files\addons\maps\dl_hideout.vpk  the Hideout map
  files\build_info.json           Midtown's checksum and the Valve map it was made for
  files\hideout_build_info.json   the same for the Hideout
  LICENSE.txt                     license for the installer (MIT)
  DAYLOCK_LICENSE.txt             license for Daylock, which Project Sol started from (MIT)

WHAT IT CHANGES (in Deadlock\game\citadel)
  addons\maps                     the two maps get copied here
  gameinfo.gi                     a few lines so the game loads the addons folder
  gameinfo.gi.project_sol_backup  a copy of gameinfo.gi from before that
  project_sol_install.json        a record of what was done, for uninstalling
  project_sol_backup              only if another mod already had one of these maps.
                                  Its file is kept here and put back when you uninstall
  It doesn't change Valve's maps, go online, or need administrator.

The script won't run, or you'd rather do it by hand? The steps are here:
https://github.com/Mesh82023/Deadlock-Project-Sol#install
