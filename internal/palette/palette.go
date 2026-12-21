// Package palette resolves, normalizes, and converts Omarchy theme color palettes
// for consumption by macOS theming backends and UI templates.
package palette

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

const (
	ModeDark  = "dark"
	ModeLight = "light"

	defaultDarkBG  = "#1a1b26"
	defaultDarkFG  = "#c0caf5"
	defaultLightBG = "#f5f5f7"
	defaultLightFG = "#1d1d1f"
)

// Palette represents a fully resolved Omarchy theme palette.
// All 25 core color fields are guaranteed to be valid lowercase "#rrggbb" strings
// when produced by Resolve.
type Palette struct {
	Mode string `json:"mode"`

	Accent            string `json:"accent"`
	Selection         string `json:"selection"`
	Muted             string `json:"muted"`
	Background        string `json:"background"`
	DarkBackground    string `json:"dark_background"`
	DarkerBackground  string `json:"darker_background"`
	LighterBackground string `json:"lighter_background"`
	Foreground        string `json:"foreground"`
	DarkForeground    string `json:"dark_foreground"`
	LightForeground   string `json:"light_foreground"`
	BrightForeground  string `json:"bright_foreground"`
	Red               string `json:"red"`
	Yellow            string `json:"yellow"`
	Orange            string `json:"orange"`
	Green             string `json:"green"`
	Cyan              string `json:"cyan"`
	Blue              string `json:"blue"`
	Magenta           string `json:"magenta"`
	Brown             string `json:"brown"`
	BrightRed         string `json:"bright_red"`
	BrightYellow      string `json:"bright_yellow"`
	BrightGreen       string `json:"bright_green"`
	BrightCyan        string `json:"bright_cyan"`
	BrightBlue        string `json:"bright_blue"`
	BrightMagenta     string `json:"bright_magenta"`

	// Optional extras populated when present in theme files.
	Cursor              string `json:"cursor,omitempty"`
	SelectionForeground string `json:"selection_foreground,omitempty"`
	ActiveBorder        string `json:"active_border,omitempty"`
	InactiveBorder      string `json:"inactive_border,omitempty"`
}

// Map returns all 25 core palette keys plus "mode" for template/JSON export.
func (p Palette) Map() map[string]string {
	return map[string]string{
		"mode":               p.Mode,
		"accent":             p.Accent,
		"selection":          p.Selection,
		"muted":              p.Muted,
		"background":         p.Background,
		"dark_background":    p.DarkBackground,
		"darker_background":  p.DarkerBackground,
		"lighter_background": p.LighterBackground,
		"foreground":         p.Foreground,
		"dark_foreground":    p.DarkForeground,
		"light_foreground":   p.LightForeground,
		"bright_foreground":  p.BrightForeground,
		"red":                p.Red,
		"yellow":             p.Yellow,
		"orange":             p.Orange,
		"green":              p.Green,
		"cyan":               p.Cyan,
		"blue":               p.Blue,
		"magenta":            p.Magenta,
		"brown":              p.Brown,
		"bright_red":         p.BrightRed,
		"bright_yellow":      p.BrightYellow,
		"bright_green":       p.BrightGreen,
		"bright_cyan":        p.BrightCyan,
		"bright_blue":        p.BrightBlue,
		"bright_magenta":     p.BrightMagenta,
	}
}

// ANSI16 returns the standard 16 terminal colors ordered [0..15].
func (p Palette) ANSI16() [16]string {
	c0 := p.DarkBackground
	if c0 == "" {
		c0 = p.Background
	}
	c7 := p.LightForeground
	if c7 == "" {
		c7 = p.Foreground
	}
	c15 := p.BrightForeground
	if c15 == "" {
		c15 = p.Foreground
	}
	return [16]string{
		c0,
		p.Red,
		p.Green,
		p.Yellow,
		p.Blue,
		p.Magenta,
		p.Cyan,
		c7,
		p.Muted,
		p.BrightRed,
		p.BrightGreen,
		p.BrightYellow,
		p.BrightBlue,
		p.BrightMagenta,
		p.BrightCyan,
		c15,
	}
}

// Resolve builds a complete Palette by seeding from catalogColors, overlaying
// either <localThemeDir>/colors.toml or <localThemeDir>/alacritty.toml if present,
// determining Mode, and synthesizing any missing core color keys.
func Resolve(catalogColors map[string]string, catalogMode string, localThemeDir string) Palette {
	var p Palette

	// 1. Seed from catalog colors (aliases first, then canonical keys).
	applyColorMap(&p, catalogColors)

	var tomlMode string
	// 2. Overlay local colors.toml, or 3. fall back to local alacritty.toml.
	if localThemeDir != "" {
		colorsPath := filepath.Join(localThemeDir, "colors.toml")
		alacrittyPath := filepath.Join(localThemeDir, "alacritty.toml")
		if fileExists(colorsPath) {
			if m, err := parseColorsTOML(colorsPath, &p); err == nil {
				tomlMode = m
			}
		} else if fileExists(alacrittyPath) {
			_ = parseAlacrittyTOML(alacrittyPath, &p)
		}
	}

	// 5. Resolve mode: explicit TOML -> light.mode file -> catalogMode -> bg luminance.
	p.Mode = resolveMode(tomlMode, localThemeDir, catalogMode, p)

	// 4. Synthesize any missing core keys so all 25 fields are valid #rrggbb.
	synthesize(&p)

	return p
}

func resolveMode(tomlMode, localThemeDir, catalogMode string, p Palette) string {
	if m, ok := normalizeMode(tomlMode); ok {
		return m
	}
	if localThemeDir != "" && fileExists(filepath.Join(localThemeDir, "light.mode")) {
		return ModeLight
	}
	if m, ok := normalizeMode(catalogMode); ok {
		return m
	}
	bg := p.Background
	if bg == "" {
		bg = p.DarkBackground
	}
	if bg != "" {
		if RelativeLuminance(bg) > 0.45 {
			return ModeLight
		}
		return ModeDark
	}
	return ModeDark
}

func normalizeMode(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case ModeDark:
		return ModeDark, true
	case ModeLight:
		return ModeLight, true
	default:
		return "", false
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func parseColorsTOML(path string, p *Palette) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return "", err
	}

	var mode string
	strMap := make(map[string]string, len(raw))
	for k, v := range raw {
		lk := strings.ToLower(strings.TrimSpace(k))
		s, ok := v.(string)
		if !ok {
			continue
		}
		switch lk {
		case "mode", "theme_type":
			if m, ok := normalizeMode(s); ok && (mode == "" || lk == "mode") {
				mode = m
			}
		case "hyprland_active_border":
			if hex, ok := extractFirstColor(s); ok {
				p.ActiveBorder = hex
			}
		case "hyprland_inactive_border":
			if hex, ok := extractFirstColor(s); ok {
				p.InactiveBorder = hex
			}
		default:
			strMap[lk] = s
		}
	}

	applyColorMap(p, strMap)
	return mode, nil
}

func parseAlacrittyTOML(path string, p *Palette) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var raw struct {
		Colors struct {
			Primary struct {
				Background       string `toml:"background"`
				Foreground       string `toml:"foreground"`
				DimForeground    string `toml:"dim_foreground"`
				BrightForeground string `toml:"bright_foreground"`
			} `toml:"primary"`
			Cursor struct {
				Cursor string `toml:"cursor"`
			} `toml:"cursor"`
			Selection struct {
				Background string `toml:"background"`
				Text       string `toml:"text"`
			} `toml:"selection"`
			Normal struct {
				Black   string `toml:"black"`
				Red     string `toml:"red"`
				Green   string `toml:"green"`
				Yellow  string `toml:"yellow"`
				Blue    string `toml:"blue"`
				Magenta string `toml:"magenta"`
				Cyan    string `toml:"cyan"`
				White   string `toml:"white"`
			} `toml:"normal"`
			Bright struct {
				Black   string `toml:"black"`
				Red     string `toml:"red"`
				Green   string `toml:"green"`
				Yellow  string `toml:"yellow"`
				Blue    string `toml:"blue"`
				Magenta string `toml:"magenta"`
				Cyan    string `toml:"cyan"`
				White   string `toml:"white"`
			} `toml:"bright"`
		} `toml:"colors"`
	}
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return err
	}

	c := raw.Colors
	setIfHex(&p.Background, c.Primary.Background)
	setIfHex(&p.Foreground, c.Primary.Foreground)
	setIfHex(&p.DarkForeground, c.Primary.DimForeground)

	setIfHex(&p.DarkBackground, c.Normal.Black)
	setIfHex(&p.Red, c.Normal.Red)
	setIfHex(&p.Green, c.Normal.Green)
	setIfHex(&p.Yellow, c.Normal.Yellow)
	setIfHex(&p.Blue, c.Normal.Blue)
	setIfHex(&p.Magenta, c.Normal.Magenta)
	setIfHex(&p.Cyan, c.Normal.Cyan)
	setIfHex(&p.LightForeground, c.Normal.White)

	setIfHex(&p.Muted, c.Bright.Black)
	setIfHex(&p.BrightRed, c.Bright.Red)
	setIfHex(&p.BrightGreen, c.Bright.Green)
	setIfHex(&p.BrightYellow, c.Bright.Yellow)
	setIfHex(&p.BrightBlue, c.Bright.Blue)
	setIfHex(&p.BrightMagenta, c.Bright.Magenta)
	setIfHex(&p.BrightCyan, c.Bright.Cyan)
	setIfHex(&p.BrightForeground, c.Bright.White)
	// Explicit primary.bright_foreground overrides bright.white if both exist.
	setIfHex(&p.BrightForeground, c.Primary.BrightForeground)

	setIfHex(&p.Cursor, c.Cursor.Cursor)
	setIfHex(&p.Selection, c.Selection.Background)
	setIfHex(&p.SelectionForeground, c.Selection.Text)

	return nil
}

func setIfHex(dst *string, val string) {
	if hex, ok := NormalizeHex(val); ok {
		*dst = hex
	}
}

// applyColorMap applies normalized keys from m onto p in two passes so canonical
// Omarchy keys always take precedence over legacy/ANSI aliases regardless of
// map iteration order.
func applyColorMap(p *Palette, m map[string]string) {
	if len(m) == 0 {
		return
	}
	lower := make(map[string]string, len(m))
	for k, v := range m {
		lower[strings.ToLower(strings.TrimSpace(k))] = v
	}

	// Pass 1: ANSI indices and legacy aliases.
	aliasTargets := []struct {
		key string
		dst *string
	}{
		{"color00", &p.DarkBackground},
		{"color0", &p.DarkBackground},
		{"color01", &p.Red},
		{"color1", &p.Red},
		{"color02", &p.Green},
		{"color2", &p.Green},
		{"color03", &p.Yellow},
		{"color3", &p.Yellow},
		{"color04", &p.Blue},
		{"color4", &p.Blue},
		{"color05", &p.Magenta},
		{"color5", &p.Magenta},
		{"color06", &p.Cyan},
		{"color6", &p.Cyan},
		{"color07", &p.LightForeground},
		{"color7", &p.LightForeground},
		{"color08", &p.Muted},
		{"color8", &p.Muted},
		{"color09", &p.BrightRed},
		{"color9", &p.BrightRed},
		{"color10", &p.BrightGreen},
		{"color11", &p.BrightYellow},
		{"color12", &p.BrightBlue},
		{"color13", &p.BrightMagenta},
		{"color14", &p.BrightCyan},
		{"color15", &p.BrightForeground},

		{"bg", &p.Background},
		{"fg", &p.Foreground},
		{"dark_bg", &p.DarkBackground},
		{"darker_bg", &p.DarkerBackground},
		{"lighter_bg", &p.LighterBackground},
		{"dark_fg", &p.DarkForeground},
		{"light_fg", &p.LightForeground},
		{"bright_fg", &p.BrightForeground},
		{"purple", &p.Magenta},
		{"bright_purple", &p.BrightMagenta},
		{"selection_bg", &p.Selection},
		{"selection_background", &p.Selection},
		{"selection_fg", &p.SelectionForeground},
		{"selection_foreground", &p.SelectionForeground},
		{"cursor", &p.Cursor},
		{"active_border", &p.ActiveBorder},
		{"inactive_border", &p.InactiveBorder},
	}
	for _, item := range aliasTargets {
		if v, ok := lower[item.key]; ok {
			setIfHex(item.dst, v)
		}
	}

	// Pass 2: Canonical 25 Omarchy keys override aliases.
	coreTargets := []struct {
		key string
		dst *string
	}{
		{"accent", &p.Accent},
		{"selection", &p.Selection},
		{"muted", &p.Muted},
		{"background", &p.Background},
		{"dark_background", &p.DarkBackground},
		{"darker_background", &p.DarkerBackground},
		{"lighter_background", &p.LighterBackground},
		{"foreground", &p.Foreground},
		{"dark_foreground", &p.DarkForeground},
		{"light_foreground", &p.LightForeground},
		{"bright_foreground", &p.BrightForeground},
		{"red", &p.Red},
		{"yellow", &p.Yellow},
		{"orange", &p.Orange},
		{"green", &p.Green},
		{"cyan", &p.Cyan},
		{"blue", &p.Blue},
		{"magenta", &p.Magenta},
		{"brown", &p.Brown},
		{"bright_red", &p.BrightRed},
		{"bright_yellow", &p.BrightYellow},
		{"bright_green", &p.BrightGreen},
		{"bright_cyan", &p.BrightCyan},
		{"bright_blue", &p.BrightBlue},
		{"bright_magenta", &p.BrightMagenta},
	}
	for _, item := range coreTargets {
		if v, ok := lower[item.key]; ok {
			setIfHex(item.dst, v)
		}
	}
}

func synthesize(p *Palette) {
	isLight := p.Mode == ModeLight

	if p.Background == "" {
		if p.DarkBackground != "" {
			p.Background = p.DarkBackground
		} else if isLight {
			p.Background = defaultLightBG
		} else {
			p.Background = defaultDarkBG
		}
	}
	if p.Foreground == "" {
		if p.LightForeground != "" {
			p.Foreground = p.LightForeground
		} else if isLight {
			p.Foreground = defaultLightFG
		} else {
			p.Foreground = defaultDarkFG
		}
	}

	if isLight {
		if p.DarkBackground == "" {
			p.DarkBackground = Mix(p.Background, "#000000", 0.06)
		}
		if p.DarkerBackground == "" {
			p.DarkerBackground = Mix(p.Background, "#000000", 0.12)
		}
		if p.LighterBackground == "" {
			p.LighterBackground = Mix(p.Background, "#ffffff", 0.45)
		}
		if p.DarkForeground == "" {
			p.DarkForeground = Mix(p.Foreground, "#000000", 0.20)
		}
		if p.LightForeground == "" {
			p.LightForeground = Mix(p.Foreground, p.Background, 0.18)
		}
		if p.BrightForeground == "" {
			p.BrightForeground = Mix(p.Foreground, "#000000", 0.35)
		}
		fillDefault(&p.Red, "#d20f39")
		fillDefault(&p.Green, "#40a02b")
		fillDefault(&p.Yellow, "#df8e1d")
		fillDefault(&p.Blue, "#1e66f5")
		fillDefault(&p.Magenta, "#8839ef")
		fillDefault(&p.Cyan, "#179299")
	} else {
		if p.DarkBackground == "" {
			p.DarkBackground = Mix(p.Background, "#000000", 0.20)
		}
		if p.DarkerBackground == "" {
			p.DarkerBackground = Mix(p.Background, "#000000", 0.35)
		}
		if p.LighterBackground == "" {
			p.LighterBackground = Mix(p.Background, "#ffffff", 0.12)
		}
		if p.DarkForeground == "" {
			p.DarkForeground = Mix(p.Foreground, p.Background, 0.28)
		}
		if p.LightForeground == "" {
			p.LightForeground = Mix(p.Foreground, "#ffffff", 0.15)
		}
		if p.BrightForeground == "" {
			p.BrightForeground = Mix(p.Foreground, "#ffffff", 0.35)
		}
		fillDefault(&p.Red, "#f7768e")
		fillDefault(&p.Green, "#9ece6a")
		fillDefault(&p.Yellow, "#e0af68")
		fillDefault(&p.Blue, "#7aa2f7")
		fillDefault(&p.Magenta, "#bb9af7")
		fillDefault(&p.Cyan, "#7dcfff")
	}

	fillDefault(&p.Accent, p.Blue)
	if p.Muted == "" {
		p.Muted = Mix(p.Background, p.Foreground, 0.40)
	}
	if p.Selection == "" {
		if isLight {
			p.Selection = Mix(p.Background, p.Accent, 0.22)
		} else {
			p.Selection = Mix(p.Background, p.Accent, 0.28)
		}
	}
	if p.Orange == "" {
		p.Orange = Mix(p.Red, p.Yellow, 0.50)
	}
	if p.Brown == "" {
		if isLight {
			p.Brown = Mix(p.Orange, "#3b2314", 0.45)
		} else {
			p.Brown = Mix(p.Orange, p.Background, 0.35)
		}
	}

	if isLight {
		fillDefault(&p.BrightRed, Mix(p.Red, "#000000", 0.15))
		fillDefault(&p.BrightYellow, Mix(p.Yellow, "#000000", 0.15))
		fillDefault(&p.BrightGreen, Mix(p.Green, "#000000", 0.15))
		fillDefault(&p.BrightCyan, Mix(p.Cyan, "#000000", 0.15))
		fillDefault(&p.BrightBlue, Mix(p.Blue, "#000000", 0.15))
		fillDefault(&p.BrightMagenta, Mix(p.Magenta, "#000000", 0.15))
	} else {
		fillDefault(&p.BrightRed, Mix(p.Red, "#ffffff", 0.25))
		fillDefault(&p.BrightYellow, Mix(p.Yellow, "#ffffff", 0.25))
		fillDefault(&p.BrightGreen, Mix(p.Green, "#ffffff", 0.25))
		fillDefault(&p.BrightCyan, Mix(p.Cyan, "#ffffff", 0.25))
		fillDefault(&p.BrightBlue, Mix(p.Blue, "#ffffff", 0.25))
		fillDefault(&p.BrightMagenta, Mix(p.Magenta, "#ffffff", 0.25))
	}
}

func fillDefault(dst *string, val string) {
	if *dst == "" {
		*dst = val
	}
}

var (
	reColorToken = regexp.MustCompile(`(?i)rgba?\([^)]*\)|#[0-9a-f]{3,8}\b`)
	reFuncRGB    = regexp.MustCompile(`(?i)^rgba?\(([^)]*)\)$`)
)

func extractFirstColor(s string) (string, bool) {
	for _, tok := range reColorToken.FindAllString(s, -1) {
		if hex, ok := NormalizeHex(tok); ok {
			return hex, true
		}
	}
	return "", false
}

// NormalizeHex parses common CSS/Hyprland/TOML color representations and returns
// a lowercase "#rrggbb" string. Supported formats:
//   - #rrggbb, rrggbb
//   - #rgb
//   - #rrggbbaa
//   - rgba(rrggbbaa), rgb(rrggbb)
//   - rgb(r, g, b), rgba(r, g, b, a)
func NormalizeHex(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", false
	}

	if m := reFuncRGB.FindStringSubmatch(s); m != nil {
		inner := strings.TrimSpace(m[1])
		if strings.Contains(inner, ",") {
			parts := strings.Split(inner, ",")
			if len(parts) != 3 && len(parts) != 4 {
				return "", false
			}
			var rgb [3]uint8
			for i := 0; i < 3; i++ {
				v, err := strconv.Atoi(strings.TrimSpace(parts[i]))
				if err != nil || v < 0 || v > 255 {
					return "", false
				}
				rgb[i] = uint8(v)
			}
			return fmt.Sprintf("#%02x%02x%02x", rgb[0], rgb[1], rgb[2]), true
		}
		if isHexString(inner) && (len(inner) == 6 || len(inner) == 8) {
			return "#" + strings.ToLower(inner[:6]), true
		}
		return "", false
	}

	if strings.HasPrefix(s, "#") {
		h := strings.ToLower(s[1:])
		if !isHexString(h) {
			return "", false
		}
		switch len(h) {
		case 3:
			return fmt.Sprintf("#%c%c%c%c%c%c", h[0], h[0], h[1], h[1], h[2], h[2]), true
		case 6, 8:
			return "#" + h[:6], true
		default:
			return "", false
		}
	}

	// Bare 6-digit hex (e.g. "eab869").
	if len(s) == 6 && isHexString(s) {
		return "#" + strings.ToLower(s), true
	}

	return "", false
}

func isHexString(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// HexToRGB parses a color string into 8-bit sRGB channels.
// Invalid inputs return (0, 0, 0).
func HexToRGB(hex string) (r, g, b uint8) {
	norm, ok := NormalizeHex(hex)
	if !ok {
		return 0, 0, 0
	}
	rv, _ := strconv.ParseUint(norm[1:3], 16, 8)
	gv, _ := strconv.ParseUint(norm[3:5], 16, 8)
	bv, _ := strconv.ParseUint(norm[5:7], 16, 8)
	return uint8(rv), uint8(gv), uint8(bv)
}

// HexToRGBFloat parses a color string into normalized sRGB floats in [0.0, 1.0].
func HexToRGBFloat(hex string) (r, g, b float64) {
	ru, gu, bu := HexToRGB(hex)
	return float64(ru) / 255.0, float64(gu) / 255.0, float64(bu) / 255.0
}

// HexToARGB returns an opaque "0xffrrggbb" string suitable for JankyBorders.
func HexToARGB(hex string) string {
	norm, ok := NormalizeHex(hex)
	if !ok {
		return "0xff000000"
	}
	return "0xff" + norm[1:7]
}

// Mix linearly interpolates from hexA (t=0) to hexB (t=1) in sRGB space.
func Mix(hexA, hexB string, t float64) string {
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	r1, g1, b1 := HexToRGB(hexA)
	r2, g2, b2 := HexToRGB(hexB)
	r := clampByte(math.Round(float64(r1) + (float64(r2)-float64(r1))*t))
	g := clampByte(math.Round(float64(g1) + (float64(g2)-float64(g1))*t))
	b := clampByte(math.Round(float64(b1) + (float64(b2)-float64(b1))*t))
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}

func srgbToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// RelativeLuminance returns the WCAG 2.1 relative luminance in [0.0, 1.0].
func RelativeLuminance(hex string) float64 {
	r, g, b := HexToRGBFloat(hex)
	return 0.2126*srgbToLinear(r) + 0.7152*srgbToLinear(g) + 0.0722*srgbToLinear(b)
}

// ContrastRatio returns the WCAG 2.1 contrast ratio in [1.0, 21.0].
func ContrastRatio(hexA, hexB string) float64 {
	l1 := RelativeLuminance(hexA)
	l2 := RelativeLuminance(hexB)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

type oklab struct {
	l, a, b float64
}

func hexToOKLab(hex string) oklab {
	sr, sg, sb := HexToRGBFloat(hex)
	r := srgbToLinear(sr)
	g := srgbToLinear(sg)
	b := srgbToLinear(sb)

	l := 0.4122214708*r + 0.5363325363*g + 0.0514459929*b
	m := 0.2119034982*r + 0.6806995451*g + 0.1073969566*b
	s := 0.0883024619*r + 0.2817188376*g + 0.6299787005*b

	l_ := math.Cbrt(l)
	m_ := math.Cbrt(m)
	s_ := math.Cbrt(s)

	return oklab{
		l: 0.2104542553*l_ + 0.7936177850*m_ - 0.0040720468*s_,
		a: 1.9779984951*l_ - 2.4285922050*m_ + 0.4505937099*s_,
		b: 0.0259040371*l_ + 0.7827717662*m_ - 0.8086757660*s_,
	}
}

type macAccentRef struct {
	code int
	lab  oklab
}

var macAccentRefs = []macAccentRef{
	{code: 0, lab: hexToOKLab("#ff3b30")}, // Red
	{code: 1, lab: hexToOKLab("#ff9500")}, // Orange
	{code: 2, lab: hexToOKLab("#ffcc00")}, // Yellow
	{code: 3, lab: hexToOKLab("#28cd41")}, // Green
	{code: 4, lab: hexToOKLab("#007aff")}, // Blue
	{code: 5, lab: hexToOKLab("#af52de")}, // Purple
	{code: 6, lab: hexToOKLab("#ff2d55")}, // Pink
}

// NearestMacAccentColor maps hex to the perceptually closest macOS AppleAccentColor
// index using OKLab distance. Low-chroma grays (chroma < 0.045) return -1 (Graphite).
func NearestMacAccentColor(hex string) int {
	c := hexToOKLab(hex)
	if math.Hypot(c.a, c.b) < 0.045 {
		return -1
	}

	bestCode := 4 // Blue fallback
	bestDist := math.Inf(1)
	for _, ref := range macAccentRefs {
		dl := c.l - ref.lab.l
		da := c.a - ref.lab.a
		db := c.b - ref.lab.b
		d := dl*dl + da*da + db*db
		if d < bestDist {
			bestDist = d
			bestCode = ref.code
		}
	}
	return bestCode
}

// MacAccentName returns the human-readable macOS accent color name for code.
func MacAccentName(code int) string {
	switch code {
	case -1:
		return "Graphite"
	case 0:
		return "Red"
	case 1:
		return "Orange"
	case 2:
		return "Yellow"
	case 3:
		return "Green"
	case 4:
		return "Blue"
	case 5:
		return "Purple"
	case 6:
		return "Pink"
	default:
		return "Unknown"
	}
}

// MacHighlightColorString formats a selection highlight color as space-separated
// RGB floats ("%.6f %.6f %.6f") in [0.0, 1.0] suitable for AppleHighlightColor.
func MacHighlightColorString(selectionHex, accentHex, mode string) string {
	chosen, ok := NormalizeHex(selectionHex)
	if !ok {
		acc, accOK := NormalizeHex(accentHex)
		if !accOK {
			if strings.EqualFold(strings.TrimSpace(mode), ModeLight) {
				acc = "#1e66f5"
			} else {
				acc = "#7aa2f7"
			}
		}
		if strings.EqualFold(strings.TrimSpace(mode), ModeLight) {
			chosen = Mix(acc, "#ffffff", 0.55)
		} else {
			chosen = Mix(acc, "#1a1b26", 0.45)
		}
	}

	r, g, b := HexToRGBFloat(chosen)
	return fmt.Sprintf("%.6f %.6f %.6f", clampUnit(r), clampUnit(g), clampUnit(b))
}

func clampUnit(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
