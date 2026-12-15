# The math behind the lighting

This page is for anyone who wants to know how Project Sol was actually lit. Every formula here comes from the code, and the numbers come from the Midtown build you download.

You don't need any of this to play. [Back to the main page](README.md)

**The short version:** I put about 160 million points on the walls, floors and streets of Midtown. From each one, a path tracer follows thousands of random light paths around the city and averages what they find. Then a solver turns the result into lighting the game already knows how to read, so your PC isn't tracing any rays while you play.

| Midtown, final build | |
|---|---|
| Triangles the rays can hit | 31.7 million |
| Points lit | 160.4 million |
| Paths per point | 512 to 8,192 (average 3,695) |
| Light paths in total | about 593 billion |
| Bounces | up to 8 |
| Lamps and glowing surfaces | 7,588 |
| Points in the air for lighting heroes | 7.7 million |
| Time to trace | a little over an hour on one RTX 4090 |

**On this page:** [What it runs on](#what-it-runs-on) · [The equation](#the-equation) · [Following the light](#following-the-light) · [Choosing the lamps](#choosing-the-lamps) · [Adding up the lamps](#adding-up-the-lamps) · [Culling rays](#culling-rays) · [Quality](#quality) · [Getting it into Deadlock](#getting-it-into-deadlock) · [Keeping it playable](#keeping-it-playable)

## What it runs on

The path tracer runs on **NVIDIA OptiX**, which uses the ray tracing cores on an RTX card to work out what each ray hits. The tracer itself is written in Python with [Mitsuba 3](https://github.com/mitsuba-renderer/mitsuba3) and [Dr.Jit](https://github.com/mitsuba-renderer/drjit), which turn it into GPU code that calls OptiX.

The first version ran on normal GPU compute instead. In a test on a million points, moving to OptiX made the sky and sun paths **17.5 times faster**.

The whole city sits on the GPU as one scene. Each ray that hits something looks up the real color texture at that spot. Leaves, ivy and fences use their real cut-out shapes, so light gets through the gaps.

## The equation

All path tracing is a way of solving the rendering equation. It says the light leaving a surface is the light it gives off, plus all the light arriving from every direction that it reflects:

```math
L_o(x, \omega_o) = L_e(x, \omega_o) + \int_{\Omega} f_r(x, \omega_i, \omega_o)\, L_i(x, \omega_i)\, (n \cdot \omega_i)\, d\omega_i
```

The catch is that the light arriving at one wall depends on every other wall, which depends on every other wall. There's no neat answer, so you estimate it with random samples.

What I need at each point is the total light landing on it:

```math
E(x) = \int_{\Omega} L_i(x, \omega)\, (n \cdot \omega)\, d\omega
```

## Following the light

### Picking directions

Light that hits a surface straight on counts more than light that skims it. So instead of shooting rays evenly and throwing most of that work away, rays are aimed where they matter most. From two random numbers $`r_1`$ and $`r_2`$:

```math
\omega = \sqrt{1 - r_1}\; n + \sqrt{r_1}\,\left(\cos(2\pi r_2)\, u + \sin(2\pi r_2)\, v\right)
```

Here $`n`$ is the direction the surface faces, and $`u`$ and $`v`$ lie flat along it. The chance of picking a direction is $`(n \cdot \omega)/\pi`$, which cancels the same term in the integral. What's left is a plain average:

```math
\frac{E(x)}{\pi} \approx \frac{1}{N} \sum_{k=1}^{N} L_i(x, \omega_k)
```

### Spreading them out

Purely random directions clump together and leave gaps. The first bounce uses the R2 sequence instead, which fills the space evenly. $`\{\cdot\}`$ means "keep only the part after the decimal point", and $`c`$ is a random shift so neighboring points don't share a pattern:

```math
(r_1, r_2)_k = \left\{ c + k \cdot (0.75488,\; 0.56984) \right\}
```

### Bouncing

Every time a path hits a surface, it's multiplied by the color of that surface. That's why a red brick wall throws a little red onto the snow next to it. After $`j`$ bounces, the path carries:

```math
T_j = \prod_{i=1}^{j} \rho_i
```

At each bounce the path picks up light from the lamps around it. When it finally escapes to the sky, it picks up the sky's color from that direction. One whole path adds up to:

```math
C = T_m\, L_{sky}(\omega_m) + \sum_{j=1}^{m} T_j\, E_{lamp}(x_j)
```

The light on a point is the average of $`C`$ over all its paths, plus the lamps that shine on it directly. If a path never reaches the sky, it just has no sky term.

## Choosing the lamps

Midtown was lit for nighttime, so plenty of its lights make no sense during the day. This is how the list was made:

1. **Start with every light that's baked into Valve's map.** Lights the game draws live are left out, or they'd be counted twice.
2. **Remove the fake moonlight.** Valve uses hundreds of cool blue lights to fake the moon. A light counts as moonlight when its blue is more than 1.15 times its red. That removed 632.
3. **Put 11 of those back by hand.** Some of the blue and green ones are real lamps, not moonlight.
4. **Dim 413 of them to 30%, picked by hand.** I went through the map in Blender and marked the ones that would fight with daylight, like big floodlights on building fronts.
5. **Turn signs, neon and lit windows into lights too.** Glowing triangles with the same material are grouped in 128-unit blocks, and each group becomes one light.

That leaves 2,112 lamps and 5,476 glowing surfaces.

### Grouping the glowing surfaces

A neon sign can be hundreds of tiny triangles, and treating each one as its own lamp would be a waste. Each group gets one position, which is the average of its triangles weighted by how much each one really glows. $`A_i`$ is the area of a triangle, $`m_i`$ is how much of it glows, and $`p_i`$ is its center:

```math
p = \frac{\sum_i A_i\, m_i\, p_i}{\sum_i A_i\, m_i}
```

The brightness goes up with the total glowing area, so a big sign gives off more light than a small one.

## Adding up the lamps

### One lamp

The light from one lamp, before checking whether anything is in the way:

```math
E_i = \frac{C_i \,\cos\theta_i}{\max(d_i^2,\, 16)} \cdot S_i \cdot \mathrm{clamp}\!\left(\frac{R_i - d_i}{R_i\, k_i},\, 0,\, 1\right)^2
```

$`C_i`$ is its color and brightness, $`d_i`$ is the distance, and $`\theta_i`$ is the angle it hits the surface at. $`S_i`$ is the spotlight cone. The last part fades the lamp out smoothly at its range $`R_i`$, the same way the game limits it. The 16 stops a surface right next to a bulb from blowing up to infinity.

### Direct light: count every lamp

Light adds up, so lamps aren't averaged together. For the light landing straight on a point, every lamp that can reach it is counted:

```math
E_{direct} = \sum_i E_i \, V_i
```

$`V_i`$ is how much of the lamp the point can see. Large lamps get 4 shadow rays aimed at different parts of their real shape (ball, panel, disc or tube), and the average of those gives soft shadows:

```math
V_i = \frac{1}{4} \sum_{s=1}^{4} V(x \to y_{i,s})
```

### Bounced light: pick one, then correct for it

Checking every lamp at every bounce of 593 billion paths would take forever. So each bounce looks at 4 candidates, picks one, and traces a single shadow ray to it.

The candidates come from a list where strong, close lamps are more likely to be drawn. The 10% at the end makes sure no lamp is ever ignored completely:

```math
p_i = 0.9\, \frac{L_i / d_i^2}{\sum_j L_j / d_j^2} + \frac{0.1}{n}
```

One of the 4 is then kept, with odds based on how much light it really gives this exact spot. With $`\hat{p}_i`$ as that amount and $`w_i = \hat{p}_i / p_i`$, the one that's kept, $`y`$, is scaled to stand in for all of them:

```math
E_{lamp} \approx \frac{E_y\, V_y}{\hat{p}_y} \cdot \frac{1}{4} \sum_{i=1}^{4} w_i
```

That correction is the important part. A single path only sees one lamp, but **the average over thousands of paths comes out the same as if every lamp had been checked**. This is called resampled importance sampling. If there are only 4 lamps or fewer around, all of them are candidates.

Drawing from the list is instant no matter how long it is, thanks to something called an alias table. They're built once for each part of the map before tracing starts.

## Culling rays

The fastest ray is the one you never trace. This is where most of the speed comes from.

**Lamps that can't reach you.** The map is split into a 3D grid of 512-unit cells, and each cell only lists the lamps that can reach it. A few lights had a huge range on paper even though nothing could be seen that far out, so reach is also limited by real brightness:

```math
R_{eff} = \min\!\left(R,\; \max\!\left(256,\; \sqrt{\frac{C_{max}}{2 \times 10^{-7}}}\right)\right)
```

That made the grid 44 times smaller. Now 64% of the cells have no lamps in them at all, and the rest list about 6 on average. If a lamp is out of range or behind the surface, it never gets a shadow ray.

**Paths that barely matter.** After 6 bounces, a path that has gone dark will probably be stopped. It keeps going with a chance $`q`$ based on how much light it still carries, and the ones that survive are boosted to make up for the ones that didn't:

```math
q = \mathrm{clamp}\!\left(\max(T_r, T_g, T_b),\; 0.05,\; 0.95\right), \qquad T \leftarrow \frac{T}{q}
```

Once a path is down to less than 10% of its light, it skips some of its shadow rays using the same trick. Both save work without changing the average.

**Points that are already clean.** An open street under an even sky settles quickly. A dark hallway with one lamp around the corner doesn't. So every point gets a quick 256-path test first, which measures how noisy it is. That tells me how many paths it needs to get within about 3.5%:

```math
N_{needed} = \frac{\sigma^2}{\left(0.035 \cdot \max(\mu,\, 0.04)\right)^2}
```

$`\mu`$ is how bright the point is and $`\sigma^2`$ is how noisy its paths are. That gets rounded up to 512, 1,024, 2,048, 4,096 or 8,192. The test paths are thrown away afterwards, so they can't skew the result.

In the final build this **cut the work by 55%**. Only about a third of the points needed the full 8,192.

**Keeping the GPU busy.** Paths end at different times, and a GPU wastes time waiting on the slowest one. When a path ends here, a new one starts in its place right away. Solid walls are settled with one ray, and only the few materials with see-through parts take extra steps.

## Quality

Random sampling shows up as noise, and noise goes down with the square root of the number of paths:

```math
\mathrm{noise} \propto \frac{\sigma}{\sqrt{N}}
```

Half the noise costs 4 times the paths. That's why going from good to clean is so expensive, and why the paths go where they're needed.

I tested the biggest shortcuts against the slower versions they replaced. 1 means exactly the same brightness:

| Shortcut | Brightness compared to before |
|---|---|
| Fewer paths on clean points, sky light | 1.0001 |
| Fewer paths on clean points, lamp light | 0.9998 |
| Weighted lamp picking | 0.9967 |

There's one place where I trade a tiny bit of accuracy on purpose. Once in a while a path finds something extremely bright by pure luck and leaves a glowing speck. Bounced light from a single path is capped to stop that.

**No denoiser was used on the lighting baked onto the map.** It's clean because of the number of paths, not because noise was smoothed away.

## Getting it into Deadlock

This was the hardest part of the whole project.

Deadlock doesn't store finished light for every spot on a wall. It stores a color $`c`$ and a main light direction $`D`$ in a big texture called a lightmap. For most pixels it blends 16 neighboring texels, then works out the light with a formula like this, where $`n`$ is the direction the surface faces:

```math
E = \max\!\left(c \cdot \left(0.2821 + 0.5642\,(D \cdot n) + Z\right),\; 0\right)
```

```math
Z = 0.0789\,\left(3(\hat{D} \cdot n)^2 - 1\right)\, s\,(0.08 + 0.6\,s), \qquad s = \sqrt{3}\,|D|
```

If you just write the traced light straight into that texture, it comes out wrong. Blending smears it, and one texel is often shared by the top, front and underside of the same ledge.

So I run it backwards. Instead of asking "how bright is this texel?", the solver asks **"what should I store so that the game's own formula gives the light I traced?"**

```math
\min_{c,\, D} \; \sum_p w_p \left( E_{game}(c, D, n_p) - E_{traced}(p) \right)^2 + \lambda \sum_{(a,b)} g_{ab}\, \left\lVert X_a - X_b \right\rVert^2
```

The first part makes the game match the path tracer at all 160 million points. The second part keeps neighboring texels $`X_a`$ and $`X_b`$ smooth, so surfaces don't go blotchy. It lets go wherever the traced light really does have an edge, so shadows don't leak. $`\ell`$ is the traced light at each texel:

```math
g_{ab} = \exp\!\left(-\frac{1}{2}\left(\frac{\ln(\ell_a / \ell_b)}{0.15}\right)^2\right)
```

It's solved on the GPU in 121 tiles, and takes about 10 minutes for Midtown.

Here's what that did on one of the hardest spots on the map, a detailed stone ledge, while I was developing it:

| Method | Pixels more than 25% off |
|---|---:|
| Writing the light straight in | 24.8% |
| Solving for color only | 17.3% |
| Solving for color and direction | 5.0% |
| Plus smoothing and better compression | 1.2% |

**Heroes** move around, so a texture on a wall can't light them. They use 7.7 million points floating in the air instead. Each one is traced in 6 directions with up to 2,048 paths per direction, using the same sky and the same lamps. That's why a hero matches the street or room they're standing in.

## Keeping it playable

Physically correct isn't always fun to play in. Real daylight is far brighter than a room with a few lamps. So after tracing, and before solving, the light goes through two curves.

**Daylight** is left alone until it gets bright, then eases off. $`L`$ is the brightness going in, and colors are kept the same:

```math
f(L) = 1.4 + \frac{L - 1.4}{1 + (L - 1.4)/3} \qquad \mathrm{for}\ L > 1.4
```

**Lamps** get a stronger curve. Dim light is lifted so corners fill in, and the bright spot under a lamp levels off:

```math
f(L) = 0.6\,\left(1 - e^{-2.5\,L}\right)
```

Together they bring inside and outside closer, so you aren't blinded on the way out or losing people in doorways.

---

Built with [NVIDIA OptiX](https://developer.nvidia.com/rtx/ray-tracing/optix), [Mitsuba 3](https://github.com/mitsuba-renderer/mitsuba3), [Dr.Jit](https://github.com/mitsuba-renderer/drjit), [PyTorch](https://pytorch.org) and [Blender](https://www.blender.org).

[Back to the main page](README.md)
