# Product Checklist — Omarchy Themes for Mac Marketing Site (`site/`)

Applies to the public static marketing site at `https://crueber.github.io/apple-omarchy-themes/`. Verified automatically by `make product-check` (`scripts/check-product.sh`).

1. **Privacy policy:** N/A — static informational site with zero accounts, forms, payments, analytics, cookies, or third-party embeds. (Desktop app privacy guarantees are documented on `/support/` and `SECURITY.md`.)
2. **Terms & conditions:** N/A — static informational site with zero accounts, payments, or acceptable-use rules. Software is provided under the MIT License (`LICENSE`).
3. **Cookie consent banner:** N/A — zero cookies set; essential-only default with no tracking scripts.
4. **Analytics setup:** N/A — no analytics or telemetry scripts included.
5. **Remove frontend secrets:** Checked — static HTML/CSS/JS only; scanned by `scripts/check-product.sh` for secret patterns.
6. **Enforce HTTPS:** Checked — hosted on GitHub Pages with HTTPS enforced and absolute `https://` canonical/OG URLs.
7. **Meta titles and descriptions:** Checked — every page has `<title>` (≤60 chars), meta description (100–165 chars), canonical URL, Open Graph tags, and Twitter Card tags.
8. **Social preview image:** Checked — `assets/social/card.svg` renders `assets/social/card.png` (1200×630, <300 KB) and `site/assets/og.png`; `assets/social/github-preview.png` (1280×640) for GitHub repo settings.
9. **Favicon:** Checked — `favicon.svg`, `favicon.ico` (16/32/48), `apple-touch-icon.png` (180×180), and `icon-512.png` (512×512 maskable in `site.webmanifest`) derived from `assets/brand/icon.svg` and `build/appicon.png`.
10. **Sitemap and robots.txt:** Checked — `site/sitemap.xml` lists canonical public URLs; `site/robots.txt` references sitemap.
11. **Image alt text:** Checked — every `<img>` in `site/` has meaningful descriptive `alt` text.
12. **Image compression:** Checked — screenshots exported as compressed WebP in `site/assets/screenshots/` with explicit `width`/`height`; LCP hero image eager, below-fold images `loading="lazy"`.
13. **Page load speed check:** Checked — zero frameworks, zero external fonts/CDNs, zero build bloat (<30 KB HTML/CSS/JS plus compressed WebP screenshots).
14. **Color contrast fixes:** Checked — obsidian/cream/gold/cyan palette meets WCAG 2.2 AA contrast (≥4.5:1 normal text, ≥3:1 large text and UI controls).
15. **Mobile responsiveness:** Checked — fluid grid, ≥16px body text, ≥44×44px tap targets, zero horizontal overflow verified at 390×844 in Obscura.
16. **Custom 404 page:** Checked — branded `site/404.html` served by GitHub Pages with HTTP 404 status.
17. **Broken link fixes:** Checked — internal links verified by `scripts/check-product.sh`.
18. **Form validation:** N/A — no forms on the static site.
19. **Spam protection:** N/A — no forms or user submissions on the static site.
20. **Single clear CTA:** Checked — **Download for Mac** (pointing to `https://github.com/crueber/apple-omarchy-themes/releases/latest`) repeated consistently in header, hero, and footer.
