package palette

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var reLowerHex = regexp.MustCompile(`^#[0-9a-f]{6}$`)

func assertAllCoreKeysValid(t *testing.T, p Palette) {
	t.Helper()
	m := p.Map()
	if len(m) != 26 {
		t.Fatalf("expected 26 entries in Map() (25 core + mode), got %d", len(m))
	}
	if m["mode"] != ModeDark && m["mode"] != ModeLight {
		t.Errorf("invalid mode %q", m["mode"])
	}
	for k, v := range m {
		if k == "mode" {
			continue
		}
		if !reLowerHex.MatchString(v) {
			t.Errorf("core key %q = %q is not valid lowercase #rrggbb", k, v)
		}
	}
}

func writeTempFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func TestResolveNativeNarniaColorsTOML(t *testing.T) {
	dir := t.TempDir()
	writeTempFile(t, dir, "colors.toml", `
# Narnia native palette
mode = "dark"
accent = "#eab869"
selection = "#3b4252"
muted = "#6e738d"
background = "#181c24"
dark_background = "#12151c"
darker_background = "#0d0f14"
lighter_background = "#232834"
foreground = "#e6dcc8"
dark_foreground = "#b8ae9b"
light_foreground = "#f2eadc"
bright_foreground = "#fff8ec"
red = "#c95b50"
yellow = "#eab869"
orange = "#d9824c"
green = "#a7c477"
cyan = "#78a9a6"
blue = "#6e91b8"
magenta = "#a882b0"
brown = "#7c5838"
bright_red = "#e07a6f"
bright_yellow = "#f5d08a"
bright_green = "#c1dc94"
bright_cyan = "#99c7c4"
bright_blue = "#91b3d6"
bright_magenta = "#c4a3cb"
cursor = "#eab869"
selection_foreground = "#fff8ec"
hyprland_active_border = "rgba(eab869ff) rgba(a7c477ff) 45deg"
hyprland_inactive_border = "rgba(3b4252aa)"
unknown_flag = 42
comment_note = "not a hex color"
`)

	p := Resolve(nil, "", dir)
	assertAllCoreKeysValid(t, p)

	if p.Mode != ModeDark {
		t.Errorf("mode = %q, want %q", p.Mode, ModeDark)
	}
	if p.Accent != "#eab869" {
		t.Errorf("accent = %q, want #eab869", p.Accent)
	}
	if p.ActiveBorder != "#eab869" {
		t.Errorf("active_border = %q, want #eab869", p.ActiveBorder)
	}
	if p.InactiveBorder != "#3b4252" {
		t.Errorf("inactive_border = %q, want #3b4252", p.InactiveBorder)
	}
	if p.Cursor != "#eab869" {
		t.Errorf("cursor = %q, want #eab869", p.Cursor)
	}
	if p.SelectionForeground != "#fff8ec" {
		t.Errorf("selection_foreground = %q, want #fff8ec", p.SelectionForeground)
	}
}

func TestResolveHybridSumiColorsTOML(t *testing.T) {
	dir := t.TempDir()
	writeTempFile(t, dir, "colors.toml", `
background = "#141414"
foreground = "#E8E3DC"
accent = "#C8553D"
selection_background = "#3A3230"
selection_foreground = "#F5F0E8"
color00 = "#1C1C1C"
color01 = "#D16969"
color02 = "#8FA876"
color03 = "#D9AE6C"
color04 = "#7A9BB8"
color05 = "#A98AB5"
color06 = "#6FA6A6"
color07 = "#D8D2C8"
color08 = "#66625E"
color09 = "#E88282"
color10 = "#A7C28D"
color11 = "#EDC685"
color12 = "#97B7D4"
color13 = "#C3A4CF"
color14 = "#8AC2C2"
color15 = "#F5F1EB"
# Canonical key should win over color01 alias.
red = "#BF4040"
`)

	p := Resolve(nil, "", dir)
	assertAllCoreKeysValid(t, p)

	if p.Mode != ModeDark {
		t.Errorf("mode = %q, want %q", p.Mode, ModeDark)
	}
	if p.Background != "#141414" {
		t.Errorf("background = %q, want #141414", p.Background)
	}
	if p.DarkBackground != "#1c1c1c" {
		t.Errorf("dark_background = %q, want #1c1c1c", p.DarkBackground)
	}
	if p.Red != "#bf4040" {
		t.Errorf("red = %q, want #bf4040 (canonical over color01)", p.Red)
	}
	if p.Green != "#8fa876" {
		t.Errorf("green = %q, want #8fa876", p.Green)
	}
	if p.BrightForeground != "#f5f1eb" {
		t.Errorf("bright_foreground = %q, want #f5f1eb", p.BrightForeground)
	}
	if p.Selection != "#3a3230" {
		t.Errorf("selection = %q, want #3a3230", p.Selection)
	}
	if p.SelectionForeground != "#f5f0e8" {
		t.Errorf("selection_foreground = %q, want #f5f0e8", p.SelectionForeground)
	}
}

func TestResolveLegacyArchwaveAlacrittyTOML(t *testing.T) {
	dir := t.TempDir()
	writeTempFile(t, dir, "alacritty.toml", `
[colors.primary]
background = '#0f111a'
foreground = "#d8dee9"

[colors.cursor]
text = '#0f111a'
cursor = "#88c0d0"

[colors.normal]
black = '#1a1d2b'
red = "#bf616a"
green = '#a3be8c'
yellow = "#ebcb8b"
blue = '#81a1c1'
magenta = "#b48ead"
cyan = '#88c0d0'
white = "#e5e9f0"

[colors.bright]
black = '#4c566a'
red = "#d06f79"
green = '#b1d196'
yellow = "#f0d399"
blue = '#93b5d6'
magenta = "#c49dbd"
cyan = '#99d1e0'
white = "#eceff4"
`)

	p := Resolve(nil, "", dir)
	assertAllCoreKeysValid(t, p)

	if p.Mode != ModeDark {
		t.Errorf("mode = %q, want %q", p.Mode, ModeDark)
	}
	if p.Background != "#0f111a" {
		t.Errorf("background = %q, want #0f111a", p.Background)
	}
	if p.Foreground != "#d8dee9" {
		t.Errorf("foreground = %q, want #d8dee9", p.Foreground)
	}
	if p.Cursor != "#88c0d0" {
		t.Errorf("cursor = %q, want #88c0d0", p.Cursor)
	}
	if p.Red != "#bf616a" || p.BrightCyan != "#99d1e0" || p.Muted != "#4c566a" {
		t.Errorf("unexpected mapped colors: red=%q bright_cyan=%q muted=%q", p.Red, p.BrightCyan, p.Muted)
	}
	if p.BrightForeground != "#eceff4" {
		t.Errorf("bright_foreground = %q, want #eceff4", p.BrightForeground)
	}
}

func TestResolvePartial18KeyCatalogSynthesis(t *testing.T) {
	catalog := map[string]string{
		"accent":         "#7aa2f7",
		"background":     "#1f2335",
		"foreground":     "#c0caf5",
		"red":            "#f7768e",
		"yellow":         "#e0af68",
		"green":          "#9ece6a",
		"cyan":           "#7dcfff",
		"blue":           "#7aa2f7",
		"magenta":        "#bb9af7",
		"bright_red":     "#ff899d",
		"bright_yellow":  "#faba4a",
		"bright_green":   "#b9f27c",
		"bright_cyan":    "#0db9d7",
		"bright_blue":    "#89ddff",
		"bright_magenta": "#c099ff",
		"muted":          "#565f89",
		"selection":      "#2e3c64",
		"cursor":         "#C0CAF5",
	}

	p := Resolve(catalog, "", "")
	assertAllCoreKeysValid(t, p)

	if p.Mode != ModeDark {
		t.Errorf("mode = %q, want %q", p.Mode, ModeDark)
	}
	if p.Cursor != "#c0caf5" {
		t.Errorf("cursor = %q, want #c0caf5", p.Cursor)
	}
	if p.DarkBackground == "" || p.DarkerBackground == "" || p.LighterBackground == "" {
		t.Errorf("expected synthesized background shades, got dark=%q darker=%q lighter=%q",
			p.DarkBackground, p.DarkerBackground, p.LighterBackground)
	}
	if p.Orange == "" || p.Brown == "" {
		t.Errorf("expected synthesized orange/brown, got orange=%q brown=%q", p.Orange, p.Brown)
	}
	// Verify light/dark ordering via luminance.
	if RelativeLuminance(p.DarkerBackground) >= RelativeLuminance(p.Background) {
		t.Errorf("expected darker_background luminance < background luminance")
	}
	if RelativeLuminance(p.LighterBackground) <= RelativeLuminance(p.Background) {
		t.Errorf("expected lighter_background luminance > background luminance")
	}
}

func TestResolveLightModeDetectionAndLuminanceFallback(t *testing.T) {
	// 1. light.mode file overrides dark catalogMode.
	dir := t.TempDir()
	writeTempFile(t, dir, "light.mode", "")
	pFile := Resolve(map[string]string{
		"background": "#1a1b26",
		"foreground": "#c0caf5",
	}, ModeDark, dir)
	if pFile.Mode != ModeLight {
		t.Errorf("light.mode file: got mode %q, want %q", pFile.Mode, ModeLight)
	}
	assertAllCoreKeysValid(t, pFile)

	// 2. Luminance fallback detects light background.
	pLumLight := Resolve(map[string]string{
		"background": "#f2f2f7",
		"foreground": "#1c1c1e",
	}, "", "")
	if pLumLight.Mode != ModeLight {
		t.Errorf("light luminance fallback: got mode %q, want %q", pLumLight.Mode, ModeLight)
	}
	assertAllCoreKeysValid(t, pLumLight)

	// 3. Luminance fallback detects dark background.
	pLumDark := Resolve(map[string]string{
		"background": "#222436",
		"foreground": "#c8d3f5",
	}, "", "")
	if pLumDark.Mode != ModeDark {
		t.Errorf("dark luminance fallback: got mode %q, want %q", pLumDark.Mode, ModeDark)
	}

	// 4. Explicit TOML mode beats light.mode file.
	dir2 := t.TempDir()
	writeTempFile(t, dir2, "light.mode", "")
	writeTempFile(t, dir2, "colors.toml", `mode = "dark"`+"\n"+`background = "#f2f2f7"`)
	pToml := Resolve(nil, ModeLight, dir2)
	if pToml.Mode != ModeDark {
		t.Errorf("explicit TOML mode should win over light.mode: got %q, want %q", pToml.Mode, ModeDark)
	}
}

func TestNormalizeHexAndHelpers(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"#ABC", "#aabbcc", true},
		{"#1a2b3c", "#1a2b3c", true},
		{"1A2B3C", "#1a2b3c", true},
		{"#1A2B3CFF", "#1a2b3c", true},
		{"rgba(eab869ff)", "#eab869", true},
		{"rgb(eab869)", "#eab869", true},
		{"rgb(255, 0, 128)", "#ff0080", true},
		{"rgba(10, 20, 30, 0.5)", "#0a141e", true},
		{"rgb(256, 0, 0)", "", false},
		{"not-hex", "", false},
		{"", "", false},
	}
	for _, tc := range cases {
		got, ok := NormalizeHex(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("NormalizeHex(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}

	if got := HexToARGB("#7AA2F7"); got != "0xff7aa2f7" {
		t.Errorf("HexToARGB = %q, want 0xff7aa2f7", got)
	}
	if got := Mix("#000000", "#ffffff", 0.5); got != "#808080" {
		t.Errorf("Mix mid gray = %q, want #808080", got)
	}
	if ratio := ContrastRatio("#000000", "#ffffff"); ratio < 20.99 || ratio > 21.01 {
		t.Errorf("ContrastRatio(black, white) = %f, want ~21", ratio)
	}
}

func TestNearestMacAccentColorAndName(t *testing.T) {
	cases := []struct {
		name  string
		hex   string
		want  int
		label string
	}{
		{"blue", "#007aff", 4, "Blue"},
		{"blue-alt", "#5e81ac", 4, "Blue"},
		{"red", "#ff3b30", 0, "Red"},
		{"red-alt", "#e0383e", 0, "Red"},
		{"orange", "#ff9500", 1, "Orange"},
		{"orange-alt", "#f7821b", 1, "Orange"},
		{"yellow", "#ffcc00", 2, "Yellow"},
		{"yellow-alt", "#f6c800", 2, "Yellow"},
		{"green", "#28cd41", 3, "Green"},
		{"green-alt", "#62ba46", 3, "Green"},
		{"purple", "#af52de", 5, "Purple"},
		{"purple-alt", "#953d96", 5, "Purple"},
		{"pink", "#ff2d55", 6, "Pink"},
		{"pink-alt", "#f74f9e", 6, "Pink"},
		{"gray", "#808080", -1, "Graphite"},
		{"near-gray", "#7c7f85", -1, "Graphite"},
		{"white", "#ffffff", -1, "Graphite"},
		{"black", "#0d0d0d", -1, "Graphite"},
	}
	for _, tc := range cases {
		got := NearestMacAccentColor(tc.hex)
		if got != tc.want {
			t.Errorf("%s (%s): NearestMacAccentColor = %d (%s), want %d (%s)",
				tc.name, tc.hex, got, MacAccentName(got), tc.want, tc.label)
		}
		if label := MacAccentName(got); label != tc.label {
			t.Errorf("%s: MacAccentName(%d) = %q, want %q", tc.name, got, label, tc.label)
		}
	}
}

func TestMacHighlightColorString(t *testing.T) {
	reFloat := regexp.MustCompile(`^[0-9]\.[0-9]{6}$`)

	cases := []struct {
		name      string
		selection string
		accent    string
		mode      string
	}{
		{"explicit-selection", "#3b82f6", "#007aff", ModeDark},
		{"fallback-dark", "", "#7aa2f7", ModeDark},
		{"fallback-light", "", "#1e66f5", ModeLight},
		{"both-empty-light", "", "", ModeLight},
	}
	for _, tc := range cases {
		got := MacHighlightColorString(tc.selection, tc.accent, tc.mode)
		parts := strings.Split(got, " ")
		if len(parts) != 3 {
			t.Fatalf("%s: expected 3 space-separated floats, got %q", tc.name, got)
		}
		for i, part := range parts {
			if !reFloat.MatchString(part) {
				t.Errorf("%s: component %d (%q) does not match %%.6f", tc.name, i, part)
			}
			v, err := strconv.ParseFloat(part, 64)
			if err != nil || v < 0.0 || v > 1.0 {
				t.Errorf("%s: component %d (%q) out of [0,1]", tc.name, i, part)
			}
		}
	}
}

func TestANSI16LengthAndValidity(t *testing.T) {
	p := Resolve(map[string]string{
		"background": "#1a1b26",
		"foreground": "#c0caf5",
	}, ModeDark, "")
	ansi := p.ANSI16()
	if len(ansi) != 16 {
		t.Fatalf("expected 16 ANSI colors, got %d", len(ansi))
	}
	for i, c := range ansi {
		if !reLowerHex.MatchString(c) {
			t.Errorf("ANSI16[%d] = %q is not valid lowercase #rrggbb", i, c)
		}
	}
	if ansi[0] != p.DarkBackground {
		t.Errorf("ANSI16[0] = %q, want DarkBackground %q", ansi[0], p.DarkBackground)
	}
	if ansi[7] != p.LightForeground {
		t.Errorf("ANSI16[7] = %q, want LightForeground %q", ansi[7], p.LightForeground)
	}
	if ansi[8] != p.Muted {
		t.Errorf("ANSI16[8] = %q, want Muted %q", ansi[8], p.Muted)
	}
	if ansi[15] != p.BrightForeground {
		t.Errorf("ANSI16[15] = %q, want BrightForeground %q", ansi[15], p.BrightForeground)
	}
}
