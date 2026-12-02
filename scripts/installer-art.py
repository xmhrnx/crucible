#!/usr/bin/env python3
"""Draws the installer art in the app's look: warm graphite, an ember glow,
rising sparks, the app icon and Inter type.

    python3 scripts/installer-art.py

writes assets/installer/:
    dmg-background.png, dmg-background@2x.png  the disk image's window (660x400 pt)
    windows-welcome.png                        left of the setup welcome/finish pages (164x314)
    windows-header.png                         top right of the other setup pages (150x57)

giode.toml points [macos.dmg] and [windows.installer] at them. Needs Pillow
and NumPy.
"""
import math
import os
import random

import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageFont

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OUT = os.path.join(ROOT, "assets", "installer")
FONTS = os.path.join(ROOT, "internal", "ui", "theme", "fonts")
ICON = os.path.join(ROOT, "assets", "icon.png")

# The app's dark palette (internal/ui/theme/palette.go).
BG = (15, 13, 12)
SURFACE = (23, 20, 19)
TEXT = (241, 235, 229)
MUTED = (166, 156, 147)
SUBTLE = (111, 102, 95)
PRIMARY = (255, 122, 47)
ACCENT = (255, 192, 74)
EMBER = (217, 68, 28)
GLOW = (255, 240, 196)


def font(weight, size):
    return ImageFont.truetype(os.path.join(FONTS, "Inter-%s.ttf" % weight), size)


def graphite(w, h, cx, cy, radius):
    """Warm graphite: lighter around (cx, cy), darker to the corners, with
    a little grain so the gradient doesn't band."""
    y, x = np.mgrid[0:h, 0:w].astype(np.float32)
    d = np.sqrt(((x - cx) / radius) ** 2 + ((y - cy) / radius) ** 2)
    t = np.clip(d, 0, 1.6) / 1.6
    t = t * t * (3 - 2 * t)
    inner, outer = np.array([30, 24, 21], np.float32), np.array([10, 9, 8], np.float32)
    img = inner[None, None, :] * (1 - t[..., None]) + outer[None, None, :] * t[..., None]
    rng = np.random.default_rng(7)
    img += rng.normal(0, 1.6, (h, w, 1)).astype(np.float32)
    return Image.fromarray(np.clip(img, 0, 255).astype(np.uint8), "RGB")


def glow(base, cx, cy, radius, color, strength):
    """Adds a soft colored glow (screen blend) centered at (cx, cy)."""
    w, h = base.size
    y, x = np.mgrid[0:h, 0:w].astype(np.float32)
    d = np.sqrt((x - cx) ** 2 + (y - cy) ** 2) / radius
    a = np.exp(-d * d * 2.2) * strength
    img = np.asarray(base, np.float32) / 255
    c = np.array(color, np.float32) / 255
    out = 1 - (1 - img) * (1 - c[None, None, :] * a[..., None])
    return Image.fromarray((np.clip(out, 0, 1) * 255).astype(np.uint8), "RGB")


def sparks(base, box, count, scale, seed):
    """Embers drifting up: small gold and orange dots, brighter and larger
    lower down, each with a faint halo."""
    rng = random.Random(seed)
    layer = Image.new("RGBA", base.size, (0, 0, 0, 0))
    halo = Image.new("RGBA", base.size, (0, 0, 0, 0))
    d, dh = ImageDraw.Draw(layer), ImageDraw.Draw(halo)
    x0, y0, x1, y1 = box
    for _ in range(count):
        x = rng.uniform(x0, x1)
        y = rng.uniform(y0, y1)
        life = (y - y0) / max(y1 - y0, 1)  # 0 at the top, 1 at the bottom
        r = (0.6 + 1.6 * life * rng.random()) * scale
        a = int(40 + 170 * life * rng.random())
        col = ACCENT if rng.random() < 0.55 else PRIMARY
        d.ellipse([x - r, y - r, x + r, y + r], fill=col + (a,))
        hr = r * 4
        dh.ellipse([x - hr, y - hr, x + hr, y + hr], fill=col + (a // 5,))
    halo = halo.filter(ImageFilter.GaussianBlur(3 * scale))
    out = base.convert("RGBA")
    out.alpha_composite(halo)
    out.alpha_composite(layer.filter(ImageFilter.GaussianBlur(0.35 * scale)))
    return out.convert("RGB")


def gradient_text(img, xy, text, fnt, top, bottom, anchor="mm"):
    """Text filled with a vertical gradient (molten: gold to orange)."""
    mask = Image.new("L", img.size, 0)
    ImageDraw.Draw(mask).text(xy, text, font=fnt, fill=255, anchor=anchor)
    bbox = mask.getbbox()
    if not bbox:
        return
    h = img.size[1]
    ramp = np.linspace(0, 1, h, dtype=np.float32)
    t = np.clip((ramp - bbox[1]) / max(bbox[3] - bbox[1], 1), 0, 1)[:, None]
    fill = np.array(top, np.float32) * (1 - t[..., None]) + np.array(bottom, np.float32) * t[..., None]
    fill = np.broadcast_to(fill, (h, img.size[0], 3))
    layer = Image.fromarray(fill.astype(np.uint8), "RGB")
    img.paste(layer, (0, 0), mask)


def arrow(img, start, end, lift, width, scale):
    """A curved arrow from start to end, bowing up by lift, glowing, in the
    ember-to-gold gradient, with a rounded head."""
    (sx, sy), (ex, ey) = start, end
    mx, my = (sx + ex) / 2, (sy + ey) / 2 - lift
    pts = []
    n = 160
    for i in range(n + 1):
        t = i / n
        x = (1 - t) ** 2 * sx + 2 * (1 - t) * t * mx + t * t * ex
        y = (1 - t) ** 2 * sy + 2 * (1 - t) * t * my + t * t * ey
        pts.append((x, y, t))
    glow_layer = Image.new("RGBA", img.size, (0, 0, 0, 0))
    line = Image.new("RGBA", img.size, (0, 0, 0, 0))
    dg, dl = ImageDraw.Draw(glow_layer), ImageDraw.Draw(line)

    def color(t):
        c = [int(PRIMARY[k] + (ACCENT[k] - PRIMARY[k]) * t) for k in range(3)]
        return tuple(c)

    # Dashes that fade in from the app's side.
    dash, gap = 14 * scale, 9 * scale
    acc, on = 0.0, True
    for (x0, y0, t0), (x1, y1, t1) in zip(pts, pts[1:]):
        seg = math.hypot(x1 - x0, y1 - y0)
        acc += seg
        if on:
            a = int(255 * min(1, 0.25 + t0 * 1.2))
            dl.line([(x0, y0), (x1, y1)], fill=color(t0) + (a,), width=int(width))
            dg.line([(x0, y0), (x1, y1)], fill=color(t0) + (a // 2,), width=int(width * 4))
        if acc >= (dash if on else gap):
            acc, on = 0.0, not on
    # The head: a chevron along the curve's last direction.
    (x0, y0, _), (x1, y1, _) = pts[-6], pts[-1]
    ang = math.atan2(y1 - y0, x1 - x0)
    size = 15 * scale
    for side in (-1, 1):
        a = ang + math.pi + side * 0.62
        hx, hy = x1 + size * math.cos(a), y1 + size * math.sin(a)
        dl.line([(hx, hy), (x1, y1)], fill=ACCENT + (255,), width=int(width))
        dl.ellipse([hx - width / 2, hy - width / 2, hx + width / 2, hy + width / 2], fill=ACCENT + (255,))
    dl.ellipse([x1 - width / 2, y1 - width / 2, x1 + width / 2, y1 + width / 2], fill=ACCENT + (255,))
    glow_layer = glow_layer.filter(ImageFilter.GaussianBlur(6 * scale))
    out = img.convert("RGBA")
    out.alpha_composite(glow_layer)
    out.alpha_composite(line)
    return out.convert("RGB")


def pedestal(img, cx, cy, r, scale):
    """A faint ring where Finder puts an icon, so the two read as a pair."""
    layer = Image.new("RGBA", img.size, (0, 0, 0, 0))
    d = ImageDraw.Draw(layer)
    d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(255, 255, 255, 6), outline=(255, 214, 170, 22), width=max(1, int(scale)))
    out = img.convert("RGBA")
    out.alpha_composite(layer.filter(ImageFilter.GaussianBlur(0.6 * scale)))
    return out.convert("RGB")


def dmg_background(scale):
    """The disk image's window, 660x400 points at scale."""
    W, H = 660 * scale, 400 * scale
    app, apps = (165 * scale, 200 * scale), (495 * scale, 200 * scale)
    img = graphite(W, H, W * 0.5, H * 0.42, W * 0.62)
    img = glow(img, app[0], app[1], 150 * scale, PRIMARY, 0.42)
    img = glow(img, app[0], app[1] + 30 * scale, 90 * scale, EMBER, 0.35)
    img = glow(img, apps[0], apps[1], 120 * scale, ACCENT, 0.10)
    img = sparks(img, (40 * scale, 30 * scale, 300 * scale, 300 * scale), 70, scale, 3)
    img = sparks(img, (330 * scale, 60 * scale, 640 * scale, 380 * scale), 26, scale * 0.8, 11)
    img = pedestal(img, app[0], app[1], 84 * scale, scale)
    img = pedestal(img, apps[0], apps[1], 84 * scale, scale)
    img = arrow(img, (262 * scale, 182 * scale), (398 * scale, 182 * scale), 34 * scale, 3.2 * scale, scale)
    d = ImageDraw.Draw(img)
    gradient_text(img, (W / 2, 46 * scale), "Crucible", font("Bold", int(30 * scale)), GLOW, PRIMARY)
    d.text((W / 2, 76 * scale), "Run AI models locally. Images first.", font=font("Regular", int(13 * scale)), fill=MUTED, anchor="mm")
    d.text((W / 2, 352 * scale), "Drag Crucible into Applications to install it", font=font("Medium", int(13 * scale)), fill=(214, 204, 194), anchor="mm")
    d.text((W / 2, 372 * scale), "Then open it from Applications or Launchpad", font=font("Regular", int(11 * scale)), fill=SUBTLE, anchor="mm")
    return img


def icon(size):
    return Image.open(ICON).convert("RGBA").resize((size, size), Image.LANCZOS)


def windows_welcome():
    """The tall picture left of the setup's welcome and finish pages. Drawn
    at 4x and scaled down for smooth edges."""
    s = 4
    W, H = 164 * s, 314 * s
    img = graphite(W, H, W * 0.5, H * 0.36, H * 0.55)
    img = glow(img, W / 2, 120 * s, 95 * s, PRIMARY, 0.45)
    img = glow(img, W / 2, 150 * s, 60 * s, EMBER, 0.35)
    img = sparks(img, (8 * s, 10 * s, W - 8 * s, 200 * s), 46, s * 0.9, 5)
    ic = icon(84 * s)
    out = img.convert("RGBA")
    shadow = Image.new("RGBA", out.size, (0, 0, 0, 0))
    ImageDraw.Draw(shadow).rounded_rectangle([W / 2 - 40 * s, 82 * s + 8 * s, W / 2 + 40 * s, 166 * s + 8 * s], 20 * s, fill=(0, 0, 0, 150))
    out.alpha_composite(shadow.filter(ImageFilter.GaussianBlur(8 * s)))
    out.alpha_composite(ic, (int(W / 2 - 42 * s), int(80 * s)))
    img = out.convert("RGB")
    gradient_text(img, (W / 2, 204 * s), "Crucible", font("Bold", 24 * s), GLOW, PRIMARY)
    d = ImageDraw.Draw(img)
    d.text((W / 2, 228 * s), "Run AI models locally", font=font("Regular", 10 * s), fill=MUTED, anchor="mm")
    # A thin molten line along the bottom.
    for i in range(W):
        t = i / W
        c = tuple(int(EMBER[k] + (ACCENT[k] - EMBER[k]) * t) for k in range(3))
        d.line([(i, H - 3 * s), (i, H)], fill=c)
    return img.resize((164, 314), Image.LANCZOS)


def windows_header():
    """The small picture at the top right of the other setup pages: the icon
    on the white header, with a warm halo."""
    s = 4
    W, H = 150 * s, 57 * s
    img = Image.new("RGB", (W, H), (255, 255, 255))
    img = Image.fromarray(np.asarray(img), "RGB")
    halo = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    ImageDraw.Draw(halo).ellipse([W - 62 * s, 4 * s, W - 8 * s, 54 * s], fill=PRIMARY + (46,))
    out = img.convert("RGBA")
    out.alpha_composite(halo.filter(ImageFilter.GaussianBlur(7 * s)))
    out.alpha_composite(icon(42 * s), (W - 56 * s, int(7.5 * s)))
    return out.convert("RGB").resize((150, 57), Image.LANCZOS)


def main():
    os.makedirs(OUT, exist_ok=True)
    dmg_background(1).save(os.path.join(OUT, "dmg-background.png"), optimize=True)
    dmg_background(2).save(os.path.join(OUT, "dmg-background@2x.png"), optimize=True)
    windows_welcome().save(os.path.join(OUT, "windows-welcome.png"), optimize=True)
    windows_header().save(os.path.join(OUT, "windows-header.png"), optimize=True)
    print("wrote", OUT)


if __name__ == "__main__":
    main()
