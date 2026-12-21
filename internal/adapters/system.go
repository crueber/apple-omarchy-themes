package adapters

import (
	"errors"

	"git.packden.us/crueber/apple-omarchy-themes/internal/palette"
)

type macosAppearanceAdapter struct{}

func (macosAppearanceAdapter) Info(env *Env) AdapterInfo {
	return AdapterInfo{
		ID:             "macos-appearance",
		Name:           "macOS Appearance",
		Category:       CategorySystem,
		Description:    "Switches macOS between Dark and Light mode to match the active theme.",
		Installed:      true,
		LiveReload:     true,
		DefaultEnabled: true,
	}
}

func (macosAppearanceAdapter) Apply(env *Env, req ApplyRequest) (ApplyResult, error) {
	res := ApplyResult{ID: "macos-appearance"}
	if env == nil || env.MacSystem == nil {
		res.Warning = "macOS system controller unavailable"
		return res, nil
	}
	wantDark := req.Palette.Mode == palette.ModeDark
	if !env.MacSystem.SetDarkMode(wantDark) {
		res.Warning = "Failed to switch macOS appearance mode"
		return res, errors.New(res.Warning)
	}
	res.Applied = true
	return res, nil
}

func (macosAppearanceAdapter) Revert(env *Env, ctx RevertContext) error {
	if env == nil || env.MacSystem == nil {
		return nil
	}
	if !env.MacSystem.SetDarkMode(ctx.Original.DarkMode) {
		return errors.New("failed to restore macOS appearance mode")
	}
	return nil
}

type macosAccentAdapter struct{}

func (macosAccentAdapter) Info(env *Env) AdapterInfo {
	return AdapterInfo{
		ID:             "macos-accent",
		Name:           "macOS Accent Color",
		Category:       CategorySystem,
		Description:    "Maps the theme accent and selection colors to macOS accent and highlight preferences.",
		Installed:      true,
		LiveReload:     true,
		DefaultEnabled: false,
		Notes:          "Finder, Dock, and Control Center may need to relaunch to reflect updated accent colors.",
	}
}

func (macosAccentAdapter) Apply(env *Env, req ApplyRequest) (ApplyResult, error) {
	res := ApplyResult{ID: "macos-accent"}
	if env == nil || env.MacSystem == nil {
		res.Warning = "macOS system controller unavailable"
		return res, nil
	}
	code := palette.NearestMacAccentColor(req.Palette.Accent)
	highlight := palette.MacHighlightColorString(req.Palette.Selection, req.Palette.Accent, req.Palette.Mode)
	env.MacSystem.SetAccentState(true, code, true, highlight)
	res.Applied = true
	return res, nil
}

func (macosAccentAdapter) Revert(env *Env, ctx RevertContext) error {
	if env == nil || env.MacSystem == nil {
		return nil
	}
	env.MacSystem.ResetAccentState(
		ctx.Original.HasAccentColor,
		ctx.Original.AccentColor,
		ctx.Original.HasHighlightColor,
		ctx.Original.HighlightColor,
	)
	return nil
}
