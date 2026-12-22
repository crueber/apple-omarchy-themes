package adapters

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"git.packden.us/crueber/apple-omarchy-themes/internal/palette"
	"git.packden.us/crueber/apple-omarchy-themes/internal/state"
)

type recordedCmd struct {
	name string
	args []string
}

type accentCall struct {
	useAccent    bool
	accent       int
	useHighlight bool
	highlight    string
}

type mockMacSystem struct {
	darkMode     bool
	setDarkCalls []bool
	setAccent    []accentCall
	resetAccent  []accentCall
	failSetDark  bool
}

func (m *mockMacSystem) IsDarkMode() bool { return m.darkMode }

func (m *mockMacSystem) SetDarkMode(dark bool) bool {
	m.setDarkCalls = append(m.setDarkCalls, dark)
	if m.failSetDark {
		return false
	}
	m.darkMode = dark
	return true
}

func (m *mockMacSystem) SetAccentState(useAccent bool, accent int, useHighlight bool, highlight string) {
	m.setAccent = append(m.setAccent, accentCall{
		useAccent:    useAccent,
		accent:       accent,
		useHighlight: useHighlight,
		highlight:    highlight,
	})
}

func (m *mockMacSystem) ResetAccentState(hasAccent bool, accent int, hasHighlight bool, highlight string) {
	m.resetAccent = append(m.resetAccent, accentCall{
		useAccent:    hasAccent,
		accent:       accent,
		useHighlight: hasHighlight,
		highlight:    highlight,
	})
}

type testHarness struct {
	env     *Env
	appsDir string
	mac     *mockMacSystem
	cmds    []recordedCmd
	bins    map[string]string
	backups map[string]string
}

func newTestHarness(t *testing.T) *testHarness {
	t.Helper()
	home := t.TempDir()
	apps := filepath.Join(home, "Applications")
	if err := os.MkdirAll(apps, 0o755); err != nil {
		t.Fatal(err)
	}
	h := &testHarness{
		appsDir: apps,
		mac:     &mockMacSystem{darkMode: false},
		bins:    map[string]string{},
		backups: map[string]string{},
	}
	h.env = &Env{
		HomeDir: home,
		AppDirs: []string{apps},
		LookPath: func(name string) (string, error) {
			if p, ok := h.bins[name]; ok {
				return p, nil
			}
			return "", os.ErrNotExist
		},
		RunCmd: func(name string, args ...string) error {
			cp := make([]string, len(args))
			copy(cp, args)
			h.cmds = append(h.cmds, recordedCmd{name: name, args: cp})
			return nil
		},
		MacSystem: h.mac,
	}
	return h
}

func (h *testHarness) makeApp(t *testing.T, name string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(h.appsDir, name), 0o755); err != nil {
		t.Fatal(err)
	}
}

func (h *testHarness) req(mode string) ApplyRequest {
	p := palette.Resolve(map[string]string{
		"accent":     "#7aa2f7",
		"background": "#1a1b26",
		"foreground": "#c0caf5",
		"selection":  "#33467c",
		"muted":      "#565f89",
		"red":        "#f7768e",
		"green":      "#9ece6a",
		"yellow":     "#e0af68",
		"blue":       "#7aa2f7",
		"magenta":    "#bb9af7",
		"cyan":       "#7dcfff",
	}, mode, "")
	if mode == palette.ModeLight {
		p = palette.Resolve(map[string]string{
			"accent":     "#1e66f5",
			"background": "#eff1f5",
			"foreground": "#4c4f69",
			"selection":  "#ccd0da",
			"muted":      "#8c8fa1",
		}, palette.ModeLight, "")
	}
	return ApplyRequest{
		ThemeSlug: "tokyo-night",
		ThemeName: "Tokyo Night",
		ThemeDir:  "/tmp/themes/tokyo-night",
		Palette:   p,
		Options:   map[string]string{},
		StoreBackup: func(key, val string) error {
			h.backups[key] = val
			return nil
		},
		GetBackup: func(key string) (string, bool) {
			v, ok := h.backups[key]
			return v, ok
		},
	}
}

func (h *testHarness) findInfo(reg *Registry, id string) AdapterInfo {
	for _, info := range reg.List() {
		if info.ID == id {
			return info
		}
	}
	return AdapterInfo{}
}

func TestDetection(t *testing.T) {
	h := newTestHarness(t)
	reg := NewRegistry(h.env)

	// Initially only system + custom-hook should be installed.
	for _, id := range []string{"ghostty", "iterm2", "alacritty", "kitty", "wezterm", "vscode", "cursor", "zed", "neovim", "btop", "tmux", "obsidian", "starship", "jankyborders", "sketchybar"} {
		if info := h.findInfo(reg, id); info.Installed {
			t.Errorf("expected %s to not be installed", id)
		}
	}
	if !h.findInfo(reg, "macos-appearance").Installed {
		t.Error("expected macos-appearance to be installed")
	}
	if !h.findInfo(reg, "macos-accent").Installed {
		t.Error("expected macos-accent to be installed")
	}

	h.makeApp(t, "Ghostty.app")
	h.makeApp(t, "iTerm.app")
	h.makeApp(t, "Visual Studio Code.app")
	h.makeApp(t, "Cursor.app")
	h.makeApp(t, "Obsidian.app")
	h.bins["nvim"] = "/usr/local/bin/nvim"
	h.bins["btop"] = "/usr/local/bin/btop"
	h.bins["tmux"] = "/usr/local/bin/tmux"
	h.bins["starship"] = "/usr/local/bin/starship"
	h.bins["borders"] = "/usr/local/bin/borders"
	h.bins["sketchybar"] = "/usr/local/bin/sketchybar"

	for _, id := range []string{"ghostty", "iterm2", "vscode", "cursor", "obsidian", "neovim", "btop", "tmux", "starship", "jankyborders", "sketchybar"} {
		if info := h.findInfo(reg, id); !info.Installed {
			t.Errorf("expected %s to be installed", id)
		}
	}

	// Config-dir detection for Alacritty, Kitty, WezTerm, Zed.
	for _, dir := range []string{"alacritty", "kitty", "wezterm", "zed"} {
		if err := os.MkdirAll(filepath.Join(h.env.HomeDir, ".config", dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if !h.findInfo(reg, dir).Installed {
			t.Errorf("expected %s to be detected via config dir", dir)
		}
	}
}

func TestSystemAdapters(t *testing.T) {
	h := newTestHarness(t)
	req := h.req(palette.ModeDark)

	// macos-appearance
	app := macosAppearanceAdapter{}
	res, err := app.Apply(h.env, req)
	if err != nil || !res.Applied {
		t.Fatalf("appearance apply failed: %+v, err=%v", res, err)
	}
	if !h.mac.darkMode {
		t.Fatal("expected dark mode to be true")
	}
	if err := app.Revert(h.env, RevertContext{Original: state.OriginalMacState{DarkMode: false}}); err != nil {
		t.Fatalf("appearance revert failed: %v", err)
	}
	if h.mac.darkMode {
		t.Fatal("expected dark mode to revert to false")
	}

	// macos-accent
	acc := macosAccentAdapter{}
	res, err = acc.Apply(h.env, req)
	if err != nil || !res.Applied {
		t.Fatalf("accent apply failed: %+v, err=%v", res, err)
	}
	if len(h.mac.setAccent) != 1 {
		t.Fatalf("expected 1 SetAccentState call, got %d", len(h.mac.setAccent))
	}
	wantCode := palette.NearestMacAccentColor(req.Palette.Accent)
	wantHL := palette.MacHighlightColorString(req.Palette.Selection, req.Palette.Accent, req.Palette.Mode)
	got := h.mac.setAccent[0]
	if !got.useAccent || got.accent != wantCode || !got.useHighlight || got.highlight != wantHL {
		t.Fatalf("unexpected accent call: got %+v, want code=%d hl=%q", got, wantCode, wantHL)
	}
	orig := state.OriginalMacState{
		HasAccentColor:    true,
		AccentColor:       3,
		HasHighlightColor: false,
		HighlightColor:    "",
	}
	if err := acc.Revert(h.env, RevertContext{Original: orig}); err != nil {
		t.Fatalf("accent revert failed: %v", err)
	}
	if len(h.mac.resetAccent) != 1 || h.mac.resetAccent[0].accent != 3 || !h.mac.resetAccent[0].useAccent || h.mac.resetAccent[0].useHighlight {
		t.Fatalf("unexpected resetAccent call: %+v", h.mac.resetAccent)
	}
}

func TestGhosttyAdapter(t *testing.T) {
	h := newTestHarness(t)
	g := ghosttyAdapter{}
	themePath := g.themePath(h.env)
	cfgPath := g.configPath(h.env)

	// 1. Default options: writes theme, does not touch config, does not signal.
	req := h.req(palette.ModeDark)
	res, err := g.Apply(h.env, req)
	if err != nil || !res.Applied {
		t.Fatalf("ghostty apply failed: %+v err=%v", res, err)
	}
	data, err := os.ReadFile(themePath)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	for _, want := range []string{"background = #1a1b26", "foreground = #c0caf5", "palette = 0=", "palette = 15="} {
		if !strings.Contains(content, want) {
			t.Errorf("ghostty theme missing %q:\n%s", want, content)
		}
	}
	if len(h.cmds) != 0 {
		t.Errorf("expected no pkill without liveReloadSignal, got %+v", h.cmds)
	}
	if pathExists(cfgPath) {
		t.Errorf("expected config not to be created without autoWireConfig")
	}

	// 2. autoWireConfig with existing regular config creates .omarchy-bak and managed block.
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	origCfg := "font-size = 14\n"
	if err := os.WriteFile(cfgPath, []byte(origCfg), 0o644); err != nil {
		t.Fatal(err)
	}
	req.Options = map[string]string{"autoWireConfig": "true", "liveReloadSignal": "true"}
	res, err = g.Apply(h.env, req)
	if err != nil || !res.Applied || res.Warning != "" {
		t.Fatalf("ghostty autoWire apply failed: %+v err=%v", res, err)
	}
	bakData, err := os.ReadFile(cfgPath + ".omarchy-bak")
	if err != nil || string(bakData) != origCfg {
		t.Fatalf("unexpected backup: %q err=%v", string(bakData), err)
	}
	wiredData, _ := os.ReadFile(cfgPath)
	if !strings.Contains(string(wiredData), "# BEGIN omarchy-themes-for-mac\ntheme = omarchy-themes-for-mac\n# END omarchy-themes-for-mac\n") {
		t.Fatalf("missing managed block:\n%s", string(wiredData))
	}
	if len(h.cmds) != 1 || h.cmds[0].name != "pkill" || !reflect.DeepEqual(h.cmds[0].args, []string{"-USR2", "ghostty"}) {
		t.Fatalf("expected pkill -USR2 ghostty, got %+v", h.cmds)
	}

	// Re-applying updates the block in place (no duplication).
	if _, err := g.Apply(h.env, req); err != nil {
		t.Fatal(err)
	}
	wiredAgain, _ := os.ReadFile(cfgPath)
	if strings.Count(string(wiredAgain), ghosttyBeginMarker) != 1 {
		t.Fatalf("managed block duplicated:\n%s", string(wiredAgain))
	}

	// Revert removes theme file and managed block, keeping original config.
	if err := g.Revert(h.env, RevertContext{}); err != nil {
		t.Fatal(err)
	}
	if pathExists(themePath) {
		t.Fatal("expected ghostty theme to be removed on revert")
	}
	revertedCfg, _ := os.ReadFile(cfgPath)
	if string(revertedCfg) != origCfg {
		t.Fatalf("reverted config = %q, want %q", string(revertedCfg), origCfg)
	}

	// 3. Symlinked config is never clobbered.
	dotTarget := filepath.Join(t.TempDir(), "ghostty-dot-config")
	if err := os.WriteFile(dotTarget, []byte("font-size = 16\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(cfgPath)
	if err := os.Symlink(dotTarget, cfgPath); err != nil {
		t.Fatal(err)
	}
	res, err = g.Apply(h.env, req)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(res.Warning), "symlink") {
		t.Fatalf("expected symlink warning, got %q", res.Warning)
	}
	stillOrig, _ := os.ReadFile(dotTarget)
	if string(stillOrig) != "font-size = 16\n" {
		t.Fatalf("symlink target was modified: %q", string(stillOrig))
	}
	if !isSymlink(cfgPath) {
		t.Fatal("config symlink was replaced")
	}
}

func TestOtherTerminals(t *testing.T) {
	h := newTestHarness(t)
	req := h.req(palette.ModeDark)

	// iTerm2
	it := iterm2Adapter{}
	res, err := it.Apply(h.env, req)
	if err != nil || !res.Applied {
		t.Fatalf("iterm2 apply failed: %+v err=%v", res, err)
	}
	raw, err := os.ReadFile(it.targetPath(h.env))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Profiles []map[string]any `json:"Profiles"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Profiles) != 1 {
		t.Fatalf("invalid iTerm2 JSON: err=%v raw=%s", err, raw)
	}
	if doc.Profiles[0]["Guid"] != "omarchy-themes-for-mac-dynamic-profile" {
		t.Fatalf("unexpected GUID: %v", doc.Profiles[0]["Guid"])
	}
	bgDict, ok := doc.Profiles[0]["Background Color"].(map[string]any)
	if !ok || bgDict["Color Space"] != "sRGB" {
		t.Fatalf("unexpected Background Color dict: %#v", doc.Profiles[0]["Background Color"])
	}
	if err := it.Revert(h.env, RevertContext{}); err != nil || pathExists(it.targetPath(h.env)) {
		t.Fatalf("iterm2 revert failed: err=%v", err)
	}

	// Alacritty
	al := alacrittyAdapter{}
	if res, err := al.Apply(h.env, req); err != nil || !res.Applied {
		t.Fatalf("alacritty apply failed: %+v err=%v", res, err)
	}
	alData, err := os.ReadFile(al.targetPath(h.env))
	if err != nil {
		t.Fatal(err)
	}
	var parsedAl map[string]any
	if _, err := toml.Decode(string(alData), &parsedAl); err != nil {
		t.Fatalf("invalid alacritty TOML: %v\n%s", err, alData)
	}
	if err := al.Revert(h.env, RevertContext{}); err != nil || pathExists(al.targetPath(h.env)) {
		t.Fatalf("alacritty revert failed: err=%v", err)
	}

	// Kitty
	kt := kittyAdapter{}
	h.cmds = nil
	if res, err := kt.Apply(h.env, req); err != nil || !res.Applied {
		t.Fatalf("kitty apply failed: %+v err=%v", res, err)
	}
	ktData, _ := os.ReadFile(kt.targetPath(h.env))
	if !strings.Contains(string(ktData), "color0 ") || !strings.Contains(string(ktData), "color15 ") {
		t.Fatalf("kitty conf missing ANSI colors:\n%s", ktData)
	}
	if len(h.cmds) != 1 || h.cmds[0].name != "pkill" || !reflect.DeepEqual(h.cmds[0].args, []string{"-USR1", "kitty"}) {
		t.Fatalf("expected pkill -USR1 kitty, got %+v", h.cmds)
	}
	h.cmds = nil
	if err := kt.Revert(h.env, RevertContext{}); err != nil || pathExists(kt.targetPath(h.env)) {
		t.Fatalf("kitty revert failed: err=%v", err)
	}
	if len(h.cmds) != 1 || h.cmds[0].name != "pkill" {
		t.Fatalf("expected kitty reload on revert, got %+v", h.cmds)
	}

	// WezTerm
	wz := weztermAdapter{}
	if res, err := wz.Apply(h.env, req); err != nil || !res.Applied {
		t.Fatalf("wezterm apply failed: %+v err=%v", res, err)
	}
	wzData, err := os.ReadFile(wz.targetPath(h.env))
	if err != nil {
		t.Fatal(err)
	}
	var parsedWz map[string]any
	if _, err := toml.Decode(string(wzData), &parsedWz); err != nil {
		t.Fatalf("invalid wezterm TOML: %v\n%s", err, wzData)
	}
	if err := wz.Revert(h.env, RevertContext{}); err != nil || pathExists(wz.targetPath(h.env)) {
		t.Fatalf("wezterm revert failed: err=%v", err)
	}
}

func TestJSONCUpdater(t *testing.T) {
	t.Run("update existing preserves comments and nested keys", func(t *testing.T) {
		src := []byte(`{
  // Line comment about font
  "editor.fontSize": 14,
  /* Block comment
     spanning lines */
  "nested": {
    "workbench.colorTheme": "DO NOT TOUCH",
  },
  "workbench.colorTheme": "Tokyo Night Storm", // inline comment
  "terminal.integrated.fontFamily": "JetBrains Mono",
}
`)
		out, prev, hadKey, err := updateJSONCStringProperty(src, "workbench.colorTheme", "Omarchy Themes for Mac")
		if err != nil {
			t.Fatal(err)
		}
		if !hadKey || prev != "Tokyo Night Storm" {
			t.Fatalf("got hadKey=%v prev=%q", hadKey, prev)
		}
		s := string(out)
		for _, must := range []string{
			"// Line comment about font",
			"/* Block comment\n     spanning lines */",
			`"workbench.colorTheme": "DO NOT TOUCH"`,
			`"workbench.colorTheme": "Omarchy Themes for Mac", // inline comment`,
			`"terminal.integrated.fontFamily": "JetBrains Mono",`,
		} {
			if !strings.Contains(s, must) {
				t.Errorf("missing %q in output:\n%s", must, s)
			}
		}
	})

	t.Run("insert missing key without trailing comma preserves inline comment", func(t *testing.T) {
		src := []byte("{\n  // comment\n  \"editor.tabSize\": 2 // inline\n}\n")
		out, prev, hadKey, err := updateJSONCStringProperty(src, "workbench.colorTheme", "Omarchy Themes for Mac")
		if err != nil {
			t.Fatal(err)
		}
		if hadKey || prev != "" {
			t.Fatalf("unexpected hadKey=%v prev=%q", hadKey, prev)
		}
		want := "{\n  // comment\n  \"editor.tabSize\": 2, // inline\n  \"workbench.colorTheme\": \"Omarchy Themes for Mac\"\n}\n"
		if string(out) != want {
			t.Fatalf("got:\n%s\nwant:\n%s", out, want)
		}

		// Now remove it again — should restore exact original comma-less shape.
		reverted, removed, err := removeJSONCProperty(out, "workbench.colorTheme")
		if err != nil || !removed {
			t.Fatalf("remove failed: removed=%v err=%v", removed, err)
		}
		if string(reverted) != string(src) {
			t.Fatalf("reverted:\n%s\nwant:\n%s", reverted, src)
		}
	})

	t.Run("insert into empty input", func(t *testing.T) {
		out, _, hadKey, err := updateJSONCStringProperty(nil, "workbench.colorTheme", "Omarchy Themes for Mac")
		if err != nil || hadKey {
			t.Fatalf("unexpected err=%v hadKey=%v", err, hadKey)
		}
		var m map[string]string
		if err := json.Unmarshal(out, &m); err != nil || m["workbench.colorTheme"] != "Omarchy Themes for Mac" {
			t.Fatalf("invalid output: err=%v out=%s", err, out)
		}
	})
}

func TestVSCodeAndCursorAdapters(t *testing.T) {
	for _, tc := range []struct {
		name string
		ad   vscodeFamilyAdapter
	}{
		{"vscode", vscodeAdapter().(vscodeFamilyAdapter)},
		{"cursor", cursorAdapter().(vscodeFamilyAdapter)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newTestHarness(t)
			settingsPath := tc.ad.settingsPath(h.env)
			if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
				t.Fatal(err)
			}
			origSettings := "{\n  // my theme\n  \"workbench.colorTheme\": \"Nord\"\n}\n"
			if err := os.WriteFile(settingsPath, []byte(origSettings), 0o644); err != nil {
				t.Fatal(err)
			}

			req := h.req(palette.ModeDark)
			res, err := tc.ad.Apply(h.env, req)
			if err != nil || !res.Applied {
				t.Fatalf("apply failed: %+v err=%v", res, err)
			}

			// Verify backup saved before changing.
			if got := h.backups[tc.ad.spec.id+".prevTheme"]; got != "Nord" {
				t.Fatalf("expected backup Nord, got %q", got)
			}

			// Re-apply with light theme; backup MUST stay "Nord".
			if _, err := tc.ad.Apply(h.env, h.req(palette.ModeLight)); err != nil {
				t.Fatal(err)
			}
			if got := h.backups[tc.ad.spec.id+".prevTheme"]; got != "Nord" {
				t.Fatalf("backup was overwritten: %q", got)
			}

			// Verify package.json and theme JSON are valid.
			pkgBytes, err := os.ReadFile(filepath.Join(tc.ad.extDir(h.env), "package.json"))
			if err != nil {
				t.Fatal(err)
			}
			var pkg map[string]any
			if err := json.Unmarshal(pkgBytes, &pkg); err != nil {
				t.Fatalf("invalid package.json: %v", err)
			}
			themeBytes, err := os.ReadFile(filepath.Join(tc.ad.extDir(h.env), "themes", "omarchy-themes-for-mac-color-theme.json"))
			if err != nil {
				t.Fatal(err)
			}
			var theme map[string]any
			if err := json.Unmarshal(themeBytes, &theme); err != nil {
				t.Fatalf("invalid color theme json: %v", err)
			}

			// Verify comment preserved and theme updated.
			updated, _ := os.ReadFile(settingsPath)
			if !strings.Contains(string(updated), "// my theme") || !strings.Contains(string(updated), `"workbench.colorTheme": "Omarchy Themes for Mac"`) {
				t.Fatalf("unexpected updated settings:\n%s", updated)
			}

			// Revert restores "Nord" and removes extension dir.
			if err := tc.ad.Revert(h.env, RevertContext{
				GetBackup: req.GetBackup,
			}); err != nil {
				t.Fatal(err)
			}
			reverted, _ := os.ReadFile(settingsPath)
			if string(reverted) != origSettings {
				t.Fatalf("reverted settings:\n%s\nwant:\n%s", reverted, origSettings)
			}
			if pathExists(tc.ad.extDir(h.env)) {
				t.Fatal("expected extension dir removed on revert")
			}

			// Symlinked settings.json must not be modified on Apply or Revert.
			dotSettings := filepath.Join(t.TempDir(), "settings.json")
			dotContent := "{\n  \"workbench.colorTheme\": \"Dracula\"\n}\n"
			if err := os.WriteFile(dotSettings, []byte(dotContent), 0o644); err != nil {
				t.Fatal(err)
			}
			_ = os.Remove(settingsPath)
			if err := os.Symlink(dotSettings, settingsPath); err != nil {
				t.Fatal(err)
			}
			res, err = tc.ad.Apply(h.env, req)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(strings.ToLower(res.Warning), "symlink") {
				t.Fatalf("expected symlink warning, got %q", res.Warning)
			}
			afterDot, _ := os.ReadFile(dotSettings)
			if string(afterDot) != dotContent {
				t.Fatalf("symlinked settings modified: %s", afterDot)
			}
			if err := tc.ad.Revert(h.env, RevertContext{GetBackup: req.GetBackup}); err != nil {
				t.Fatal(err)
			}
			afterDot, _ = os.ReadFile(dotSettings)
			if string(afterDot) != dotContent || !isSymlink(settingsPath) {
				t.Fatalf("symlinked settings modified on revert")
			}
		})
	}
}

func TestZedAndNeovimAdapters(t *testing.T) {
	h := newTestHarness(t)
	req := h.req(palette.ModeDark)

	// Zed
	z := zedAdapter{}
	res, err := z.Apply(h.env, req)
	if err != nil || !res.Applied {
		t.Fatalf("zed apply failed: %+v err=%v", res, err)
	}
	zData, err := os.ReadFile(z.targetPath(h.env))
	if err != nil {
		t.Fatal(err)
	}
	var zDoc map[string]any
	if err := json.Unmarshal(zData, &zDoc); err != nil {
		t.Fatalf("invalid zed JSON: %v", err)
	}
	if zDoc["$schema"] != "https://zed.dev/schema/themes/v0.2.0.json" {
		t.Fatalf("unexpected zed schema: %v", zDoc["$schema"])
	}
	if err := z.Revert(h.env, RevertContext{}); err != nil || pathExists(z.targetPath(h.env)) {
		t.Fatalf("zed revert failed: %v", err)
	}

	// Neovim — must never touch init.lua
	nv := neovimAdapter{}
	initLua := filepath.Join(h.env.HomeDir, ".config", "nvim", "init.lua")
	if err := os.MkdirAll(filepath.Dir(initLua), 0o755); err != nil {
		t.Fatal(err)
	}
	origInit := "-- user init\nvim.opt.number = true\n"
	if err := os.WriteFile(initLua, []byte(origInit), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = nv.Apply(h.env, req)
	if err != nil || !res.Applied {
		t.Fatalf("neovim apply failed: %+v err=%v", res, err)
	}
	luaBytes, err := os.ReadFile(nv.targetPath(h.env))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`vim.o.background = "dark"`, `vim.g.colors_name = "omarchy"`, `vim.g.terminal_color_0 =`, `set_hl(0, "Normal"`} {
		if !strings.Contains(string(luaBytes), want) {
			t.Errorf("neovim lua missing %q:\n%s", want, luaBytes)
		}
	}
	gotInit, _ := os.ReadFile(initLua)
	if string(gotInit) != origInit {
		t.Fatalf("init.lua was modified: %q", gotInit)
	}
	if err := nv.Revert(h.env, RevertContext{}); err != nil || pathExists(nv.targetPath(h.env)) {
		t.Fatalf("neovim revert failed: %v", err)
	}
}

func TestToolsAndHooks(t *testing.T) {
	h := newTestHarness(t)
	req := h.req(palette.ModeDark)

	// btop
	bt := btopAdapter{}
	if res, err := bt.Apply(h.env, req); err != nil || !res.Applied {
		t.Fatalf("btop apply failed: %+v err=%v", res, err)
	}
	btBytes, _ := os.ReadFile(bt.targetPath(h.env))
	if !strings.Contains(string(btBytes), `theme[main_bg]="#1a1b26"`) {
		t.Fatalf("unexpected btop theme:\n%s", btBytes)
	}
	if pathExists(filepath.Join(h.env.HomeDir, ".config", "btop", "btop.conf")) {
		t.Fatal("btop adapter should not touch btop.conf")
	}

	// tmux
	tm := tmuxAdapter{}
	h.cmds = nil
	if res, err := tm.Apply(h.env, req); err != nil || !res.Applied {
		t.Fatalf("tmux apply failed: %+v err=%v", res, err)
	}
	if len(h.cmds) != 1 || h.cmds[0].name != "tmux" || h.cmds[0].args[0] != "source-file" {
		t.Fatalf("expected tmux source-file, got %+v", h.cmds)
	}

	// obsidian without vaultPath
	ob := obsidianAdapter{}
	res, err := ob.Apply(h.env, req)
	if err != nil || res.Applied || res.Warning == "" {
		t.Fatalf("expected warning without vaultPath, got %+v err=%v", res, err)
	}
	// obsidian with vaultPath
	vault := t.TempDir()
	obReq := req
	obReq.Options = map[string]string{"vaultPath": vault}
	res, err = ob.Apply(h.env, obReq)
	if err != nil || !res.Applied {
		t.Fatalf("obsidian apply failed: %+v err=%v", res, err)
	}
	obCSS, _ := os.ReadFile(ob.snippetPath(vault))
	if !strings.Contains(string(obCSS), ".theme-dark") || !strings.Contains(string(obCSS), "--background-primary: #1a1b26;") {
		t.Fatalf("unexpected obsidian css:\n%s", obCSS)
	}
	if err := ob.Revert(h.env, RevertContext{Options: map[string]string{"vaultPath": vault}}); err != nil || pathExists(ob.snippetPath(vault)) {
		t.Fatalf("obsidian revert failed: %v", err)
	}

	// starship
	ss := starshipAdapter{}
	if res, err := ss.Apply(h.env, req); err != nil || !res.Applied {
		t.Fatalf("starship apply failed: %+v err=%v", res, err)
	}
	ssData, _ := os.ReadFile(ss.targetPath(h.env))
	var parsedSS map[string]any
	if _, err := toml.Decode(string(ssData), &parsedSS); err != nil {
		t.Fatalf("invalid starship TOML: %v\n%s", err, ssData)
	}

	// jankyborders
	jb := jankybordersAdapter{}
	h.cmds = nil
	if res, err := jb.Apply(h.env, req); err != nil || !res.Applied {
		t.Fatalf("jankyborders apply failed: %+v err=%v", res, err)
	}
	if len(h.cmds) != 1 || h.cmds[0].name != "borders" || !strings.HasPrefix(h.cmds[0].args[0], "active_color=0xff") {
		t.Fatalf("unexpected borders command: %+v", h.cmds)
	}

	// sketchybar
	sb := sketchybarAdapter{}
	h.cmds = nil
	if res, err := sb.Apply(h.env, req); err != nil || !res.Applied {
		t.Fatalf("sketchybar apply failed: %+v err=%v", res, err)
	}
	sbData, _ := os.ReadFile(sb.targetPath(h.env))
	if !strings.Contains(string(sbData), "OMARCHY_BG_COLOR=0xff1a1b26") {
		t.Fatalf("unexpected sketchybar script:\n%s", sbData)
	}
	if len(h.cmds) != 1 || h.cmds[0].name != "sketchybar" || !reflect.DeepEqual(h.cmds[0].args, []string{"--reload"}) {
		t.Fatalf("expected sketchybar --reload, got %+v", h.cmds)
	}

	// custom-hook
	hk := customHookAdapter{}
	res, err = hk.Apply(h.env, req)
	if err != nil || res.Applied || res.Warning == "" {
		t.Fatalf("expected warning without scriptPath, got %+v err=%v", res, err)
	}
	outFile := filepath.Join(t.TempDir(), "hook-env.txt")
	script := filepath.Join(t.TempDir(), "hook.sh")
	body := fmt.Sprintf("#!/bin/sh\nprintf '%%s|%%s|%%s|%%s' \"$OMARCHY_THEME_SLUG\" \"$OMARCHY_THEME_NAME\" \"$OMARCHY_MODE\" \"$OMARCHY_THEME_DIR\" > %q\n", outFile)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	hkReq := req
	hkReq.Options = map[string]string{"scriptPath": script}
	res, err = hk.Apply(h.env, hkReq)
	if err != nil || !res.Applied {
		t.Fatalf("custom-hook apply failed: %+v err=%v", res, err)
	}
	gotHook, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	wantHook := "tokyo-night|Tokyo Night|dark|/tmp/themes/tokyo-night"
	if string(gotHook) != wantHook {
		t.Fatalf("hook output = %q, want %q", string(gotHook), wantHook)
	}
}

func TestRegistryApplySelectedAndUniversalExports(t *testing.T) {
	h := newTestHarness(t)
	reg := NewRegistry(h.env)
	req := h.req(palette.ModeDark)
	req.ThemeName = "Catppuccin's Mocha"

	enabled := map[string]bool{
		"macos-appearance": true,
		"btop":             true,
	}
	results := reg.ApplySelected(enabled, nil, req)

	seen := map[string]ApplyResult{}
	for _, r := range results {
		seen[r.ID] = r
		if !r.Applied {
			t.Errorf("adapter %s did not apply: %+v", r.ID, r)
		}
	}
	for _, id := range []string{"macos-appearance", "btop", "universal-exports"} {
		if _, ok := seen[id]; !ok {
			t.Errorf("missing result for %s", id)
		}
	}

	palPath, shPath, curPath := universalExportPaths(h.env)
	for _, p := range []string{palPath, shPath, curPath} {
		if !pathExists(p) {
			t.Errorf("expected universal export file %s", p)
		}
	}
	shBytes, _ := os.ReadFile(shPath)
	if !strings.Contains(string(shBytes), "FZF_DEFAULT_OPTS=") || !strings.Contains(string(shBytes), `Catppuccin'\''s Mocha`) {
		t.Fatalf("unexpected colors.sh:\n%s", shBytes)
	}

	// RevertAll reverts enabled adapters and removes universal export files.
	if errs := reg.RevertAll(enabled, nil, RevertContext{Original: state.OriginalMacState{DarkMode: false}}); len(errs) != 0 {
		t.Fatalf("unexpected revert errors: %v", errs)
	}
	if h.mac.darkMode {
		t.Fatal("expected dark mode reverted")
	}
	for _, p := range []string{palPath, shPath, curPath, (btopAdapter{}).targetPath(h.env)} {
		if pathExists(p) {
			t.Errorf("expected %s removed after RevertAll", p)
		}
	}
}
