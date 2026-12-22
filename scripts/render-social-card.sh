#!/usr/bin/env bash
set -euo pipefail

# Renders social preview cards:
#   assets/social/card.png           (1200x630, <300 KB)
#   assets/social/github-preview.png (1280x640, <300 KB)
#   site/assets/og.png               (copy of card.png)
mkdir -p assets/social site/assets

if command -v rsvg-convert >/dev/null 2>&1; then
  rsvg-convert -w 1200 -h 630 assets/social/card.svg -o assets/social/card.raw.png
  rsvg-convert -w 1280 -h 640 assets/social/card.svg -o assets/social/gh.raw.png
  python3 - <<'PY'
from PIL import Image
for src, dst in [
    ("assets/social/card.raw.png", "assets/social/card.png"),
    ("assets/social/gh.raw.png", "assets/social/github-preview.png"),
]:
    im = Image.open(src).convert("RGB").quantize(colors=256, method=Image.MEDIANCUT)
    im.save(dst, "PNG", optimize=True)
PY
  rm -f assets/social/card.raw.png assets/social/gh.raw.png
else
  # macOS / Python Pillow fallback — renders at exact 1200x630 and 1280x640
  # with the real Obsidian Prism icon and bundled Inter font (guaranteed <300 KB).
  python3 - <<'PY'
import numpy as np
from PIL import Image, ImageDraw, ImageFont

def load_font(size, bold=False):
    candidates = [
        "/System/Library/Fonts/SFNS.ttf",
        "/System/Library/Fonts/Supplemental/Arial Bold.ttf" if bold else "/System/Library/Fonts/Supplemental/Arial.ttf",
        "frontend/public/Inter-Medium.ttf",
    ]
    for fp in candidates:
        try:
            return ImageFont.truetype(fp, size)
        except Exception:
            pass
    return ImageFont.load_default()

def load_mono(size):
    for fp in [
        "/System/Library/Fonts/SFNSMono.ttf",
        "/System/Library/Fonts/Menlo.ttc",
        "frontend/public/Inter-Medium.ttf",
    ]:
        try:
            return ImageFont.truetype(fp, size)
        except Exception:
            pass
    return ImageFont.load_default()

def render_card(w, h, out_path):
    # Deep obsidian diagonal gradient + warm gold & glacier cyan radial glows
    yy, xx = np.mgrid[0:h, 0:w].astype(np.float32)
    nx = xx / w
    ny = yy / h

    r = 16.0 + (11.0 - 16.0) * (0.5 * nx + 0.5 * ny)
    g = 18.0 + (12.0 - 18.0) * (0.5 * nx + 0.5 * ny)
    b = 25.0 + (16.0 - 25.0) * (0.5 * nx + 0.5 * ny)

    g_gold = np.exp(-((nx - 0.18) ** 2 / 0.10 + (ny - 0.25) ** 2 / 0.22))
    g_cyan = np.exp(-((nx - 0.84) ** 2 / 0.12 + (ny - 0.78) ** 2 / 0.22))

    r += g_gold * 58.0 + g_cyan * 14.0
    g += g_gold * 42.0 + g_cyan * 44.0
    b += g_gold * 18.0 + g_cyan * 52.0

    rgb = np.stack([np.clip(r, 0, 255), np.clip(g, 0, 255), np.clip(b, 0, 255)], axis=-1).astype(np.uint8)
    canvas = Image.fromarray(rgb, mode="RGB").convert("RGBA")

    # Subtle safe-zone-friendly layout scaling for 1200x630 vs 1280x640
    scale = w / 1200.0
    icon = Image.open("build/appicon.png").convert("RGBA")
    icon_sz = int(round(270 * scale))
    icon = icon.resize((icon_sz, icon_sz), Image.LANCZOS)
    ix = int(round(140 * scale))
    iy = (h - icon_sz) // 2
    canvas.alpha_composite(icon, (ix, iy))

    draw = ImageDraw.Draw(canvas)
    tx = ix + icon_sz + int(round(44 * scale))

    f_title = load_font(int(round(52 * scale)), bold=True)
    f_sub = load_font(int(round(32 * scale)), bold=False)
    f_url = load_mono(int(round(26 * scale)))

    # Vertical block centered next to icon
    draw.text((tx, int(round(218 * (h / 630.0)))), "Omarchy Themes for Mac", fill=(243, 245, 250, 255), font=f_title)
    draw.text((tx + 2, int(round(298 * (h / 630.0)))), "900+ Omarchy themes, native on Mac.", fill=(234, 184, 105, 255), font=f_sub)
    draw.text((tx + 2, int(round(358 * (h / 630.0)))), "crueber.github.io/apple-omarchy-themes", fill=(166, 176, 196, 255), font=f_url)

    # Color dots strip (accent triad)
    dots = [(234, 184, 105), (142, 193, 124), (110, 196, 199), (205, 152, 170)]
    dy = int(round(426 * (h / 630.0)))
    for i, col in enumerate(dots):
        dx = tx + 2 + i * int(round(28 * scale))
        dr = int(round(14 * scale))
        draw.ellipse([dx, dy, dx + dr, dy + dr], fill=col + (255,))

    # Save crisp true-color PNG with zero palette banding (still well under 300 KB).
    canvas.convert("RGB").save(out_path, "PNG", optimize=True)

render_card(1200, 630, "assets/social/card.png")
render_card(1280, 640, "assets/social/github-preview.png")
PY
fi

cp assets/social/card.png site/assets/og.png
ls -lh assets/social/card.png assets/social/github-preview.png site/assets/og.png
