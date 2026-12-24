<p align="center">
  <a href="https://youtu.be/X2tvvTuPnpE"><img src="images/trailer.jpg" alt="Watch the Project Sol launch trailer on YouTube" width="100%"></a>
</p>

<h1 align="center">Project Sol</h1>

## ⚠️ Project Sol is broken right now

Valve updated Midtown on December 22, and version 1.2 doesn't work with the new map.

I ran into some technical difficulties with the new render, so the fixed version isn't coming out today. The Broker is set to leave tomorrow, December 25, and the map would have needed another render after that anyway. So I'm waiting until the map is reset, and then I'll render the new version. I apologize, but it is what it is.

**Going forward:** whenever Valve updates the map, I have to re-render it before the mod works properly again, so expect a wait after map updates.

**Until then:** please don't install 1.2. If you already have it, close Deadlock and run `Uninstall.bat` to go back to the normal game.

<p align="center">
  A free mod that brings daytime to Midtown and the Hideout with path-traced lighting.
</p>

<p align="center">
  <a href="../../releases/latest"><b>Download the latest version</b></a>
  &nbsp;·&nbsp;
  <a href="https://youtu.be/X2tvvTuPnpE"><b>Watch the trailer</b></a>
  &nbsp;·&nbsp;
  <a href="CHANGELOG.md"><b>Changelog</b></a>
  &nbsp;·&nbsp;
  <a href="https://ko-fi.com/projectsol"><b>Support me on Ko-fi</b></a>
</p>

## What is this?

Project Sol is a comprehensive lighting overhaul of Midtown from Deadlock. It's the same map and the same geometry, only the lighting has been reworked. The Hideout is included too.

This is not a cinematic mod made for making videos with. It's intended for play.

Performance is generally the same as the normal game. It may be slightly worse if your GPU is low on VRAM.

It installs with a script you can read before you run it, and you can uninstall it whenever you want.

## New in 1.2

![Sunny brick street comparing 1.1 base-texture bounce on the left with 1.2 real painted colors on the right](images/1.2/colors-sunny-street.jpg)

This one upgrades how light moves through the maps and bounces off surfaces. Both maps have been fully re-rendered.

- Bounced light now uses real painted vertex colors and paint masks instead of plain base textures
- Mitigated white ceiling-wall seam blooms in Hideout and Midtown
- Glass panes restored to seal skylight leaks through painted fake-interior windows
- Shiny/metallic bounces, per-pixel roughness and metalness, softer area/tube light falloff, improved reflection shading, backlit banners and foliage, bounced volumetric haze, and matching hero/prop lighting
- Direct sun renderer upgrades (tinted glass, glossy sun bounce, sunlit haze) ready for the post-winter release

These are fixes and upgrades to my own render pipeline, not Valve's. There's nothing wrong with the lighting in the base game, and this update only changes the lighting in this mod.

The picture is a preview from my test renderer at the same exposure on both sides. See the rest in the [changelog](CHANGELOG.md#12).

## Future versions

This version of Project Sol is made specifically for the winter holiday update, so it's a limited time thing. A future release will have a more conventional version of Midtown and the Hideout with a sunny, open sky, alongside an overcast version.

## Deadlock Mod Manager

I've contacted the team behind Deadlock Mod Manager, and we're working towards getting Project Sol released on there.

## Features

- Custom skybox with an overcast winter sky
- The entire map redone with path tracing, up to 32,768 paths per point and 8 bounces ([here's the math](lighting-math.md))
- All 200 reflections redone to match the daytime, with the right colors and glowing signs ([before and after](CHANGELOG.md#11))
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
- It shows you what it's going to change and asks first
- Works alongside your other mods, and if one of them has its own Midtown or Hideout, that file is kept safe and put back when you uninstall
- Uninstalling puts the normal game back

## Screenshots

| | |
|---|---|
| ![City skyline in the snow](images/skyline.jpg) | ![Christmas tree and statue](images/christmas-tree.jpg) |
| ![Salt and Chalk corner](images/salt-and-chalk.jpg) | ![Neon street with ornaments](images/neon-street.jpg) |
| ![Town square and clock tower](images/clock-tower.jpg) | ![Street crossing and bridge](images/crossing.jpg) |

## Install

1. Download **Project.Sol.1.2.zip** from the [latest release](../../releases/latest).
2. Right-click it and choose **Extract All**. Don't run it from inside the zip.
3. Close Deadlock.
4. Double-click **Install.bat**. It shows you what it's going to do, then you type `y` and press Enter.

The download is 1.0 GB. You need about 6 GB of free space while installing, and the installed maps use about 2 GB.

This is what you'll see:

```
Project Sol 1.2
Found Deadlock: C:\Program Files (x86)\Steam\steamapps\common\Deadlock
Checking what is already in the addons folder...

This will:
  - copy the Midtown map to addons\maps\dl_midtown.vpk (1.4 GB)
  - copy the Hideout map to addons\maps\dl_hideout.vpk (0.5 GB)
  - edit gameinfo.gi so the game loads the addons folder, and save a copy of it first
  - write project_sol_install.json, so uninstalling knows what to undo

Go ahead? [y/n]: y
Copying Midtown. This can take a minute...
Copying Hideout. This can take a minute...
Installed Midtown
Installed Hideout
Edited gameinfo.gi (the old one is saved as gameinfo.gi.project_sol_backup)

Project Sol is installed. Start Deadlock and have fun!
If a Deadlock update turns the map back to normal, run Install.bat again.
```

<details>
<summary><b>The script won't run, or you'd rather not use it? Install it by hand</b></summary>

<br>

Some Windows 11 PCs have Smart App Control turned on, and it can block downloaded scripts without giving you a "Run anyway" button. You don't have to turn it off, you can just copy the files yourself. The script does the same thing:

1. Extract the zip and close Deadlock.
2. In Steam, right-click **Deadlock**, then **Manage**, then **Browse local files**. Open `game`, then `citadel`.
3. Copy the `addons` folder from the mod's `files` folder into `citadel`. If you already have an `addons` folder, let Windows merge them. If Windows says there's already a `dl_midtown.vpk` or `dl_hideout.vpk` from another mod, move that one somewhere safe first.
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

Double-click **Uninstall.bat**. It removes the maps and restores the original game setup. It works for older versions too.

## Questions

**Windows says it protected my PC.**
It does that with downloaded files that aren't signed. Click **More info**, then **Run anyway**. If there's no Run anyway button, [install it by hand](#install).

**It says Valve has changed a map.**
Valve updated the map after this version came out. Check back here for a new one.

**Deadlock crashes with an error about a "layout file".**
That's usually an old HUD or menu mod in your `addons` folder. Project Sol has to switch that folder on, which switches on everything else in it too. Update or remove the old mods and try again. Project Sol only has maps in it, no menu files.

**What does the installer change?**
In `Deadlock\game\citadel`:

- It adds `dl_midtown.vpk` and `dl_hideout.vpk` to `addons\maps`.
- It edits `gameinfo.gi` so the game loads the addons folder, and saves a backup first.
- It adds `project_sol_install.json`, a small record that uninstalling uses.
- If another mod already had one of those maps, it moves that file to `project_sol_backup` and puts it back when you uninstall.

That's everything. It doesn't go online or need administrator, and Valve's own map files don't get changed.

**Is it open source?**
The installer is. It's one script, and everything in the download except the two map files is in the [installer folder](installer), so you can read all of it. The maps are Deadlock map files, with no programs or scripts in them.

The lighting code is not open source, and there are no plans to release it right now. It's still unfinished, and I'm not comfortable sharing it in this state. If that changes, it would be after the full version of the mod is released, once the winter update is over and the map goes back to normal.

## How the lighting works

I wrote up the math behind the path tracer, how the lamps were picked, and how it was optimized. It's on [its own page](lighting-math.md) since it's pretty long.

## Support the mod

The mod is free and it's staying free. If you want to support it, I have a [Ko-fi](https://ko-fi.com/projectsol).

## Credits

Project Sol started from [Daylock](https://github.com/NotMurPh/daylock) by NotMurPh ([MIT license](DAYLOCK_LICENSE.txt)). The code that reads and builds the maps is based on it. The path tracer, lamps, light fitting and installer are new.

I used AI to diagnose issues between my light bake and Deadlock's engine. The render itself was done on my own computer and my own hardware, and I art directed it by hand.

This is a fan project and isn't made or endorsed by Valve. Deadlock and its maps, art and characters belong to them.
