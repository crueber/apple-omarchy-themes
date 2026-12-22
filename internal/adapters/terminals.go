package adapters

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"git.packden.us/crueber/apple-omarchy-themes/internal/palette"
)

const (
	ghosttyBeginMarker = "# BEGIN omarchy-themes-for-mac"
	ghosttyEndMarker   = "# END omarchy-themes-for-mac"
)

// --- Ghostty ---

type ghosttyAdapter struct{}

func (ghosttyAdapter) themePath(env *Env) string {
	return filepath.Join(env.HomeDir, ".config", "ghostty", "themes", "omarchy-themes-for-mac")
}

func (ghosttyAdapter) configPath(env *Env) string {
	return filepath.Join(env.HomeDir, ".config", "ghostty", "config")
}

func (ghosttyAdapter) Info(env *Env) AdapterInfo {
	target := ghosttyAdapter{}.themePath(env)
	installed := hasApp(env, "Ghostty.app") || pathExists(filepath.Join(env.HomeDir, ".config", "ghostty"))
	notes := "Live reload signal (pkill -USR2 ghostty) is opt-in because Ghostty hard reload can reset active tmux/SSH DECSET modes."
	if isSymlink(ghosttyAdapter{}.configPath(env)) {
		notes = "Detected symlinked ~/.config/ghostty/config; auto-wiring will leave it untouched. " + notes
	}
	return AdapterInfo{
		ID:             "ghostty",
		Name:           "Ghostty",
		Category:       CategoryTerminals,
		Description:    "Generates a Ghostty theme file with full ANSI 16, cursor, and selection colors.",
		Installed:      installed,
		LiveReload:     false,
		DefaultEnabled: false,
		SetupHint:      "theme = omarchy-themes-for-mac",
		TargetPath:     shortHome(env, target),
		Notes:          notes,
	}
}

func (ghosttyAdapter) Apply(env *Env, req ApplyRequest) (ApplyResult, error) {
	themePath := ghosttyAdapter{}.themePath(env)
	cfgPath := ghosttyAdapter{}.configPath(env)
	res := ApplyResult{
		ID:          "ghostty",
		WrittenPath: shortHome(env, themePath),
	}

	p := req.Palette
	ansi := p.ANSI16()
	cursor := firstNonEmpty(p.Cursor, p.Foreground)
	selFG := firstNonEmpty(p.SelectionForeground, p.BrightForeground, p.Foreground)

	var b strings.Builder
	fmt.Fprintf(&b, "background = %s\n", p.Background)
	fmt.Fprintf(&b, "foreground = %s\n", p.Foreground)
	fmt.Fprintf(&b, "cursor-color = %s\n", cursor)
	fmt.Fprintf(&b, "cursor-text = %s\n", p.Background)
	fmt.Fprintf(&b, "selection-background = %s\n", p.Selection)
	fmt.Fprintf(&b, "selection-foreground = %s\n", selFG)
	for i, c := range ansi {
		fmt.Fprintf(&b, "palette = %d=%s\n", i, c)
	}

	written, warn, err := safeWriteFile(env, themePath, []byte(b.String()), 0o644)
	if err != nil {
		return res, err
	}
	var warnings []string
	if warn != "" {
		warnings = append(warnings, warn)
	}
	res.Applied = written

	if req.Options["autoWireConfig"] == "true" {
		if w, err := upsertGhosttyManagedBlock(env, cfgPath); err != nil {
			warnings = append(warnings, fmt.Sprintf("Failed to update Ghostty config: %v", err))
		} else if w != "" {
			warnings = append(warnings, w)
		}
	}

	if req.Options["liveReloadSignal"] == "true" && res.Applied {
		runCmdIgnoreError(env, "pkill", "-USR2", "ghostty")
	}

	res.Warning = strings.Join(warnings, "; ")
	return res, nil
}

func (ghosttyAdapter) Revert(env *Env, ctx RevertContext) error {
	if _, err := removeIfNotSymlink(ghosttyAdapter{}.themePath(env)); err != nil {
		return err
	}
	cfgPath := ghosttyAdapter{}.configPath(env)
	if isSymlink(cfgPath) || !pathExists(cfgPath) {
		return nil
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return err
	}
	updated, changed := removeManagedBlock(string(data), ghosttyBeginMarker, ghosttyEndMarker)
	if !changed {
		return nil
	}
	return atomicWriteFile(cfgPath, []byte(updated), 0o644)
}

func upsertGhosttyManagedBlock(env *Env, cfgPath string) (string, error) {
	if isSymlink(cfgPath) {
		return fmt.Sprintf("Skipped symlinked file %s", shortHome(env, cfgPath)), nil
	}

	var existing string
	if pathExists(cfgPath) {
		raw, err := os.ReadFile(cfgPath)
		if err != nil {
			return "", err
		}
		existing = string(raw)

		bakPath := cfgPath + ".omarchy-bak"
		if !pathExists(bakPath) && !isSymlink(bakPath) {
			if err := atomicWriteFile(bakPath, raw, 0o644); err != nil {
				return "", fmt.Errorf("create backup: %w", err)
			}
		}
	}

	block := ghosttyBeginMarker + "\ntheme = omarchy-themes-for-mac\n" + ghosttyEndMarker + "\n"
	updated := replaceOrAppendManagedBlock(existing, ghosttyBeginMarker, ghosttyEndMarker, block)
	if err := atomicWriteFile(cfgPath, []byte(updated), 0o644); err != nil {
		return "", err
	}
	return "", nil
}

func replaceOrAppendManagedBlock(content, beginMarker, endMarker, block string) string {
	if beginIdx := strings.Index(content, beginMarker); beginIdx >= 0 {
		afterBegin := content[beginIdx:]
		if endRel := strings.Index(afterBegin, endMarker); endRel >= 0 {
			endIdx := beginIdx + endRel + len(endMarker)
			if endIdx < len(content) && content[endIdx] == '\n' {
				endIdx++
			}
			return content[:beginIdx] + block + content[endIdx:]
		}
	}
	if content == "" {
		return block
	}
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	if !strings.HasSuffix(content, "\n\n") {
		content += "\n"
	}
	return content + block
}

func removeManagedBlock(content, beginMarker, endMarker string) (string, bool) {
	beginIdx := strings.Index(content, beginMarker)
	if beginIdx < 0 {
		return content, false
	}
	afterBegin := content[beginIdx:]
	endRel := strings.Index(afterBegin, endMarker)
	if endRel < 0 {
		return content, false
	}
	endIdx := beginIdx + endRel + len(endMarker)
	if endIdx < len(content) && content[endIdx] == '\n' {
		endIdx++
	}
	// Remove a single extra blank line left right before the removed block.
	trimStart := beginIdx
	if trimStart >= 2 && content[trimStart-2:trimStart] == "\n\n" {
		trimStart--
	}
	return content[:trimStart] + content[endIdx:], true
}

// --- iTerm2 ---

type iterm2Adapter struct{}

func (iterm2Adapter) targetPath(env *Env) string {
	return filepath.Join(env.HomeDir, "Library", "Application Support", "iTerm2", "DynamicProfiles", "omarchy-themes-for-mac.json")
}

func (iterm2Adapter) Info(env *Env) AdapterInfo {
	target := iterm2Adapter{}.targetPath(env)
	installed := hasApp(env, "iTerm.app") || pathExists(filepath.Join(env.HomeDir, "Library", "Application Support", "iTerm2"))
	return AdapterInfo{
		ID:             "iterm2",
		Name:           "iTerm2",
		Category:       CategoryTerminals,
		Description:    "Writes an iTerm2 Dynamic Profile with accurate sRGB color components.",
		Installed:      installed,
		LiveReload:     true,
		DefaultEnabled: false,
		SetupHint:      `Select the "Omarchy Themes for Mac" profile in iTerm2 Settings -> Profiles`,
		TargetPath:     shortHome(env, target),
	}
}

func itermColorDict(hex string) map[string]any {
	r, g, b := palette.HexToRGBFloat(hex)
	return map[string]any{
		"Color Space":     "sRGB",
		"Red Component":   r,
		"Green Component": g,
		"Blue Component":  b,
	}
}

func (iterm2Adapter) Apply(env *Env, req ApplyRequest) (ApplyResult, error) {
	target := iterm2Adapter{}.targetPath(env)
	res := ApplyResult{
		ID:          "iterm2",
		WrittenPath: shortHome(env, target),
	}

	p := req.Palette
	ansi := p.ANSI16()
	cursor := firstNonEmpty(p.Cursor, p.Foreground)
	selFG := firstNonEmpty(p.SelectionForeground, p.BrightForeground, p.Foreground)

	profile := map[string]any{
		"Name":                "Omarchy Themes for Mac",
		"Guid":                "omarchy-themes-for-mac-dynamic-profile",
		"Background Color":    itermColorDict(p.Background),
		"Foreground Color":    itermColorDict(p.Foreground),
		"Bold Color":          itermColorDict(p.BrightForeground),
		"Cursor Color":        itermColorDict(cursor),
		"Cursor Text Color":   itermColorDict(p.Background),
		"Selection Color":     itermColorDict(p.Selection),
		"Selected Text Color": itermColorDict(selFG),
		"Link Color":          itermColorDict(p.Accent),
		"Badge Color":         itermColorDict(p.Accent),
		"Cursor Guide Color":  itermColorDict(p.LighterBackground),
		"Use Bold Color":      true,
		"Minimum Contrast":    0.0,
	}
	for i, c := range ansi {
		profile[fmt.Sprintf("Ansi %d Color", i)] = itermColorDict(c)
	}

	doc := map[string]any{
		"Profiles": []map[string]any{profile},
	}
	data, err := marshalPrettyJSON(doc)
	if err != nil {
		return res, err
	}
	written, warn, err := safeWriteFile(env, target, data, 0o644)
	res.Applied = written
	res.Warning = warn
	return res, err
}

func (iterm2Adapter) Revert(env *Env, ctx RevertContext) error {
	_, err := removeIfNotSymlink(iterm2Adapter{}.targetPath(env))
	return err
}

// --- Alacritty ---

type alacrittyAdapter struct{}

func (alacrittyAdapter) targetPath(env *Env) string {
	return filepath.Join(env.HomeDir, ".config", "alacritty", "themes", "omarchy-themes-for-mac.toml")
}

func (alacrittyAdapter) Info(env *Env) AdapterInfo {
	target := alacrittyAdapter{}.targetPath(env)
	installed := hasApp(env, "Alacritty.app") || pathExists(filepath.Join(env.HomeDir, ".config", "alacritty"))
	return AdapterInfo{
		ID:             "alacritty",
		Name:           "Alacritty",
		Category:       CategoryTerminals,
		Description:    "Generates an Alacritty TOML color theme.",
		Installed:      installed,
		LiveReload:     true,
		DefaultEnabled: false,
		SetupHint:      `import = ["~/.config/alacritty/themes/omarchy-themes-for-mac.toml"]`,
		TargetPath:     shortHome(env, target),
	}
}

func (alacrittyAdapter) Apply(env *Env, req ApplyRequest) (ApplyResult, error) {
	target := alacrittyAdapter{}.targetPath(env)
	res := ApplyResult{
		ID:          "alacritty",
		WrittenPath: shortHome(env, target),
	}

	p := req.Palette
	ansi := p.ANSI16()
	cursor := firstNonEmpty(p.Cursor, p.Foreground)
	selFG := firstNonEmpty(p.SelectionForeground, p.BrightForeground, p.Foreground)

	var b strings.Builder
	b.WriteString("[colors.primary]\n")
	fmt.Fprintf(&b, "background = %q\n", p.Background)
	fmt.Fprintf(&b, "foreground = %q\n", p.Foreground)
	fmt.Fprintf(&b, "dim_foreground = %q\n", p.DarkForeground)
	fmt.Fprintf(&b, "bright_foreground = %q\n\n", p.BrightForeground)

	b.WriteString("[colors.cursor]\n")
	fmt.Fprintf(&b, "text = %q\n", p.Background)
	fmt.Fprintf(&b, "cursor = %q\n\n", cursor)

	b.WriteString("[colors.selection]\n")
	fmt.Fprintf(&b, "text = %q\n", selFG)
	fmt.Fprintf(&b, "background = %q\n\n", p.Selection)

	b.WriteString("[colors.normal]\n")
	fmt.Fprintf(&b, "black = %q\n", ansi[0])
	fmt.Fprintf(&b, "red = %q\n", ansi[1])
	fmt.Fprintf(&b, "green = %q\n", ansi[2])
	fmt.Fprintf(&b, "yellow = %q\n", ansi[3])
	fmt.Fprintf(&b, "blue = %q\n", ansi[4])
	fmt.Fprintf(&b, "magenta = %q\n", ansi[5])
	fmt.Fprintf(&b, "cyan = %q\n", ansi[6])
	fmt.Fprintf(&b, "white = %q\n\n", ansi[7])

	b.WriteString("[colors.bright]\n")
	fmt.Fprintf(&b, "black = %q\n", ansi[8])
	fmt.Fprintf(&b, "red = %q\n", ansi[9])
	fmt.Fprintf(&b, "green = %q\n", ansi[10])
	fmt.Fprintf(&b, "yellow = %q\n", ansi[11])
	fmt.Fprintf(&b, "blue = %q\n", ansi[12])
	fmt.Fprintf(&b, "magenta = %q\n", ansi[13])
	fmt.Fprintf(&b, "cyan = %q\n", ansi[14])
	fmt.Fprintf(&b, "white = %q\n", ansi[15])

	written, warn, err := safeWriteFile(env, target, []byte(b.String()), 0o644)
	res.Applied = written
	res.Warning = warn
	return res, err
}

func (alacrittyAdapter) Revert(env *Env, ctx RevertContext) error {
	_, err := removeIfNotSymlink(alacrittyAdapter{}.targetPath(env))
	return err
}

// --- Kitty ---

type kittyAdapter struct{}

func (kittyAdapter) targetPath(env *Env) string {
	return filepath.Join(env.HomeDir, ".config", "kitty", "omarchy-themes-for-mac.conf")
}

func (kittyAdapter) Info(env *Env) AdapterInfo {
	target := kittyAdapter{}.targetPath(env)
	installed := hasApp(env, "kitty.app") || pathExists(filepath.Join(env.HomeDir, ".config", "kitty"))
	return AdapterInfo{
		ID:             "kitty",
		Name:           "Kitty",
		Category:       CategoryTerminals,
		Description:    "Generates a Kitty color configuration and live-reloads running instances via USR1.",
		Installed:      installed,
		LiveReload:     true,
		DefaultEnabled: false,
		SetupHint:      "include omarchy-themes-for-mac.conf",
		TargetPath:     shortHome(env, target),
	}
}

func (kittyAdapter) Apply(env *Env, req ApplyRequest) (ApplyResult, error) {
	target := kittyAdapter{}.targetPath(env)
	res := ApplyResult{
		ID:          "kitty",
		WrittenPath: shortHome(env, target),
	}

	p := req.Palette
	ansi := p.ANSI16()
	cursor := firstNonEmpty(p.Cursor, p.Foreground)
	selFG := firstNonEmpty(p.SelectionForeground, p.BrightForeground, p.Foreground)
	activeBorder := firstNonEmpty(p.ActiveBorder, p.Accent)
	inactiveBorder := firstNonEmpty(p.InactiveBorder, p.Muted)

	var b strings.Builder
	fmt.Fprintf(&b, "foreground %s\n", p.Foreground)
	fmt.Fprintf(&b, "background %s\n", p.Background)
	fmt.Fprintf(&b, "cursor %s\n", cursor)
	fmt.Fprintf(&b, "cursor_text_color %s\n", p.Background)
	fmt.Fprintf(&b, "selection_foreground %s\n", selFG)
	fmt.Fprintf(&b, "selection_background %s\n", p.Selection)
	fmt.Fprintf(&b, "url_color %s\n", p.Accent)
	fmt.Fprintf(&b, "active_border_color %s\n", activeBorder)
	fmt.Fprintf(&b, "inactive_border_color %s\n", inactiveBorder)
	fmt.Fprintf(&b, "active_tab_foreground %s\n", p.Background)
	fmt.Fprintf(&b, "active_tab_background %s\n", p.Accent)
	fmt.Fprintf(&b, "inactive_tab_foreground %s\n", p.DarkForeground)
	fmt.Fprintf(&b, "inactive_tab_background %s\n", p.DarkBackground)
	for i, c := range ansi {
		fmt.Fprintf(&b, "color%d %s\n", i, c)
	}

	written, warn, err := safeWriteFile(env, target, []byte(b.String()), 0o644)
	res.Applied = written
	res.Warning = warn
	if err != nil {
		return res, err
	}
	if written {
		runCmdIgnoreError(env, "pkill", "-USR1", "kitty")
	}
	return res, nil
}

func (kittyAdapter) Revert(env *Env, ctx RevertContext) error {
	if _, err := removeIfNotSymlink(kittyAdapter{}.targetPath(env)); err != nil {
		return err
	}
	runCmdIgnoreError(env, "pkill", "-USR1", "kitty")
	return nil
}

// --- WezTerm ---

type weztermAdapter struct{}

func (weztermAdapter) targetPath(env *Env) string {
	return filepath.Join(env.HomeDir, ".config", "wezterm", "colors", "omarchy-themes-for-mac.toml")
}

func (weztermAdapter) Info(env *Env) AdapterInfo {
	target := weztermAdapter{}.targetPath(env)
	installed := hasApp(env, "WezTerm.app") || pathExists(filepath.Join(env.HomeDir, ".config", "wezterm"))
	return AdapterInfo{
		ID:             "wezterm",
		Name:           "WezTerm",
		Category:       CategoryTerminals,
		Description:    "Generates a WezTerm TOML color scheme.",
		Installed:      installed,
		LiveReload:     true,
		DefaultEnabled: false,
		SetupHint:      `config.color_scheme = "omarchy-themes-for-mac"`,
		TargetPath:     shortHome(env, target),
	}
}

func (weztermAdapter) Apply(env *Env, req ApplyRequest) (ApplyResult, error) {
	target := weztermAdapter{}.targetPath(env)
	res := ApplyResult{
		ID:          "wezterm",
		WrittenPath: shortHome(env, target),
	}

	p := req.Palette
	ansi := p.ANSI16()
	cursor := firstNonEmpty(p.Cursor, p.Foreground)
	selFG := firstNonEmpty(p.SelectionForeground, p.BrightForeground, p.Foreground)

	var b strings.Builder
	b.WriteString("[colors]\n")
	fmt.Fprintf(&b, "foreground = %q\n", p.Foreground)
	fmt.Fprintf(&b, "background = %q\n", p.Background)
	fmt.Fprintf(&b, "cursor_bg = %q\n", cursor)
	fmt.Fprintf(&b, "cursor_border = %q\n", cursor)
	fmt.Fprintf(&b, "cursor_fg = %q\n", p.Background)
	fmt.Fprintf(&b, "selection_bg = %q\n", p.Selection)
	fmt.Fprintf(&b, "selection_fg = %q\n", selFG)
	fmt.Fprintf(&b, "scrollbar_thumb = %q\n", p.LighterBackground)
	fmt.Fprintf(&b, "split = %q\n", p.Muted)
	fmt.Fprintf(&b, "ansi = [%q, %q, %q, %q, %q, %q, %q, %q]\n",
		ansi[0], ansi[1], ansi[2], ansi[3], ansi[4], ansi[5], ansi[6], ansi[7])
	fmt.Fprintf(&b, "brights = [%q, %q, %q, %q, %q, %q, %q, %q]\n",
		ansi[8], ansi[9], ansi[10], ansi[11], ansi[12], ansi[13], ansi[14], ansi[15])

	written, warn, err := safeWriteFile(env, target, []byte(b.String()), 0o644)
	res.Applied = written
	res.Warning = warn
	return res, err
}

func (weztermAdapter) Revert(env *Env, ctx RevertContext) error {
	_, err := removeIfNotSymlink(weztermAdapter{}.targetPath(env))
	return err
}
