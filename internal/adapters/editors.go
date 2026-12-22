package adapters

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"git.packden.us/crueber/apple-omarchy-themes/internal/palette"
)

const vsCodeThemeLabel = "Omarchy Themes for Mac"

type vscodeFamilySpec struct {
	id          string
	name        string
	appName     string
	extSubdir   string
	settingsRel string
	setupHint   string
	description string
}

type vscodeFamilyAdapter struct {
	spec vscodeFamilySpec
}

func vscodeAdapter() Adapter {
	return vscodeFamilyAdapter{spec: vscodeFamilySpec{
		id:          "vscode",
		name:        "VS Code",
		appName:     "Visual Studio Code.app",
		extSubdir:   filepath.Join(".vscode", "extensions", "omarchy-themes-for-mac-theme"),
		settingsRel: filepath.Join("Library", "Application Support", "Code", "User", "settings.json"),
		setupHint:   `"workbench.colorTheme": "Omarchy Themes for Mac"`,
		description: "Installs a local VS Code color theme extension and updates settings.json preserving comments.",
	}}
}

func cursorAdapter() Adapter {
	return vscodeFamilyAdapter{spec: vscodeFamilySpec{
		id:          "cursor",
		name:        "Cursor",
		appName:     "Cursor.app",
		extSubdir:   filepath.Join(".cursor", "extensions", "omarchy-themes-for-mac-theme"),
		settingsRel: filepath.Join("Library", "Application Support", "Cursor", "User", "settings.json"),
		setupHint:   `"workbench.colorTheme": "Omarchy Themes for Mac"`,
		description: "Installs a local Cursor color theme extension and updates settings.json preserving comments.",
	}}
}

func (a vscodeFamilyAdapter) extDir(env *Env) string {
	return filepath.Join(env.HomeDir, a.spec.extSubdir)
}

func (a vscodeFamilyAdapter) settingsPath(env *Env) string {
	return filepath.Join(env.HomeDir, a.spec.settingsRel)
}

func (a vscodeFamilyAdapter) Info(env *Env) AdapterInfo {
	settings := a.settingsPath(env)
	notes := ""
	if isSymlink(settings) {
		notes = fmt.Sprintf("Detected symlinked %s; settings.json will be left untouched.", shortHome(env, settings))
	}
	return AdapterInfo{
		ID:             a.spec.id,
		Name:           a.spec.name,
		Category:       CategoryEditors,
		Description:    a.spec.description,
		Installed:      hasApp(env, a.spec.appName),
		LiveReload:     true,
		DefaultEnabled: false,
		SetupHint:      a.spec.setupHint,
		TargetPath:     shortHome(env, a.extDir(env)),
		Notes:          notes,
	}
}

func (a vscodeFamilyAdapter) Apply(env *Env, req ApplyRequest) (ApplyResult, error) {
	extDir := a.extDir(env)
	settingsPath := a.settingsPath(env)
	res := ApplyResult{
		ID:          a.spec.id,
		WrittenPath: shortHome(env, extDir),
	}

	if isSymlink(extDir) {
		res.Warning = fmt.Sprintf("Skipped symlinked extension directory %s", shortHome(env, extDir))
		return res, nil
	}

	uiTheme := "vs-dark"
	if req.Palette.Mode == palette.ModeLight {
		uiTheme = "vs"
	}

	pkgDoc := map[string]any{
		"name":        "omarchy-themes-for-mac-theme",
		"displayName": "Omarchy Themes for Mac Theme",
		"description": "Generated color theme synced from Omarchy Themes for Mac.",
		"publisher":   "omarchy-themes-for-mac",
		"version":     "1.0.0",
		"engines": map[string]string{
			"vscode": "^1.70.0",
		},
		"categories": []string{"Themes"},
		"contributes": map[string]any{
			"themes": []map[string]string{
				{
					"label":   vsCodeThemeLabel,
					"uiTheme": uiTheme,
					"path":    "./themes/omarchy-themes-for-mac-color-theme.json",
				},
			},
		},
	}
	pkgJSON, err := marshalPrettyJSON(pkgDoc)
	if err != nil {
		return res, err
	}

	themeJSON, err := buildVSCodeThemeJSON(req.Palette)
	if err != nil {
		return res, err
	}

	var warnings []string
	pkgPath := filepath.Join(extDir, "package.json")
	w1, warn1, err := safeWriteFile(env, pkgPath, pkgJSON, 0o644)
	if err != nil {
		return res, err
	}
	if warn1 != "" {
		warnings = append(warnings, warn1)
	}

	themePath := filepath.Join(extDir, "themes", "omarchy-themes-for-mac-color-theme.json")
	w2, warn2, err := safeWriteFile(env, themePath, themeJSON, 0o644)
	if err != nil {
		return res, err
	}
	if warn2 != "" {
		warnings = append(warnings, warn2)
	}
	res.Applied = w1 || w2

	if isSymlink(settingsPath) {
		warnings = append(warnings, fmt.Sprintf("Skipped symlinked file %s", shortHome(env, settingsPath)))
	} else {
		var src []byte
		if raw, err := os.ReadFile(settingsPath); err == nil {
			src = raw
		} else if !errors.Is(err, os.ErrNotExist) {
			return res, fmt.Errorf("read %s: %w", settingsPath, err)
		}

		updated, prev, hadKey, err := updateJSONCStringProperty(src, "workbench.colorTheme", vsCodeThemeLabel)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("Could not update %s: %v", shortHome(env, settingsPath), err))
		} else {
			backupKey := a.spec.id + ".prevTheme"
			if req.StoreBackup != nil {
				alreadyBackedUp := false
				if req.GetBackup != nil {
					_, alreadyBackedUp = req.GetBackup(backupKey)
				}
				if !alreadyBackedUp {
					saveVal := ""
					if hadKey {
						saveVal = prev
					}
					if err := req.StoreBackup(backupKey, saveVal); err != nil {
						warnings = append(warnings, fmt.Sprintf("Failed to store theme backup: %v", err))
					}
				}
			}
			if err := atomicWriteFile(settingsPath, updated, 0o644); err != nil {
				return res, err
			}
		}
	}

	res.Warning = strings.Join(warnings, "; ")
	return res, nil
}

func (a vscodeFamilyAdapter) Revert(env *Env, ctx RevertContext) error {
	settingsPath := a.settingsPath(env)
	backupKey := a.spec.id + ".prevTheme"

	if !isSymlink(settingsPath) && pathExists(settingsPath) {
		raw, err := os.ReadFile(settingsPath)
		if err != nil {
			return err
		}
		var prev string
		if ctx.GetBackup != nil {
			prev, _ = ctx.GetBackup(backupKey)
		}
		if prev != "" {
			updated, _, _, err := updateJSONCStringProperty(raw, "workbench.colorTheme", prev)
			if err != nil {
				return fmt.Errorf("restore %s: %w", settingsPath, err)
			}
			if err := atomicWriteFile(settingsPath, updated, 0o644); err != nil {
				return err
			}
		} else {
			updated, removed, err := removeJSONCProperty(raw, "workbench.colorTheme")
			if err != nil {
				return fmt.Errorf("remove colorTheme from %s: %w", settingsPath, err)
			}
			if removed {
				if err := atomicWriteFile(settingsPath, updated, 0o644); err != nil {
					return err
				}
			}
		}
	}

	extDir := a.extDir(env)
	if !isSymlink(extDir) && pathExists(extDir) {
		if err := os.RemoveAll(extDir); err != nil {
			return err
		}
	}
	return nil
}

func buildVSCodeThemeJSON(p palette.Palette) ([]byte, error) {
	themeType := "dark"
	if p.Mode == palette.ModeLight {
		themeType = "light"
	}
	ansi := p.ANSI16()
	cursor := firstNonEmpty(p.Cursor, p.Foreground)
	activeBorder := firstNonEmpty(p.ActiveBorder, p.Accent)
	inactiveBorder := firstNonEmpty(p.InactiveBorder, p.LighterBackground)

	colors := map[string]string{
		"focusBorder":                               activeBorder,
		"foreground":                                p.Foreground,
		"disabledForeground":                        p.Muted,
		"selection.background":                      p.Selection,
		"descriptionForeground":                     p.DarkForeground,
		"errorForeground":                           p.Red,
		"icon.foreground":                           p.Foreground,
		"editor.background":                         p.Background,
		"editor.foreground":                         p.Foreground,
		"editor.lineHighlightBackground":            p.LighterBackground + "66",
		"editor.selectionBackground":                p.Selection,
		"editor.selectionHighlightBackground":       p.Selection + "88",
		"editor.wordHighlightBackground":            p.LighterBackground + "88",
		"editor.findMatchBackground":                p.Yellow + "55",
		"editor.findMatchHighlightBackground":       p.Yellow + "33",
		"editorCursor.foreground":                   cursor,
		"editorCursor.background":                   p.Background,
		"editorLineNumber.foreground":               p.Muted,
		"editorLineNumber.activeForeground":         p.LightForeground,
		"editorWhitespace.foreground":               p.Muted + "66",
		"editorIndentGuide.background1":             p.LighterBackground,
		"editorIndentGuide.activeBackground1":       p.Muted,
		"editorGutter.addedBackground":              p.Green,
		"editorGutter.modifiedBackground":           p.Yellow,
		"editorGutter.deletedBackground":            p.Red,
		"editorWidget.background":                   p.DarkBackground,
		"editorWidget.border":                       inactiveBorder,
		"editorError.foreground":                    p.Red,
		"editorWarning.foreground":                  p.Yellow,
		"editorInfo.foreground":                     p.Blue,
		"sideBar.background":                        p.DarkBackground,
		"sideBar.foreground":                        p.Foreground,
		"sideBar.border":                            inactiveBorder,
		"sideBarTitle.foreground":                   p.LightForeground,
		"sideBarSectionHeader.background":           p.DarkerBackground,
		"sideBarSectionHeader.foreground":           p.LightForeground,
		"activityBar.background":                    p.DarkerBackground,
		"activityBar.foreground":                    p.BrightForeground,
		"activityBar.inactiveForeground":            p.Muted,
		"activityBar.border":                        inactiveBorder,
		"activityBarBadge.background":               p.Accent,
		"activityBarBadge.foreground":               p.DarkerBackground,
		"statusBar.background":                      p.DarkerBackground,
		"statusBar.foreground":                      p.Foreground,
		"statusBar.border":                          inactiveBorder,
		"statusBar.noFolderBackground":              p.DarkerBackground,
		"statusBar.debuggingBackground":             p.Orange,
		"statusBar.debuggingForeground":             p.DarkerBackground,
		"titleBar.activeBackground":                 p.DarkerBackground,
		"titleBar.activeForeground":                 p.Foreground,
		"titleBar.inactiveBackground":               p.DarkerBackground,
		"titleBar.inactiveForeground":               p.Muted,
		"titleBar.border":                           inactiveBorder,
		"tab.activeBackground":                      p.Background,
		"tab.activeForeground":                      p.BrightForeground,
		"tab.activeBorderTop":                       p.Accent,
		"tab.inactiveBackground":                    p.DarkBackground,
		"tab.inactiveForeground":                    p.DarkForeground,
		"tab.border":                                inactiveBorder,
		"editorGroupHeader.tabsBackground":          p.DarkBackground,
		"editorGroup.border":                        inactiveBorder,
		"list.activeSelectionBackground":            p.Selection,
		"list.activeSelectionForeground":            p.BrightForeground,
		"list.inactiveSelectionBackground":          p.LighterBackground,
		"list.hoverBackground":                      p.LighterBackground + "99",
		"list.highlightForeground":                  p.Accent,
		"list.errorForeground":                      p.Red,
		"list.warningForeground":                    p.Yellow,
		"input.background":                          p.DarkerBackground,
		"input.foreground":                          p.Foreground,
		"input.border":                              p.Muted,
		"input.placeholderForeground":               p.Muted,
		"inputOption.activeBorder":                  p.Accent,
		"button.background":                         p.Accent,
		"button.foreground":                         p.DarkerBackground,
		"button.hoverBackground":                    p.BrightBlue,
		"badge.background":                          p.Accent,
		"badge.foreground":                          p.DarkerBackground,
		"panel.background":                          p.DarkBackground,
		"panel.border":                              inactiveBorder,
		"panelTitle.activeForeground":               p.BrightForeground,
		"panelTitle.activeBorder":                   p.Accent,
		"panelTitle.inactiveForeground":             p.Muted,
		"terminal.background":                       p.Background,
		"terminal.foreground":                       p.Foreground,
		"terminal.selectionBackground":              p.Selection,
		"terminalCursor.foreground":                 cursor,
		"terminal.ansiBlack":                        ansi[0],
		"terminal.ansiRed":                          ansi[1],
		"terminal.ansiGreen":                        ansi[2],
		"terminal.ansiYellow":                       ansi[3],
		"terminal.ansiBlue":                         ansi[4],
		"terminal.ansiMagenta":                      ansi[5],
		"terminal.ansiCyan":                         ansi[6],
		"terminal.ansiWhite":                        ansi[7],
		"terminal.ansiBrightBlack":                  ansi[8],
		"terminal.ansiBrightRed":                    ansi[9],
		"terminal.ansiBrightGreen":                  ansi[10],
		"terminal.ansiBrightYellow":                 ansi[11],
		"terminal.ansiBrightBlue":                   ansi[12],
		"terminal.ansiBrightMagenta":                ansi[13],
		"terminal.ansiBrightCyan":                   ansi[14],
		"terminal.ansiBrightWhite":                  ansi[15],
		"gitDecoration.addedResourceForeground":     p.Green,
		"gitDecoration.modifiedResourceForeground":  p.Yellow,
		"gitDecoration.deletedResourceForeground":   p.Red,
		"gitDecoration.untrackedResourceForeground": p.Cyan,
		"gitDecoration.ignoredResourceForeground":   p.Muted,
	}

	tokenColors := []map[string]any{
		{
			"name":  "Comments",
			"scope": []string{"comment", "punctuation.definition.comment"},
			"settings": map[string]string{
				"foreground": p.Muted,
				"fontStyle":  "italic",
			},
		},
		{
			"name":  "Strings",
			"scope": []string{"string", "string.quoted", "string.template"},
			"settings": map[string]string{
				"foreground": p.Green,
			},
		},
		{
			"name":  "Keywords",
			"scope": []string{"keyword", "storage.type", "storage.modifier"},
			"settings": map[string]string{
				"foreground": p.Magenta,
			},
		},
		{
			"name":  "Functions",
			"scope": []string{"entity.name.function", "support.function", "meta.function-call"},
			"settings": map[string]string{
				"foreground": p.Blue,
			},
		},
		{
			"name":  "Numbers and Constants",
			"scope": []string{"constant.numeric", "constant.language", "constant.character"},
			"settings": map[string]string{
				"foreground": p.Orange,
			},
		},
		{
			"name":  "Constants and Enums",
			"scope": []string{"variable.other.constant", "entity.name.constant"},
			"settings": map[string]string{
				"foreground": p.BrightYellow,
			},
		},
		{
			"name":  "Types and Classes",
			"scope": []string{"entity.name.type", "entity.name.class", "support.type", "support.class"},
			"settings": map[string]string{
				"foreground": p.Yellow,
			},
		},
		{
			"name":  "Variables",
			"scope": []string{"variable", "variable.other.readwrite", "variable.parameter"},
			"settings": map[string]string{
				"foreground": p.Foreground,
			},
		},
		{
			"name":  "Object Properties",
			"scope": []string{"variable.other.property", "support.type.property-name"},
			"settings": map[string]string{
				"foreground": p.Cyan,
			},
		},
		{
			"name":  "Operators and Punctuation",
			"scope": []string{"keyword.operator", "punctuation"},
			"settings": map[string]string{
				"foreground": p.LightForeground,
			},
		},
		{
			"name":  "Tags",
			"scope": []string{"entity.name.tag"},
			"settings": map[string]string{
				"foreground": p.Red,
			},
		},
		{
			"name":  "Attributes",
			"scope": []string{"entity.other.attribute-name"},
			"settings": map[string]string{
				"foreground": p.BrightCyan,
			},
		},
	}

	doc := map[string]any{
		"$schema":     "vscode://schemas/color-theme",
		"name":        vsCodeThemeLabel,
		"type":        themeType,
		"colors":      colors,
		"tokenColors": tokenColors,
	}
	return marshalPrettyJSON(doc)
}

// --- Zed ---

type zedAdapter struct{}

func (zedAdapter) targetPath(env *Env) string {
	return filepath.Join(env.HomeDir, ".config", "zed", "themes", "omarchy-themes-for-mac.json")
}

func (zedAdapter) Info(env *Env) AdapterInfo {
	target := zedAdapter{}.targetPath(env)
	installed := hasApp(env, "Zed.app") || pathExists(filepath.Join(env.HomeDir, ".config", "zed"))
	return AdapterInfo{
		ID:             "zed",
		Name:           "Zed",
		Category:       CategoryEditors,
		Description:    "Generates a Zed v0.2.0 theme file with live reload.",
		Installed:      installed,
		LiveReload:     true,
		DefaultEnabled: false,
		SetupHint:      `Choose "Omarchy Themes for Mac" in Zed's theme selector (Cmd+K Cmd+T)`,
		TargetPath:     shortHome(env, target),
	}
}

func (zedAdapter) Apply(env *Env, req ApplyRequest) (ApplyResult, error) {
	target := zedAdapter{}.targetPath(env)
	res := ApplyResult{
		ID:          "zed",
		WrittenPath: shortHome(env, target),
	}

	p := req.Palette
	ansi := p.ANSI16()
	appearance := "dark"
	if p.Mode == palette.ModeLight {
		appearance = "light"
	}
	activeBorder := firstNonEmpty(p.ActiveBorder, p.Accent)
	inactiveBorder := firstNonEmpty(p.InactiveBorder, p.LighterBackground)

	style := map[string]any{
		"background":                         p.DarkBackground,
		"background.appearance":              "opaque",
		"border":                             inactiveBorder,
		"border.focused":                     activeBorder,
		"border.variant":                     p.LighterBackground,
		"elevated_surface.background":        p.DarkerBackground,
		"surface.background":                 p.DarkBackground,
		"element.background":                 p.LighterBackground,
		"element.hover":                      p.Selection,
		"element.selected":                   p.Selection,
		"text":                               p.Foreground,
		"text.muted":                         p.Muted,
		"text.accent":                        p.Accent,
		"icon":                               p.Foreground,
		"icon.muted":                         p.Muted,
		"icon.accent":                        p.Accent,
		"status_bar.background":              p.DarkerBackground,
		"title_bar.background":               p.DarkerBackground,
		"tab_bar.background":                 p.DarkBackground,
		"tab.active_background":              p.Background,
		"tab.inactive_background":            p.DarkBackground,
		"panel.background":                   p.DarkBackground,
		"editor.background":                  p.Background,
		"editor.foreground":                  p.Foreground,
		"editor.gutter.background":           p.Background,
		"editor.active_line.background":      p.LighterBackground + "66",
		"editor.line_number":                 p.Muted,
		"editor.active_line_number":          p.LightForeground,
		"editor.highlighted_line.background": p.Selection + "66",
		"error":                              p.Red,
		"warning":                            p.Yellow,
		"info":                               p.Blue,
		"hint":                               p.Cyan,
		"created":                            p.Green,
		"modified":                           p.Yellow,
		"deleted":                            p.Red,
		"terminal.background":                p.Background,
		"terminal.foreground":                p.Foreground,
		"terminal.bright_foreground":         p.BrightForeground,
		"terminal.dim_foreground":            p.DarkForeground,
		"terminal.ansi.black":                ansi[0],
		"terminal.ansi.red":                  ansi[1],
		"terminal.ansi.green":                ansi[2],
		"terminal.ansi.yellow":               ansi[3],
		"terminal.ansi.blue":                 ansi[4],
		"terminal.ansi.magenta":              ansi[5],
		"terminal.ansi.cyan":                 ansi[6],
		"terminal.ansi.white":                ansi[7],
		"terminal.ansi.bright_black":         ansi[8],
		"terminal.ansi.bright_red":           ansi[9],
		"terminal.ansi.bright_green":         ansi[10],
		"terminal.ansi.bright_yellow":        ansi[11],
		"terminal.ansi.bright_blue":          ansi[12],
		"terminal.ansi.bright_magenta":       ansi[13],
		"terminal.ansi.bright_cyan":          ansi[14],
		"terminal.ansi.bright_white":         ansi[15],
		"players": []map[string]string{
			{
				"cursor":     firstNonEmpty(p.Cursor, p.Foreground),
				"background": p.Accent,
				"selection":  p.Selection + "88",
			},
		},
		"syntax": map[string]any{
			"comment":     map[string]any{"color": p.Muted, "font_style": "italic"},
			"string":      map[string]any{"color": p.Green},
			"keyword":     map[string]any{"color": p.Magenta},
			"function":    map[string]any{"color": p.Blue},
			"number":      map[string]any{"color": p.Orange},
			"constant":    map[string]any{"color": p.BrightYellow},
			"type":        map[string]any{"color": p.Yellow},
			"variable":    map[string]any{"color": p.Foreground},
			"property":    map[string]any{"color": p.Cyan},
			"operator":    map[string]any{"color": p.LightForeground},
			"punctuation": map[string]any{"color": p.LightForeground},
			"tag":         map[string]any{"color": p.Red},
			"attribute":   map[string]any{"color": p.BrightCyan},
		},
	}

	doc := map[string]any{
		"$schema": "https://zed.dev/schema/themes/v0.2.0.json",
		"name":    "Omarchy Themes for Mac",
		"author":  "Omarchy Themes for Mac",
		"themes": []map[string]any{
			{
				"name":       "Omarchy Themes for Mac",
				"appearance": appearance,
				"style":      style,
			},
		},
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

func (zedAdapter) Revert(env *Env, ctx RevertContext) error {
	_, err := removeIfNotSymlink(zedAdapter{}.targetPath(env))
	return err
}

// --- Neovim ---

type neovimAdapter struct{}

func (neovimAdapter) targetPath(env *Env) string {
	return filepath.Join(env.HomeDir, ".config", "nvim", "colors", "omarchy.lua")
}

func (neovimAdapter) Info(env *Env) AdapterInfo {
	target := neovimAdapter{}.targetPath(env)
	installed := hasCmd(env, "nvim") || pathExists(filepath.Join(env.HomeDir, ".config", "nvim"))
	return AdapterInfo{
		ID:             "neovim",
		Name:           "Neovim",
		Category:       CategoryEditors,
		Description:    "Generates a standalone Neovim colorscheme without touching init.lua.",
		Installed:      installed,
		LiveReload:     false,
		DefaultEnabled: false,
		SetupHint:      ":colorscheme omarchy",
		TargetPath:     shortHome(env, target),
	}
}

func (neovimAdapter) Apply(env *Env, req ApplyRequest) (ApplyResult, error) {
	target := neovimAdapter{}.targetPath(env)
	res := ApplyResult{
		ID:          "neovim",
		WrittenPath: shortHome(env, target),
	}

	p := req.Palette
	ansi := p.ANSI16()
	bgMode := "dark"
	if p.Mode == palette.ModeLight {
		bgMode = "light"
	}

	var b strings.Builder
	b.WriteString("-- Generated by Omarchy Themes for Mac\n")
	b.WriteString("vim.cmd(\"highlight clear\")\n")
	b.WriteString("if vim.fn.exists(\"syntax_on\") == 1 then\n  vim.cmd(\"syntax reset\")\nend\n\n")
	fmt.Fprintf(&b, "vim.o.background = %q\n", bgMode)
	b.WriteString("vim.g.colors_name = \"omarchy\"\n\n")
	for i, c := range ansi {
		fmt.Fprintf(&b, "vim.g.terminal_color_%d = %q\n", i, c)
	}
	b.WriteString("\nlocal set_hl = vim.api.nvim_set_hl\n")
	hls := []struct {
		group string
		spec  string
	}{
		{"Normal", fmt.Sprintf(`{ fg = %q, bg = %q }`, p.Foreground, p.Background)},
		{"NormalFloat", fmt.Sprintf(`{ fg = %q, bg = %q }`, p.Foreground, p.DarkBackground)},
		{"FloatBorder", fmt.Sprintf(`{ fg = %q, bg = %q }`, p.Accent, p.DarkBackground)},
		{"Cursor", fmt.Sprintf(`{ fg = %q, bg = %q }`, p.Background, firstNonEmpty(p.Cursor, p.Foreground))},
		{"CursorLine", fmt.Sprintf(`{ bg = %q }`, p.LighterBackground)},
		{"CursorLineNr", fmt.Sprintf(`{ fg = %q, bold = true }`, p.Accent)},
		{"LineNr", fmt.Sprintf(`{ fg = %q }`, p.Muted)},
		{"Visual", fmt.Sprintf(`{ bg = %q }`, p.Selection)},
		{"Search", fmt.Sprintf(`{ fg = %q, bg = %q }`, p.DarkerBackground, p.Yellow)},
		{"IncSearch", fmt.Sprintf(`{ fg = %q, bg = %q }`, p.DarkerBackground, p.Orange)},
		{"StatusLine", fmt.Sprintf(`{ fg = %q, bg = %q }`, p.Foreground, p.DarkerBackground)},
		{"StatusLineNC", fmt.Sprintf(`{ fg = %q, bg = %q }`, p.Muted, p.DarkBackground)},
		{"VertSplit", fmt.Sprintf(`{ fg = %q }`, p.LighterBackground)},
		{"WinSeparator", fmt.Sprintf(`{ fg = %q }`, p.LighterBackground)},
		{"Pmenu", fmt.Sprintf(`{ fg = %q, bg = %q }`, p.Foreground, p.DarkBackground)},
		{"PmenuSel", fmt.Sprintf(`{ fg = %q, bg = %q }`, p.BrightForeground, p.Selection)},
		{"Comment", fmt.Sprintf(`{ fg = %q, italic = true }`, p.Muted)},
		{"Constant", fmt.Sprintf(`{ fg = %q }`, p.Orange)},
		{"String", fmt.Sprintf(`{ fg = %q }`, p.Green)},
		{"Number", fmt.Sprintf(`{ fg = %q }`, p.Orange)},
		{"Boolean", fmt.Sprintf(`{ fg = %q }`, p.Orange)},
		{"Identifier", fmt.Sprintf(`{ fg = %q }`, p.Foreground)},
		{"Function", fmt.Sprintf(`{ fg = %q }`, p.Blue)},
		{"Statement", fmt.Sprintf(`{ fg = %q }`, p.Magenta)},
		{"Keyword", fmt.Sprintf(`{ fg = %q }`, p.Magenta)},
		{"Operator", fmt.Sprintf(`{ fg = %q }`, p.LightForeground)},
		{"PreProc", fmt.Sprintf(`{ fg = %q }`, p.Cyan)},
		{"Type", fmt.Sprintf(`{ fg = %q }`, p.Yellow)},
		{"Special", fmt.Sprintf(`{ fg = %q }`, p.BrightCyan)},
		{"DiagnosticError", fmt.Sprintf(`{ fg = %q }`, p.Red)},
		{"DiagnosticWarn", fmt.Sprintf(`{ fg = %q }`, p.Yellow)},
		{"DiagnosticInfo", fmt.Sprintf(`{ fg = %q }`, p.Blue)},
		{"DiagnosticHint", fmt.Sprintf(`{ fg = %q }`, p.Cyan)},
		{"DiffAdd", fmt.Sprintf(`{ fg = %q }`, p.Green)},
		{"DiffChange", fmt.Sprintf(`{ fg = %q }`, p.Yellow)},
		{"DiffDelete", fmt.Sprintf(`{ fg = %q }`, p.Red)},
	}
	for _, hl := range hls {
		fmt.Fprintf(&b, "set_hl(0, %q, %s)\n", hl.group, hl.spec)
	}

	written, warn, err := safeWriteFile(env, target, []byte(b.String()), 0o644)
	res.Applied = written
	res.Warning = warn
	return res, err
}

func (neovimAdapter) Revert(env *Env, ctx RevertContext) error {
	_, err := removeIfNotSymlink(neovimAdapter{}.targetPath(env))
	return err
}

// --- Comment-preserving JSONC updater ---

type jsoncPropSpan struct {
	keyStart      int
	keyEnd        int
	colonIdx      int
	valStart      int
	valEnd        int
	trailingComma int // index of comma after value, or -1
	prevComma     int // index of comma before this property, or -1
	isFirst       bool
	isLast        bool
}

type jsoncObjectInfo struct {
	openBrace  int
	closeBrace int
	props      []jsoncPropSpan
}

// updateJSONCStringProperty sets or inserts a top-level string property in a
// JSONC document while preserving comments, formatting, and trailing commas.
func updateJSONCStringProperty(src []byte, key, value string) (out []byte, prevValue string, hadKey bool, err error) {
	encodedVal, err := json.Marshal(value)
	if err != nil {
		return nil, "", false, err
	}
	trimmed := bytes.TrimSpace(src)
	if len(trimmed) == 0 {
		encodedKey, _ := json.Marshal(key)
		return []byte(fmt.Sprintf("{\n  %s: %s\n}\n", encodedKey, encodedVal)), "", false, nil
	}

	obj, err := parseTopLevelJSONCObject(src)
	if err != nil {
		return nil, "", false, err
	}

	for _, prop := range obj.props {
		var k string
		if err := json.Unmarshal(src[prop.keyStart:prop.keyEnd], &k); err != nil {
			continue
		}
		if k == key {
			hadKey = true
			if src[prop.valStart] == '"' {
				_ = json.Unmarshal(src[prop.valStart:prop.valEnd], &prevValue)
			}
			var buf bytes.Buffer
			buf.Write(src[:prop.valStart])
			buf.Write(encodedVal)
			buf.Write(src[prop.valEnd:])
			return buf.Bytes(), prevValue, true, nil
		}
	}

	encodedKey, _ := json.Marshal(key)
	newEntry := fmt.Sprintf("%s: %s", encodedKey, encodedVal)

	if len(obj.props) == 0 {
		inner := src[obj.openBrace+1 : obj.closeBrace]
		var buf bytes.Buffer
		buf.Write(src[:obj.openBrace+1])
		if len(bytes.TrimSpace(inner)) == 0 {
			buf.WriteString("\n  ")
			buf.WriteString(newEntry)
			buf.WriteString("\n")
		} else {
			buf.Write(inner)
			if !bytes.HasSuffix(inner, []byte("\n")) {
				buf.WriteByte('\n')
			}
			buf.WriteString("  ")
			buf.WriteString(newEntry)
			buf.WriteByte('\n')
		}
		buf.Write(src[obj.closeBrace:])
		return buf.Bytes(), "", false, nil
	}

	last := obj.props[len(obj.props)-1]
	singleLine := !bytes.ContainsRune(src[obj.openBrace:obj.closeBrace+1], '\n')
	if singleLine {
		var buf bytes.Buffer
		if last.trailingComma >= 0 {
			buf.Write(src[:obj.closeBrace])
			if obj.closeBrace > 0 && src[obj.closeBrace-1] != ' ' {
				buf.WriteByte(' ')
			}
			buf.WriteString(newEntry)
			buf.WriteByte(' ')
			buf.Write(src[obj.closeBrace:])
		} else {
			buf.Write(src[:last.valEnd])
			buf.WriteString(", ")
			buf.WriteString(newEntry)
			buf.Write(src[last.valEnd:])
		}
		return buf.Bytes(), "", false, nil
	}

	indent := detectIndent(src, last.keyStart)
	var buf bytes.Buffer
	if last.trailingComma >= 0 {
		buf.Write(src[:obj.closeBrace])
	} else {
		// Insert comma right after the last value token so any inline comment stays intact.
		buf.Write(src[:last.valEnd])
		buf.WriteByte(',')
		buf.Write(src[last.valEnd:obj.closeBrace])
	}

	// Ensure insertion starts on a fresh line with matching indentation.
	prefix := buf.Bytes()
	lastNL := bytes.LastIndexByte(prefix, '\n')
	if lastNL >= 0 && len(bytes.TrimSpace(prefix[lastNL+1:])) == 0 {
		buf.Truncate(lastNL + 1)
	} else if !bytes.HasSuffix(prefix, []byte("\n")) {
		buf.WriteByte('\n')
	}
	buf.WriteString(indent)
	buf.WriteString(newEntry)
	buf.WriteByte('\n')
	// Preserve closing brace line indentation.
	closeLineIndent := detectIndent(src, obj.closeBrace)
	buf.WriteString(closeLineIndent)
	buf.Write(src[obj.closeBrace:])
	return buf.Bytes(), "", false, nil
}

// removeJSONCProperty removes a top-level property from a JSONC document while
// preserving comments and surrounding formatting.
func removeJSONCProperty(src []byte, key string) (out []byte, removed bool, err error) {
	if len(bytes.TrimSpace(src)) == 0 {
		return src, false, nil
	}
	obj, err := parseTopLevelJSONCObject(src)
	if err != nil {
		return nil, false, err
	}

	targetIdx := -1
	for i, prop := range obj.props {
		var k string
		if err := json.Unmarshal(src[prop.keyStart:prop.keyEnd], &k); err != nil {
			continue
		}
		if k == key {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return src, false, nil
	}

	prop := obj.props[targetIdx]
	endCut := prop.valEnd
	if prop.trailingComma >= 0 {
		endCut = prop.trailingComma + 1
	}

	// Extend left to line start if only horizontal whitespace precedes the key.
	startCut := prop.keyStart
	lineStart := startCut
	for lineStart > obj.openBrace+1 && (src[lineStart-1] == ' ' || src[lineStart-1] == '\t') {
		lineStart--
	}
	onlyPropertyLine := lineStart > obj.openBrace && src[lineStart-1] == '\n'

	// Extend right to consume trailing horizontal spaces and newline if nothing else is on the line.
	lineEnd := endCut
	for lineEnd < obj.closeBrace && (src[lineEnd] == ' ' || src[lineEnd] == '\t') {
		lineEnd++
	}
	if onlyPropertyLine && lineEnd < obj.closeBrace && src[lineEnd] == '\n' {
		startCut = lineStart
		endCut = lineEnd + 1
	} else if !onlyPropertyLine {
		// Single-line style: trim adjacent spacing gently.
		if prop.trailingComma >= 0 {
			for endCut < obj.closeBrace && src[endCut] == ' ' {
				endCut++
			}
		} else if startCut > obj.openBrace+1 && src[startCut-1] == ' ' {
			startCut--
		}
	}

	// If removing the last property and it has no trailing comma, also drop
	// the preceding property's comma so the resulting JSONC stays valid.
	if prop.isLast && prop.prevComma >= 0 && prop.trailingComma < 0 {
		var buf bytes.Buffer
		buf.Write(src[:prop.prevComma])
		buf.Write(src[prop.prevComma+1 : startCut])
		buf.Write(src[endCut:])
		return buf.Bytes(), true, nil
	}

	var buf bytes.Buffer
	buf.Write(src[:startCut])
	buf.Write(src[endCut:])
	return buf.Bytes(), true, nil
}

func detectIndent(src []byte, pos int) string {
	start := pos
	for start > 0 && (src[start-1] == ' ' || src[start-1] == '\t') {
		start--
	}
	return string(src[start:pos])
}

func parseTopLevelJSONCObject(src []byte) (jsoncObjectInfo, error) {
	var info jsoncObjectInfo
	n := len(src)
	i := skipWSAndComments(src, 0)
	if i >= n || src[i] != '{' {
		return info, errors.New("expected top-level JSON object")
	}
	info.openBrace = i
	i++

	lastComma := -1
	for {
		i = skipWSAndComments(src, i)
		if i >= n {
			return info, errors.New("unterminated JSON object")
		}
		if src[i] == '}' {
			info.closeBrace = i
			break
		}
		if src[i] != '"' {
			return info, fmt.Errorf("expected property key string at offset %d", i)
		}
		keyStart := i
		keyEnd, err := scanJSONString(src, i)
		if err != nil {
			return info, err
		}
		i = skipWSAndComments(src, keyEnd)
		if i >= n || src[i] != ':' {
			return info, fmt.Errorf("expected ':' after key at offset %d", keyEnd)
		}
		colonIdx := i
		i = skipWSAndComments(src, colonIdx+1)
		if i >= n {
			return info, errors.New("unexpected EOF waiting for value")
		}
		valStart := i
		valEnd, err := scanJSONCValue(src, valStart)
		if err != nil {
			return info, err
		}
		i = skipWSAndComments(src, valEnd)
		trailingComma := -1
		if i < n && src[i] == ',' {
			trailingComma = i
			i++
		}
		info.props = append(info.props, jsoncPropSpan{
			keyStart:      keyStart,
			keyEnd:        keyEnd,
			colonIdx:      colonIdx,
			valStart:      valStart,
			valEnd:        valEnd,
			trailingComma: trailingComma,
			prevComma:     lastComma,
		})
		lastComma = trailingComma
		if trailingComma == -1 {
			i = skipWSAndComments(src, i)
			if i >= n || src[i] != '}' {
				return info, fmt.Errorf("expected ',' or '}' at offset %d", i)
			}
			info.closeBrace = i
			break
		}
	}

	if len(info.props) > 0 {
		info.props[0].isFirst = true
		info.props[len(info.props)-1].isLast = true
	}
	return info, nil
}

func skipWSAndComments(src []byte, i int) int {
	n := len(src)
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			i++
			continue
		}
		if c == '/' && i+1 < n {
			if src[i+1] == '/' {
				i += 2
				for i < n && src[i] != '\n' {
					i++
				}
				continue
			}
			if src[i+1] == '*' {
				i += 2
				for i+1 < n && !(src[i] == '*' && src[i+1] == '/') {
					i++
				}
				if i+1 < n {
					i += 2
				} else {
					i = n
				}
				continue
			}
		}
		break
	}
	return i
}

func scanJSONString(src []byte, start int) (int, error) {
	n := len(src)
	if start >= n || src[start] != '"' {
		return 0, fmt.Errorf("expected '\"' at offset %d", start)
	}
	i := start + 1
	for i < n {
		c := src[i]
		if c == '\\' {
			i += 2
			continue
		}
		if c == '"' {
			return i + 1, nil
		}
		i++
	}
	return 0, errors.New("unterminated JSON string")
}

func scanJSONCValue(src []byte, start int) (int, error) {
	n := len(src)
	if start >= n {
		return 0, errors.New("unexpected EOF in JSON value")
	}
	switch src[start] {
	case '"':
		return scanJSONString(src, start)
	case '{', '[':
		open := src[start]
		closeCh := byte('}')
		if open == '[' {
			closeCh = ']'
		}
		depth := 1
		i := start + 1
		for i < n && depth > 0 {
			i = skipWSAndComments(src, i)
			if i >= n {
				return 0, errors.New("unterminated nested JSON container")
			}
			switch src[i] {
			case '"':
				end, err := scanJSONString(src, i)
				if err != nil {
					return 0, err
				}
				i = end
			case '{', '[':
				depth++
				i++
			case '}', ']':
				depth--
				if depth == 0 && src[i] != closeCh {
					return 0, fmt.Errorf("mismatched closing bracket at offset %d", i)
				}
				i++
			default:
				i++
			}
		}
		if depth != 0 {
			return 0, errors.New("unterminated JSON container")
		}
		return i, nil
	default:
		i := start
		for i < n {
			c := src[i]
			if c == ',' || c == '}' || c == ']' || c == ' ' || c == '\t' || c == '\r' || c == '\n' {
				break
			}
			if c == '/' && i+1 < n && (src[i+1] == '/' || src[i+1] == '*') {
				break
			}
			i++
		}
		if i == start {
			return 0, fmt.Errorf("invalid JSON token at offset %d", start)
		}
		return i, nil
	}
}
