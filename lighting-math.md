# Lighting math

This is how the lighting in Project Sol gets calculated. You don't need to know any of it to play, it's just here for people who are curious. The main page is [here](README.md).

*The numbers on this page are from 1.1. In 1.3, Midtown has 258 million points and up to 16,384 paths per point.*

Basically, there are about 160 million points spread over the surfaces of Midtown. For each one, a path tracer follows a bunch of random light paths around the city and averages them. A solver then converts that into the lightmap format Deadlock already uses, so there's no ray tracing happening while you play.

Numbers for the Midtown build that's in the download:

| | |
|---|---|
| Triangles in the scene | 31.7 million |
| Points | 160.4 million |
| Paths per point | 512 to 32,768, about 11,200 on average |
| Total paths | About 1.8 trillion |
| Max bounces | 8 |
| Lights | 7,588 (2,112 lamps, 5,476 glowing surfaces) |
| Light probes | 7.7 million |
| Trace time | 3.5 hours on a 4090 |
| Reflections | 176, plus 24 in the Hideout |

## Framework

It runs on NVIDIA OptiX, so the RT cores do the ray intersections. The tracer is written in Python using [Mitsuba 3](https://github.com/mitsuba-renderer/mitsuba3) and [Dr.Jit](https://github.com/mitsuba-renderer/drjit), which compile it into GPU code. It used to be plain CUDA without the RT cores. On a test with a million points, the sky and sun paths got 17.5x faster after switching.

The whole map is loaded as one scene. When a ray hits something it reads the actual color texture there. Stuff like leaves and ivy uses the cutout texture, so light goes through the gaps.

## Path tracing

Everything starts from the rendering equation. The light leaving a surface is whatever it emits plus whatever it reflects:

```math
L_o(x, \omega_o) = L_e(x, \omega_o) + \int_{\Omega} f_r(x, \omega_i, \omega_o)\, L_i(x, \omega_i)\, (n \cdot \omega_i)\, d\omega_i
```

For a lightmap you only need the light arriving at each point:

```math
E(x) = \int_{\Omega} L_i(x, \omega)\, (n \cdot \omega)\, d\omega
```

You can't solve that directly because the light on every wall depends on all the other walls, so it's estimated with random rays. Ray directions are cosine weighted, meaning more of them go where they count the most. With two random numbers $`r_1`$ and $`r_2`$, the surface normal $`n`$, and two directions $`u`$ and $`v`$ along the surface:

```math
\omega = \sqrt{1 - r_1}\; n + \sqrt{r_1}\,\left(\cos(2\pi r_2)\, u + \sin(2\pi r_2)\, v\right)
```

The probability of each direction is $`(n \cdot \omega)/\pi`$. That cancels with the cosine in the integral and you end up with an average:

```math
\frac{E(x)}{\pi} \approx \frac{1}{N} \sum_{k=1}^{N} L_i(x, \omega_k)
```

The first bounce doesn't use pure random numbers since those clump up. It uses the R2 sequence, which covers the hemisphere more evenly. $`c`$ is a random offset per point and $`\{\cdot\}`$ is the fractional part:

```math
(r_1, r_2)_k = \left\{ c + k \cdot (0.75488,\; 0.56984) \right\}
```

Each time a path hits a surface it gets multiplied by that surface's color $`\rho`$, which is where color bleeding comes from. After $`j`$ bounces:

```math
T_j = \prod_{i=1}^{j} \rho_i
```

It collects lamp light at every bounce, and sky light if it makes it out to the sky. For a path with $`m`$ bounces:

```math
C = T_m\, L_{sky}(\omega_m) + \sum_{j=1}^{m} T_j\, E_{lamp}(x_j)
```

Average $`C`$ over all the paths, add the lamps that hit the point directly, and that's the light for that point.

## Which lamps are on

Midtown is lit for night, so a lot of its lights had to go or get turned down.

I only used the lights that are baked into Valve's map, because the game still draws the live ones itself and they'd get counted twice. From those, 632 cool blue lights were removed (blue more than 1.15x the red), since Valve uses them to fake moonlight. 11 of them turned out to be actual lamps and were put back.

Then I went through the map in Blender and marked 413 lamps that didn't make sense in the daytime, like the floodlights on buildings. Those run at 30%.

Signs, neon and lit windows also give off light. There are way too many glowing triangles to treat each one as a lamp, so triangles with the same material get merged in 128 unit blocks. The merged light sits at the average position, weighted by the area $`A_i`$ and how much of the triangle glows, $`m_i`$:

```math
p = \frac{\sum_i A_i\, m_i\, p_i}{\sum_i A_i\, m_i}
```

Its brightness scales with the total glowing area.

## Lamp light

Light from a single lamp, ignoring shadows:

```math
E_i = \frac{C_i \,\cos\theta_i}{\max(d_i^2,\, 16)} \cdot S_i \cdot \mathrm{clamp}\!\left(\frac{R_i - d_i}{R_i\, k_i},\, 0,\, 1\right)^2
```

$`C_i`$ is color times brightness, $`d_i`$ is distance, $`\theta_i`$ is the angle to the surface, $`S_i`$ is the spotlight cone, and the last part fades it out near the lamp's range $`R_i`$ ($`k_i`$ is how wide the fade is). The 16 is there so it doesn't blow up when a surface is right next to the lamp.

For direct light, all the lamps in reach get added together:

```math
E_{direct} = \sum_i E_i \, V_i
```

$`V_i`$ is the visibility. Bigger lamps get 4 shadow rays to different spots on their shape, which gives you soft shadows:

```math
V_i = \frac{1}{4} \sum_{s=1}^{4} V(x \to y_{i,s})
```

Doing that at every bounce would be way too slow, so bounces use resampled importance sampling (RIS). It draws 4 candidate lamps from the area, favoring the ones that are bright and close. $`L_i`$ is the lamp's brightness and $`n`$ is how many lamps are in the area. The 0.1 gives every lamp at least some chance of being picked:

```math
p_i = 0.9\, \frac{L_i / d_i^2}{\sum_j L_j / d_j^2} + \frac{0.1}{n}
```

It keeps one of them, $`y`$, based on how much light each one would give at that exact spot ($`\hat{p}_i`$), and only traces a shadow ray to that one. Then it gets scaled to make up for the lamps that weren't picked, with $`w_i = \hat{p}_i / p_i`$:

```math
E_{lamp} \approx \frac{E_y\, V_y}{\hat{p}_y} \cdot \frac{1}{4} \sum_{i=1}^{4} w_i
```

One path on its own only sees one lamp per bounce, but averaged over thousands of paths it works out to the same result as checking all of them. The candidates are drawn using alias tables, so it takes the same time whether there are 5 lamps or 300. If there are 4 or fewer, it just looks at all of them.

## Culling and speed

The map is split into a grid of 512 unit cells, and each cell has a list of the lamps that reach it. Some lights had a range that covered pretty much the entire map, so the range used for the grid is also limited by how bright the lamp is:

```math
R_{eff} = \min\!\left(R,\; \max\!\left(256,\; \sqrt{\frac{C_{max}}{2 \times 10^{-7}}}\right)\right)
```

The grid ended up 44x smaller. 64% of the cells are empty now and the rest have around 6 lamps each on average. Lamps that are out of range or behind the surface don't get a shadow ray.

After 6 bounces, Russian roulette kicks in. A path survives with probability $`q`$ depending on how much light it has left, and gets divided by $`q`$ if it does, so the average doesn't change:

```math
q = \mathrm{clamp}\!\left(\max(T_r, T_g, T_b),\; 0.05,\; 0.95\right), \qquad T \leftarrow \frac{T}{q}
```

Shadow rays get thinned out the same way once a path is under 10%.

Not every point needs the same number of paths either. Open streets clean up fast, dark hallways don't. Each point gets 256 test paths to measure the average $`\mu`$ and variance $`\sigma^2`$, and from that you can work out how many paths it takes to get to about 3.5% error:

```math
N_{needed} = \frac{\sigma^2}{\left(0.035 \cdot \max(\mu,\, 0.004)\right)^2}
```

That gets rounded up to the next step, from 512 and 1,024 all the way to 32,768. The test paths aren't used in the final result because that would bias it. This saved 66% of the work on the final build, and 22% of the points went all the way to 32,768.

The 0.004 is there so it doesn't waste time on spots that are basically black. Until 1.1 it was 0.04, which was too high. Dark rooms passed the test way too early and came out blotchy. Anything darker than 0.04 also gets at least 2,048 paths now, because 256 test paths can miss a light that only reaches a spot once in a while.

Here's how many paths each point gets on average compared to 1.01. I measured it on 3 million random points in Midtown, and dark means a brightness under 0.04:

| | 1.01 | 1.1 | |
|---|---:|---:|---:|
| Whole map | 3,800 | 11,200 | 3x |
| Dark areas | 3,200 | 15,800 | 5x |
| Darkest areas (under 0.01) | 1,400 | 13,600 | 10x |

In 1.01, dark areas got fewer paths than the rest of the map. Now they get the most. They're about 40% of the points and get 56% of the paths.

On a test with 1.1 million points from all over Midtown, 27% of the dark spots were more than 10% off with the old settings. With the new ones it's 6%.

Last thing is that when a path ends, a new one starts in its place right away so the GPU isn't waiting on the longest paths.

## Quality

Noise goes down with the square root of the path count, so half the noise takes 4x the paths:

```math
\mathrm{noise} \propto \frac{\sigma}{\sqrt{N}}
```

To make sure the optimizations didn't change the lighting, I compared the brightness against the slower versions. With the adaptive path count, sky light came out at 1.0001x and lamps at 0.9998x. The weighted lamp picking came out at 0.9967x.

The one thing that isn't exact is that bounced light from a single path is capped. Otherwise you get bright specks from paths that happen to hit something really bright. There's no denoiser on the lightmap.

## Getting it into Deadlock

Deadlock's lightmap stores a color $`c`$ and a light direction $`D`$ for each texel. For most surfaces the game blends 16 texels together and then shades with the surface normal $`n`$:

```math
E = \max\!\left(c \cdot \left(0.2821 + 0.5642\,(D \cdot n) + Z\right),\; 0\right)
```

```math
Z = 0.0789\,\left(3(\hat{D} \cdot n)^2 - 1\right)\, s\,(0.08 + 0.6\,s), \qquad s = \sqrt{3}\,|D|
```

Putting the traced light straight into the texture doesn't work well. The blending smears it, and a lot of texels are shared between surfaces facing different ways, like the top and front of a ledge.

So it's solved in reverse, by looking for the colors and directions that make the game's formula come out as close as possible to the traced light at all 160 million points:

```math
\min_{c,\, D} \; \sum_p w_p \left( E_{game}(c, D, n_p) - E_{traced}(p) \right)^2 + \lambda \sum_{(a,b)} g_{ab}\, \left\lVert X_a - X_b \right\rVert^2
```

The second half keeps neighboring texels $`X_a`$ and $`X_b`$ similar so surfaces don't get blotchy. It turns off at real edges in the light, otherwise bright areas leak into dark ones. $`\ell`$ is the traced light at each texel:

```math
g_{ab} = \exp\!\left(-\frac{1}{2}\left(\frac{\ln(\ell_a / \ell_b)}{0.15}\right)^2\right)
```

It's split into 121 tiles and takes about 10 minutes on the GPU.

This is from an earlier test on a stone ledge that was really hard to get right. It shows how many pixels were more than 25% off from the path tracer:

| | |
|---|---:|
| Traced light straight into the texture | 24.8% |
| Solving for color | 17.3% |
| Solving for color and direction | 5.0% |
| With smoothing and better compression | 1.2% |

Heroes can't use a lightmap since they move around, so the game lights them with probes. All 7.7 million were traced in 6 directions with up to 2,048 paths each, using the same sky and lamps.

## Reflections

The game doesn't trace reflections while you play either. It uses small 360 degree pictures of the map, 176 in Midtown and 24 in the Hideout, and every shiny surface looks one up. I kept one of Valve's, the one for the Doorman's hotel, since that isn't part of the city.

Each picture has 6 sides of 256x256 pixels with 1,024 rays per pixel. A ray that hits a surface takes the light $`E`$ from the finished lightmap, multiplies it by the surface's color $`\rho`$ and adds its glow $`G`$:

```math
L = \rho\, E + G
```

$`G`$ is the glow of signs, bulbs and windows at the brightness they have in this mod.

The color was the hard part. Most of Midtown is built from the same plain textures, and each object paints them its own color. $`t`$ is the texture, $`m`$ is a mask for which parts get painted, and $`c`$ is the paint:

```math
\rho = t \cdot \left(1 + m\,(c_{object}\, c_{material}\, c_{vertex} - 1)\right)
```

I worked that out by comparing about 5 million points against Valve's own reflections. Lit with Valve's night lighting to keep it fair, the match with theirs went from 0.71 to 0.85 in Midtown, and from 0.50 to 0.72 in the Hideout, where 1 would be identical.

Rougher surfaces use blurrier copies of the same picture. There are 7 sizes, and the roughness of copy $`i`$ matches Valve's:

```math
r_i = \min\!\left(\left(\frac{i}{5}\right)^2,\; 1\right)
```

## Balancing inside and outside

Daylight is a lot brighter than indoor lamps, so both go through a curve before the solve. $`L`$ is brightness, and the color stays the same.

Daylight over 1.4 gets compressed:

```math
f(L) = 1.4 + \frac{L - 1.4}{1 + (L - 1.4)/3}
```

Lamps get more fill in the dim areas and level off at the bright end:

```math
f(L) = 0.6\,\left(1 - e^{-2.5\,L}\right)
```

That's what keeps the jump between a room and the street from being too harsh.
