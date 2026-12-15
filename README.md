<p align="center">
  <a href="https://youtu.be/X2tvvTuPnpE"><img src="images/trailer.jpg" alt="Watch the Project Sol launch trailer on YouTube" width="100%"></a>
</p>

<h1 align="center">Project Sol</h1>

<p align="center">
  A free mod that brings daytime to Midtown and the Hideout with path-traced lighting.
</p>

<p align="center">
  <a href="../../releases/latest"><b>Download the latest version</b></a>
  &nbsp;·&nbsp;
  <a href="https://youtu.be/X2tvvTuPnpE"><b>Watch the trailer</b></a>
  &nbsp;·&nbsp;
  <a href="https://ko-fi.com/projectsol"><b>Support me on Ko-fi</b></a>
</p>

## What is this?

Project Sol is a comprehensive lighting overhaul of Midtown from Deadlock. It's the same map and the same geometry, only the lighting has been reworked. The Hideout is included too.

This is not a cinematic mod made for making videos with. It's intended for play.

Performance is generally the same as the normal game. It may be slightly worse if your GPU is low on VRAM.

There's an installer that sets it up for you, and you can uninstall it whenever you want.

## Future versions

This version of Project Sol is made specifically for the winter holiday update, so it's a limited time thing. A future release will have a more conventional version of Midtown and the Hideout with a sunny, open sky, alongside an overcast version.

## Features

- Custom skybox with an overcast winter sky
- The entire map redone with path tracing, up to 8,192 paths per point and 8 bounces ([here's the math](lighting-math.md))
- Reflections redone to match the daytime
- Indoor lamps redone, also path traced
- Neon and bright signs toned down

## Competitive viability

The goal for this project was a map that both looked good and was viable for competitive play.

I balanced the light so there isn't a harsh transition between the exterior and the interior. You aren't walking out of a dark room into blinding daylight, or losing somebody in a doorway because it's much darker than the street. If something looks cool but makes people harder to see, visibility wins.

Heroes are lit by the same light as the street or room they're in. The thick green and orange fog in the streets is gone too, there's just a light haze now.

If you find a spot where it's hard to see someone, [open an issue](../../issues) with a screenshot and where you were standing and I'll look at it.

## Mod details

- The installer finds Deadlock on its own
- Map files get checked after they're copied
- It warns you if Valve has updated a map
- Works alongside your other mods
- Uninstalling puts the normal game back

## Screenshots

| | |
|---|---|
| ![City skyline in the snow](images/skyline.jpg) | ![Christmas tree and statue](images/christmas-tree.jpg) |
| ![Salt and Chalk corner](images/salt-and-chalk.jpg) | ![Neon street with ornaments](images/neon-street.jpg) |
| ![Town square and clock tower](images/clock-tower.jpg) | ![Street crossing and bridge](images/crossing.jpg) |

## Install

1. Download **Project.Sol.zip** from the [latest release](../../releases/latest).
2. Right-click it and choose **Extract All**. Don't run the installer from inside the zip.
3. Close Deadlock.
4. Open **Project Sol Installer.exe** and press **Install Project Sol**.

The download is 1.1 GB. You need about 6 GB of free space while installing, and the installed maps use about 2 GB.

<p align="center">
  <img src="images/installer.png" alt="The Project Sol installer, ready to install" width="520">
</p>

<details>
<summary><b>The installer won't open? Install it by hand</b></summary>

<br>

Some Windows 11 PCs have Smart App Control turned on, and it can block the installer without giving you a "Run anyway" button. You don't have to turn it off, you can just copy the files yourself:

1. Extract the zip and close Deadlock.
2. In Steam, right-click **Deadlock**, then **Manage**, then **Browse local files**. Open `game`, then `citadel`.
3. Copy the `addons` folder from the mod's `files` folder into `citadel`. If you already have an `addons` folder, let Windows merge them.
4. Copy `dl_midtown.vpk` from the mod's `files` folder into `citadel\addons\maps`. That folder should now have both `dl_midtown.vpk` and `dl_hideout.vpk` in it.
5. Back in `citadel`, find `gameinfo.gi`. Make a copy of it somewhere first, you'll need it if you uninstall.
6. Open `gameinfo.gi` with Notepad and search for `SearchPaths`. Replace that word and everything in the `{ }` right under it with this:

```
		SearchPaths
		{
			Game_UILanguage     citadel_*LANGUAGE*
			Game_LowViolence    citadel_lv
			Game                citadel/addons
			Mod                 citadel
			Write               citadel
			Game                citadel
			Mod                 core
			Write               core
			Game                core
		}
```

7. Save it and start Deadlock.

If `citadel/addons` is already in there from another mod, skip steps 5 and 6.

To remove it, delete the two `.vpk` files from `citadel\addons\maps` and put your copy of `gameinfo.gi` back. If you use other mods, leave `gameinfo.gi` alone.

If it stops working after a Deadlock update, the update probably reset `gameinfo.gi`. Do steps 5 and 6 again.

</details>

## Uninstall

Open **Project Sol Installer.exe** again and press **Uninstall**. It removes the maps and restores the original game setup.

## Questions

**Windows says it protected my PC.**
It does that with apps that aren't signed. Click **More info**, then **Run anyway**. If there's no Run anyway button, [install it by hand](#install).

**The installer says a stock map changed.**
Valve probably updated the map after this version came out. Check back here for a new one.

**What does the installer change?**
In `Deadlock\game\citadel`:

- It adds `dl_midtown.vpk` and `dl_hideout.vpk` to `addons\maps`.
- It edits `gameinfo.gi` so the game loads the addons folder, and saves a backup first.
- It adds `project_sol_install.json`, a small record that uninstalling uses.

It also makes a small `ProjectSolInstaller` folder in `%LOCALAPPDATA%` for its icon and window settings. Valve's own map files don't get changed.

**Is it open source?**
The installer is open source. Its code is in the [installer folder](installer), and you can build it yourself and get the exact same file that's in the download.

The lighting code is not open source, and there are no plans to release it right now. It's still unfinished, and I'm not comfortable sharing it in this state. If that changes, it would be after the full version of the mod is released, once the winter update is over and the map goes back to normal.

## How the lighting works

I wrote up the math behind the path tracer, how the lamps were picked, and how it was optimized. It's on [its own page](lighting-math.md) since it's pretty long.

## Support the mod

The mod is free and it's staying free. If you want to support it, I have a [Ko-fi](https://ko-fi.com/projectsol).

## Credits

Project Sol started from [Daylock](https://github.com/NotMurPh/daylock) by NotMurPh ([MIT license](DAYLOCK_LICENSE.txt)). The code that reads and builds the maps is based on it. The path tracer, lamps, light fitting and installer are new.

I used AI to help write the installer and to diagnose issues between my light bake and Deadlock's engine. The render itself was done on my own computer with my own hardware, and I art directed it by hand.

This is a fan project and isn't made or endorsed by Valve. Deadlock and its maps, art and characters belong to them.
