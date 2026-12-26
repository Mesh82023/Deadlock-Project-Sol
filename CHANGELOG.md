# Changelog

Every release, what changed in it, and why.

## 1.3

This one gets Project Sol working again and fixes lighting mistakes I found in my renderer after 1.2. Both maps have been fully re-rendered on Valve's latest versions (Midtown from December 22, the Hideout from December 25), so the new Broker stalls, opened gifts and furniture are all there.

These are fixes to my own render pipeline, not Valve's. There's nothing wrong with the lighting in the base game, and this update only changes the lighting in this mod.

The pictures below are previews from my test renderer with the same exposure on both sides. Click one to see it in full resolution.

### Snow bounce

![Garage ceiling in Midtown comparing 1.2 without snow in the bounced light on the left with 1.3 snow bounce on the right](images/1.3/snow-bounce.jpg)

- Daylight now bounces off the snow on Midtown's streets
- Before, the renderer only saw the bare ground under it, so anything lit from below came out too dark
- Reflections now show the snow too
- In my tests, dark ceilings are about 1.6x brighter and the undersides of bridges and overhangs about 1.3x. This garage is one of the strongest spots

### Hideout corners

![Hideout ceiling corner showing bright white lines with no fix on the left and a clean corner in 1.3 on the right](images/1.3/hideout-corner.jpg)

- The white lines came from daylight hitting the hidden tops of the walls, above the ceiling. That space is now closed off, so the light never gets there
- This replaces the 1.2 mitigation, which also darkened some surfaces that were fine

### Hero lighting

![Light on heroes across a Hideout room, noisy in 1.2 on the left and smooth in 1.3 on the right](images/1.3/hero-light.jpg)

*A Hideout room from above. Each square is the light a hero gets when standing there.*

- Fixed a bug from 1.2 that stopped most of the light on heroes and props after only 48 paths
- In test spots, the typical error went from 11% to 1% in Midtown and from 27% to 4% in the Hideout
- Heroes in Midtown are also up to 10% brighter, because they now get the same daylight boost as the ground under them

### Curtains

![Purple Hideout curtains behind the Christmas tree, dull in 1.2 on the left and glowing in 1.3 on the right](images/1.3/curtains.jpg)

- 1.2 had a work in progress version of light passing through curtains. This is a more robust version of that
- The light now picks up the cloth's color on the way through
- Curtains are built from two layers, and 1.2 blocked light at both of them. They now count as one, so the ones in the Hideout are about 1.7x to 2.3x brighter
- Midtown's curtains, awnings and banners got the same upgrade and are about 1.7x brighter on average
- The moving curtain in the Hideout doesn't have this yet because it's a dynamic prop. I'll be looking into that next

### Under the hood (additional 1.3 upgrades)

- **More light points:** Midtown has 258 million, up from 160 million, and the Hideout has 155 million, up from 115 million. Lamp light is also averaged 16 times per point, which clears up most of the faint smudges on Hideout walls and about a third of them in Midtown
- **Every lamp counts:** Spots with more than 512 lamps nearby used to pick a few at random. Now all of them are added up
- **Globes, tubes and neon:** They now shine in every direction. Before, each one only lit whatever was on one side of it
- **Real windows:** 1.2 closed the tall Stock Exchange windows and the Hideout's stained glass skylight along with the painted ones. Daylight comes through those two again, and a few windows it missed near the edge of Midtown are now closed
- **Marble and gold:** Museum marble was about twice as bright as it should be in reflections, and light bouncing off gold and polished floors was too blurry
- **Lamps and sky:** 6 more Midtown lamps are turned down for daytime, and the Hideout now uses the same sky as Midtown
- **Render time:** Midtown took 4 hours 30 minutes, down from 5 hours 15 minutes, even with 60% more light points

### Christmas gifts (very early work in progress)

- **The problem:** The mod is a copy of the map from the day I made it. When Valve adds something after that, like an opened gift, it's invisible with the mod on
- **How I'm trying to fix it:** I'm working on a system that copies the new objects from Valve's map into mine, so they show up without a full render
- This is the first time Valve has ever dropped anything like this, so it's a very early work in progress feature. There will be additional testing

### Faster map updates (early testing)

> **Note:** This isn't part of 1.3. It will be used in the next small update if it proves viable.

![Midtown from above with the few spots that need new light after Valve's December 22 update in yellow](images/1.3/map-update.jpg)

- When Valve changes a map, the new system finds the spots where the light changed and only renders those again. For the December 22 update that's about 1% of Midtown
- In theory, updates to the mod after Valve map changes should be faster, but no promises yet

## 1.2

This one upgrades how light moves through the maps and bounces off surfaces. Both maps have been fully re-rendered with real painted colors in bounced light, real glass panes, ceiling-wall seam glow mitigation, shiny bounces, backlit banners and foliage, softer area and tube lamp falloff, improved reflection shading, bounced haze, and matching lighting on heroes and props.

These are fixes and upgrades to my own render pipeline, not Valve's. There's nothing wrong with the lighting in the base game, and this update only changes the lighting in this mod.

The pictures below are previews from my test renderer with the same exposure on both sides, so brightness changes are real. Click one to see it in full resolution.

### Real surface colors

![Sunny brick street comparing 1.1 base-texture bounce on the left with 1.2 real painted colors on the right](images/1.2/colors-sunny-street.jpg)

- Bounced light now uses the real painted color of each object, including vertex colors and paint masks (about 37% of Midtown)
- Before, the renderer only saw plain base textures, so indirect fill looked flatter and too bright
- Walls, brick, and shaded alleys now pick up richer color and depth from what's actually around them

### Ceiling-wall seam glow mitigation

![Hideout ceiling-wall corner showing bright white gutter bloom on the left and mitigated seam on the right](images/1.2/ceiling-seam-glow.jpg)

- Empty lightmap chart gutter texels could previously explode into bright white blooms along ceiling-wall seams in both Hideout and Midtown
- Anchoring and capping gutter texels heavily mitigates the white seam glow; because there is a physical geometry gap in Valve's map mesh in some corners, this is mitigated as cleanly as possible without distorting surrounding room lighting

### Under the hood (additional 1.2 upgrades)

- **Windows and light leaks:** Glass panes are back in the lighting scene — painted fake-interior windows are now solid so outdoor skylight stops leaking into closed rooms, and see-through glass tints incoming light and reflects at shallow angles
- **Area and tube light falloff:** Wide area and tube lights now fall off across their actual glowing surface instead of acting like a single pinpoint bulb, giving softer indoor pools on ceilings, walls, and columns
- **Shiny surfaces and rough metals:** Bounced light now includes real glossy and metallic reflections with per-pixel roughness and metalness (so bare brass trim stops blurring into painted wood next to it), natural grazing Fresnel highlights, and recovered rough-metal bounce energy
- **Reflection shading follow-up:** Sky pixels in reflections are no longer brightened twice, see-through window glass is now included inside reflections, reflected props match real indoor lighting probes instead of dark unlit silhouettes, and bare metals reflect as real metal
- **Backlit banners, awnings & foliage:** Light now passes through 40 thin cloth and foliage materials from both sides so curtains, awnings, and trees softly glow when backlit
- **Signs, lit windows & hero lighting:** Glowing signs bounce at daytime brightness, 5,665 lit fake-interior windows cast warm ledge spill, and light probes now use the same shiny, glass, and thin-fabric rules so heroes, creeps, and movable props match the rooms they walk through
- **Bounced haze lighting:** In the winter overcast maps, volumetric haze now gathers bounced sky light from all directions off nearby walls and streets instead of straight-up sky visibility alone

### Direct Sun renderer (for the post-winter release)

> **Note:** The current winter 1.2 maps still use the overcast snow sky. Everything in this section upgrades the **direct sun renderer** for the full non-winter version of the map coming out **after the winter update ends**.

![Sunlit glass dome over the red theater curtains in 1.1 on the left and the updated 1.2 direct sun renderer on the right](images/1.2/sun-glass-theater.jpg)

- Direct sunlight passing through tinted or stained glass now carries the glass color instead of a colorless shadow
- Sunlight bouncing off shiny metal and stone throws glossy sun reflections onto nearby walls and arches
- Bright first-bounce sunlight off sunlit colored and glossy surfaces is no longer cut off early, keeping full real bounced energy and color in shadowed pockets

![Sunny street comparing sky-only haze on the left with direct sun and bounced sunlight in the haze on the right](images/1.2/sun-haze.jpg)

*The sun + sky haze on the right is **exaggerated for visual effect** so you can clearly see what sunlight bouncing into the air adds. In-game sunny haze is tuned much subtler.*

- In the post-winter sunny mode, volumetric haze can now gather direct and bounced sunlight in addition to sky light, giving sunlit avenues warm depth while shaded alleys stay cooler and deeper

### Installer

- Still uses `Install.bat` / `Uninstall.bat` (`files\project_sol.ps1`), backs up other mods safely, and updates cleanly over 1.0, 1.01, and 1.1

## 1.1

This one is mostly a technical and graphics update. Both maps have been fully re-rendered with more accurate reflections and cleaner lighting in dark areas.

These are fixes to my own render pipeline, not Valve's. There's nothing wrong with the lighting in the base game, and this update only changes the lighting in this mod.

The biggest improvements right now are in interiors, since most of the ground outside is covered in snow. This also gets the lighting ready for the full release after the winter event ends.

1.01 is on the left and 1.1 is on the right. These are previews from my renderer with extra shiny floors to show the reflections. Click one to see it in 4K.

### Reflection direction

![A bus and a taxi. In 1.01 the floor shows the other side of the street, in 1.1 it shows the building in front of you](images/1.1/reflections-direction.jpg)

![A yellow screen and red windows. The floor shows a different wall in 1.01 and the right one in 1.1](images/1.1/reflections-shop.jpg)

- All reflection cubemaps now use the same rotation as Valve's
- Corrected 79 of 176 in Midtown and 1 of 24 in the Hideout

### Reflection color

![A red storefront. Its reflection is white in 1.01 and red in 1.1](images/1.1/reflections-chinatown.jpg)

- Reflections now include material tints, paint masks and vertex colors
- Added posters, graffiti and more windows
- Color error compared to Valve's reflections is about 30% lower in Midtown

### Glowing signs and lights

![The Lolo Noir sign, missing from the floor in 1.01 and reflected in blue in 1.1](images/1.1/reflections-sign.jpg)

- Neon, bulbs, lanterns and lit windows now glow in reflections
- Their brightness matches the toned down signs in the mod

### Foliage and cutouts

![The Christmas tree reflected as flat cards in 1.01 and as a real tree with lights in 1.1](images/1.1/reflections-tree.jpg)

- Reflections now support alpha cutouts, so leaves, fences and cloth have their real shape

### Roughness

- Reflection blur now matches Valve's at each roughness level, with more detail on surfaces like polished wood

### Dark areas

![A dark room with a couch. The walls are blotchy in 1.01 and smooth in 1.1](images/1.1/dark-room.jpg)

- Up to 32,768 paths per point, up from 8,192
- Adaptive sampling now gives dark areas in Midtown about 15,800 paths per point on average, up from 3,200
- The darkest spots get about 10x more than before
- The full numbers are on the [lighting math page](lighting-math.md#culling-and-speed)
- About half the noise in the dark rooms I tested

This picture is brightened to show the difference.

### Sky lighting

- Midtown's lighting now comes from the same sky you see in the mod. 1.01 was lit with Deadlock's stock overcast sky
- Overall brightness and exposure are the same as 1.01, but some surfaces are a little brighter or darker depending on which part of the sky they face
- The Hideout was already lit by its own sky, so its brightness hasn't changed

### Installer

- Recognizes the 1.0 and 1.01 maps, so you can run `Install.bat` right over your old version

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
