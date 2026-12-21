#!/usr/bin/env bash
set -euo pipefail

fail() {
  echo "ERROR: $*" >&2
  exit 1
}

[ -d site ] || fail "site/ directory missing"

required_assets=(
  "site/index.html"
  "site/styles.css"
  "site/site.js"
  "site/support/index.html"
  "site/changelog/index.html"
  "site/404.html"
  "site/robots.txt"
  "site/sitemap.xml"
  "site/site.webmanifest"
  "site/favicon.svg"
  "site/favicon.ico"
  "site/apple-touch-icon.png"
  "site/icon-512.png"
  "site/assets/og.png"
)

for f in "${required_assets[@]}"; do
  [ -s "$f" ] || fail "missing or empty site file: $f"
done

og_size=$(wc -c < site/assets/og.png | tr -d ' ')
[ "$og_size" -le 307200 ] || fail "site/assets/og.png is ${og_size} bytes (max 300 KB)"

python3 - <<'PY'
import os, re, sys
from html.parser import HTMLParser

site_dir = "site"
html_files = [
    "site/index.html",
    "site/support/index.html",
    "site/changelog/index.html",
    "site/404.html",
]

class PageParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.in_title = False
        self.title = ""
        self.metas = []
        self.imgs = []
        self.links = []

    def handle_starttag(self, tag, attrs):
        d = dict(attrs)
        if tag == "title":
            self.in_title = True
        elif tag == "meta":
            self.metas.append(d)
        elif tag == "img":
            self.imgs.append(d)
        elif tag in ("a", "link"):
            if d.get("href"):
                self.links.append((tag, d["href"]))
        elif tag == "script":
            if d.get("src"):
                self.links.append((tag, d["src"]))

    def handle_endtag(self, tag):
        if tag == "title":
            self.in_title = False

    def handle_data(self, data):
        if self.in_title:
            self.title += data

errors = []
for path in html_files:
    with open(path, "r", encoding="utf-8") as fh:
        content = fh.read()
    p = PageParser()
    p.feed(content)

    title = p.title.strip()
    if not title or len(title) > 60:
        errors.append(f"{path}: <title> length {len(title)} (expected 1..60): {title!r}")

    desc = next((m.get("content", "") for m in p.metas if m.get("name") == "description"), "")
    if not (90 <= len(desc) <= 165):
        errors.append(f"{path}: meta description length {len(desc)} (expected 90..165)")

    if path != "site/404.html":
        for prop in ("og:title", "og:description", "og:image", "og:url"):
            val = next((m.get("content", "") for m in p.metas if m.get("property") == prop), "")
            if not val:
                errors.append(f"{path}: missing meta property={prop}")
            elif prop in ("og:image", "og:url") and not val.startswith("https://"):
                errors.append(f"{path}: {prop} must be absolute https:// URL, got {val!r}")
        tc = next((m.get("content", "") for m in p.metas if m.get("name") == "twitter:card"), "")
        if tc != "summary_large_image":
            errors.append(f"{path}: twitter:card must be summary_large_image")

    for img in p.imgs:
        if "alt" not in img:
            errors.append(f"{path}: <img> missing alt attribute: {img.get('src')}")
        src = img.get("src", "")
        if src and not src.startswith(("http://", "https://", "data:")):
            if src.startswith("/apple-omarchy-themes/"):
                resolved = os.path.join(site_dir, src[len("/apple-omarchy-themes/"):])
            else:
                resolved = os.path.normpath(os.path.join(os.path.dirname(path), src))
            if not os.path.exists(resolved):
                errors.append(f"{path}: missing image asset {src} -> {resolved}")

    for tag, href in p.links:
        if href.startswith(("http://", "https://", "mailto:", "#", "data:")):
            continue
        clean = href.split("#", 1)[0].split("?", 1)[0]
        if not clean:
            continue
        if clean.startswith("/apple-omarchy-themes/"):
            rel = clean[len("/apple-omarchy-themes/"):]
            resolved = os.path.join(site_dir, rel)
        elif clean.startswith("/"):
            resolved = os.path.join(site_dir, clean.lstrip("/"))
        else:
            resolved = os.path.normpath(os.path.join(os.path.dirname(path), clean))
        if os.path.isdir(resolved):
            resolved = os.path.join(resolved, "index.html")
        if not os.path.exists(resolved):
            errors.append(f"{path}: broken internal {tag} link {href} -> {resolved}")

if errors:
    for e in errors:
        print("ERROR:", e, file=sys.stderr)
    sys.exit(1)
PY

if grep -rnE '(ghp_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{30,}|AKIA[0-9A-Z]{16}|-----BEGIN (RSA|OPENSSH|EC) PRIVATE KEY-----)' site/ >/dev/null 2>&1; then
  fail "potential secret detected in site/"
fi

echo "product-check OK"
