<p align="center">
  <a href="https://youtu.be/X2tvvTuPnpE"><img src="images/trailer.jpg" alt="Watch the Project Sol launch trailer on YouTube" width="100%"></a>
</p>

<h1 align="center">Project Sol</h1>

<p align="center">
  <b>Deadlock in daylight.</b><br>
  A free, fan-made mod that brings daytime to Midtown and the Hideout, with path-traced lighting.
</p>

<p align="center">
  <a href="../../releases/latest"><b>Download the latest version</b></a>
  &nbsp;·&nbsp;
  <a href="https://youtu.be/X2tvvTuPnpE"><b>Watch the trailer</b></a>
  &nbsp;·&nbsp;
  <a href="https://ko-fi.com/projectsol"><b>Support me on Ko-fi</b></a>
</p>

## What is this?

Project Sol is a comprehensive lighting overhaul of Midtown from Deadlock. It's the same map with the same geometry. Only the lighting has been reworked. The Hideout got the same treatment.

This is not a cinematic mod made for making videos with. It's intended for play.

Performance is generally the same as the normal game. It may be slightly worse on GPUs that are short on VRAM.

It comes with an installer that finds your game and sets everything up. If you don't like it, hit uninstall and you're back to the normal game. Your other mods stay where they are.

## Features

- **Custom skybox.** A new overcast winter sky over the whole city.
- **The entire map redone with path tracing.** Midtown and the Hideout are both fully relit, with up to 8,192 light paths per point and up to 8 bounces. [See the math](PATH_TRACING.md).
- **Reflections redone.** Windows and shiny surfaces reflect the daytime city now.
- **Indoor lamps redone.** They're path traced too, so rooms still feel warm and lit.
- **Signs and neon toned down** so they look right in daylight.

## Competitive viability

The goal for this project was a map that both looked good and was viable for competitive play.

A lot of that came down to balancing the light, so there's no harsh transition between the exterior and the interior. You aren't walking out of a dark room into blinding daylight, or losing somebody in a doorway because it's much darker than the street.

If something looks cool but makes people harder to see, visibility wins.

- Heroes are lit by the same light as the street or room they're standing in
- The thick green and orange street fog is gone, with a light, even haze in its place
- All the lighting is worked out ahead of time, so your PC isn't path tracing anything while you play

If you find a spot where someone is hard to see, please [open an issue](../../issues) with a screenshot and where you were standing. I want to fix those.

## Mod details

- One-click installer that finds Deadlock by itself
- Checks every map file after copying it
- Warns you if Valve has updated a map
- Keeps your other mods
- One-click uninstall, back to the normal game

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

The download is 1.2 GB. You need about 6 GB of free space while installing, and the installed maps use about 2 GB.

<p align="center">
  <img src="images/installer.png" alt="The Project Sol installer, ready to install" width="520">
</p>

<details>
<summary><b>The installer won't open? Install it by hand</b></summary>

<br>

Some Windows 11 PCs have Smart App Control turned on, which can block small apps like this one with no "Run anyway" button. You don't need to turn it off. You can do the same thing yourself in a few minutes.

1. Extract the zip and close Deadlock.
2. In Steam, right-click **Deadlock**, then **Manage**, then **Browse local files**. Open `game`, then `citadel`.
3. Copy the `addons` folder from the mod's `files` folder into `citadel`. If you already have an `addons` folder, let Windows merge them.
4. Copy `dl_midtown.vpk` from the mod's `files` folder into `citadel\addons\maps`. That folder should now have both `dl_midtown.vpk` and `dl_hideout.vpk` in it.
5. Back in `citadel`, find `gameinfo.gi`. Make a copy of it somewhere safe first. You'll want it if you uninstall.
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

**To remove it:** delete the two `.vpk` files from `citadel\addons\maps` and put your copy of `gameinfo.gi` back. If you use other mods, leave `gameinfo.gi` alone.

**Stopped working after a Deadlock update?** The update probably reset `gameinfo.gi`. Do steps 5 and 6 again.

</details>

## Uninstall

Open **Project Sol Installer.exe** again and press **Uninstall**. It removes the maps and restores the original game setup.

## Questions

**Windows says it protected my PC.**
Yeah, it does that with small apps that aren't signed. Click **More info**, then **Run anyway**. If there's no Run anyway button, [install it by hand](#install).

**The installer says a stock map changed.**
Valve probably updated that map after I made this version. Check back here for a newer one.

**What does the installer change?**
Everything is inside `Deadlock\game\citadel`:

- It adds `dl_midtown.vpk` and `dl_hideout.vpk` to `addons\maps`.
- It edits `gameinfo.gi` so the game loads the addons folder, and saves a backup first.
- It adds `project_sol_install.json`, a small record that uninstalling uses.

Valve's own map files are not changed.

## How the lighting works

I put about 160 million points on the walls, floors and streets of Midtown, and followed around 593 billion light paths to work out how bright each one should be. It runs on NVIDIA OptiX, and the result is saved into the map, so your PC isn't tracing any rays while you play.

If you want the equations, how the lamps were picked, and how it was made fast enough to run in about an hour, it's all here: **[The math behind the lighting](PATH_TRACING.md)**

## Support the mod

Project Sol is free and it's staying free. If you're enjoying the daylight and want to help me keep working on it, you can [buy me a coffee on Ko-fi](https://ko-fi.com/projectsol). No pressure at all.

## Credits

This is a free fan project. Valve didn't make it and doesn't endorse or support it. Deadlock and its maps, art and characters all belong to them.
