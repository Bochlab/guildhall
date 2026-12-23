#!/usr/bin/env python3
"""Shrink a generated image onto Guildhall's pixel grid (see SKILL.md).

    python3 pixelate.py <banner|avatar|icon|hero> <in.png> <out.png>
"""
import sys

from PIL import Image

KINDS = {  # kind: (grid size, transparent)
    "banner": ((384, 128), False),
    "avatar": ((32, 32), True),
    "icon": ((96, 96), True),
    "hero": ((400, 600), False),
}
NEAREST = Image.Resampling.NEAREST


def key_magenta(im):
    """Turn a flat #ff00ff background, and its near shades, transparent."""
    px = im.load()
    for y in range(im.height):
        for x in range(im.width):
            r, g, b, a = px[x, y]
            if r > 200 and b > 200 and g < 90:
                px[x, y] = (0, 0, 0, 0)
    return im


def pixelate(kind, src, dst):
    grid, transparent = KINDS[kind]
    im = Image.open(src).convert("RGBA")
    w, h = im.size
    if kind == "banner":  # the middle band, at the grid's 3:1
        band = round(w / 3)
        top = (h - band) // 2
        im = im.crop((0, top, w, top + band))
    elif transparent and w != h:  # centre on a square canvas
        side = max(w, h)
        square = Image.new("RGBA", (side, side))
        square.paste(im, ((side - w) // 2, (side - h) // 2))
        im = square
    if transparent and im.getchannel("A").getextrema()[0] == 255:
        im = key_magenta(im)  # only a flat magenta stand-in; real transparency, and magenta in the art, stay
    im = im.resize(grid, NEAREST)
    if transparent:
        # Hard edges: each pixel is either in or out.
        im.putalpha(im.getchannel("A").point(lambda a: 255 if a > 127 else 0))
    else:
        im = im.convert("RGB")
    reduce32(im).save(dst, optimize=True)


def reduce32(im):
    """Cut to 32 colours, keeping small accents such as a gold key. libimagequant does that best;
    fast octree is the fallback when Pillow was built without it. Both keep transparency."""
    try:
        return im.quantize(colors=32, method=Image.Quantize.LIBIMAGEQUANT, dither=Image.Dither.NONE)
    except ValueError:
        return im.quantize(colors=32, method=Image.Quantize.FASTOCTREE, dither=Image.Dither.NONE)


if __name__ == "__main__":
    if len(sys.argv) != 4 or sys.argv[1] not in KINDS:
        sys.exit(__doc__)
    pixelate(*sys.argv[1:])
