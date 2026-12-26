---
name: guildhall-art
description: Pixel art in Guildhall's style. Use when asked to make or change a Range design's banner, an avatar, or any other image for Guildhall.
---

# Guildhall art

Guildhall's art is 16-bit pixel art on a deep indigo night, with neon accents. Use the steps below for new in-app artwork.

## 1. Pick the kind

| Kind | Generate | Grid (final size) | Background | Goes to |
|---|---|---|---|---|
| `banner` | 1536x1024 | 384x128, the middle band | opaque | `blueprints/<id>/banner.png` or `courses/<id>/banner.png` |
| `avatar` | 1024x1024 | 32x32 | transparent | `web/public/art/avatars/<name>.png` in the Guildhall repo |
| `icon` | 1024x1024 | 96x96 | transparent | an empty state or status in the Guildhall repo |
| `hero` | 1024x1536 | 400x600 | opaque | a full-height login-style panel |

Range authors make `banner`s; the other kinds are for people changing Guildhall itself.

## 2. Write the prompt

The prompt is the style prefix, then the kind's suffix, then the subject. Keep the prefix word for word: it is what makes the set match.

Style prefix:

> 16-bit pixel art, crisp hard-edged pixels, no anti-aliasing, no blur, no text, no letters, no logos, no watermark. Synthwave sci-fi HUD mood. Limited palette: deep indigo night #080a1c and #0d1128, panel blue #1d2556, electric blue #4da3ff, cyan #5ee7ff, violet #8f6dff, magenta #ff4fa3, amber #f5c451, hot orange #ff9a2e, off-white #eaf6ff. Glowing neon accents.

Suffix by kind:

- `banner`: "Dark background, subtle perspective grid floor in violet. Wide banner. Main subject large on the right third, glowing. Left third and bottom edge nearly empty and dark so a label can sit bottom-left. Subject does not touch the edges."
- `avatar`: "Front-facing head-and-shoulders portrait, chunky 32-pixel sprite, original character, flat colours, dark one-pixel outline, centred, transparent background."
- `icon`: "Single centred object, isolated, soft cyan rim glow, no ground, transparent background."
- `hero`: "Dark background, subtle perspective grid floor in violet. Tall scene. Bottom 35 percent dark and uncluttered."

The subject is one concrete, glowing thing that says what the Range is about: a golden key over a domain-controller tower for Active Directory, a sword through a cracked browser window for web attacks, a shield before a radar sweep for blue team. Describe it the way a game's level-select screen would show it. Make every subject an original design: describe a generic penguin, window, or dragon rather than a product's mascot or logo.

## 3. Generate

Generate at the kind's size with whatever image tool you have, or the nearest size it offers in the same shape: the next step takes any size. When the tool cannot give a transparent background, ask for a flat #ff00ff one instead: the next step removes it. Make three variants and carry each through step 4; choose after.

## 4. Pixelate

Model output is not true pixel art. Shrink it onto the grid with [`pixelate.py`](pixelate.py) (Python 3 with Pillow: `pip install pillow`):

```bash
python3 pixelate.py banner raw.png banner.png
```

It crops a banner to its middle band, squares an avatar or icon, keys out a magenta background when the image has no transparency of its own, resizes with nearest-neighbour onto the kind's grid, and cuts the image to 32 colours.

## 5. Check and place

Look at each pixelated variant at 3x zoom and keep the best one. It is done when all of these hold:

- No letters, numbers, signatures, or brand marks anywhere, even half-formed ones.
- It reads at its real size: a banner's subject is clear at 384x128 and sits in the right third, an avatar's face is clear at 32x32.
- Transparent kinds have clean edges: no magenta or white fringe.
- The file is under 40 KB.

Put it where the table says. A Range design's `banner.png` is part of that version, so raise `version` in `blueprint.yml` and make a new release in the Forge; the card shows it once that release is live. Without a `banner.png`, Guildhall picks built-in art from the Range design's tags. A Course's `banner.png` works the same way; without one, the card shows the art of its first Range Unit's Range design.

Review the card in Learn with the real title and category. An explicit Course tag can supply a label over the banner even when the first Range design has a different topic. Keep the subject clear of that label.

## Public masthead in a full Guildhall checkout

Skip this section in a standalone content project. Work from the repository root. The README and social preview use `docs/assets/banner.webp`. The homepage selects `banner-small.webp` for small screens. Keep the whole Ludus and Proxmox credit strip below the scene in both sizes. Crop the scene independently of the credits. Preserve the approved logos, their spacing and attribution in NOTICE. Never regenerate or quantize the marks. Update the dimensions and alternative text in `site/home.html` and the text in `README.md` if the design changes. Check the site at 390, 1440 and 2560 pixels.
