// Package adapters implements macOS system, terminal, editor, TUI, app, and
// hook theming adapters with hermetic environment injection and symlink safety.
package adapters

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"git.packden.us/crueber/apple-omarchy-themes/internal/macos"
	"git.packden.us/crueber/apple-omarchy-themes/internal/palette"
	"git.packden.us/crueber/apple-omarchy-themes/internal/state"
)

const (
	CategorySystem    = "System"
	CategoryTerminals = "Terminals"
	CategoryEditors   = "Editors"
	CategoryTUI       = "TUI & Bars"
	CategoryApps      = "Apps"
	CategoryHooks     = "Hooks"
)

// AdapterInfo describes an adapter and its detection status for UI display.
type AdapterInfo struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Category       string `json:"category"`
	Description    string `json:"description"`
	Installed      bool   `json:"installed"`
	LiveReload     bool   `json:"live_reload"`
	DefaultEnabled bool   `json:"default_enabled"`
	SetupHint      string `json:"setup_hint"`
	TargetPath     string `json:"target_path"`
	RequiresOption string `json:"requires_option"`
	Notes          string `json:"notes"`
}

// ApplyRequest carries the resolved theme and callbacks passed to each adapter.
type ApplyRequest struct {
	ThemeSlug   string
	ThemeName   string
	ThemeDir    string
	Palette     palette.Palette
	Options     map[string]string
	StoreBackup func(key, val string) error
	GetBackup   func(key string) (string, bool)
}

// ApplyResult reports the outcome of applying a single adapter.
type ApplyResult struct {
	ID          string `json:"id"`
	Applied     bool   `json:"applied"`
	Warning     string `json:"warning,omitempty"`
	WrittenPath string `json:"written_path,omitempty"`
}

// RevertContext carries original state and backup lookup for adapter reversion.
type RevertContext struct {
	Original  state.OriginalMacState
	GetBackup func(key string) (string, bool)
	Options   map[string]string
}

// Adapter is implemented by every theme integration backend.
type Adapter interface {
	Info(env *Env) AdapterInfo
	Apply(env *Env, req ApplyRequest) (ApplyResult, error)
	Revert(env *Env, ctx RevertContext) error
}

// MacSystemController abstracts macOS appearance and accent calls for testing.
type MacSystemController interface {
	IsDarkMode() bool
	SetDarkMode(dark bool) bool
	SetAccentState(useAccent bool, accent int, useHighlight bool, highlight string)
	ResetAccentState(hasAccent bool, accent int, hasHighlight bool, highlight string)
}

type realMacSystem struct{}

func (realMacSystem) IsDarkMode() bool {
	return macos.IsDarkMode()
}

func (realMacSystem) SetDarkMode(dark bool) bool {
	return macos.SetDarkMode(dark)
}

func (realMacSystem) SetAccentState(useAccent bool, accent int, useHighlight bool, highlight string) {
	macos.SetAccent(useAccent, accent, useHighlight, highlight)
}

func (realMacSystem) ResetAccentState(hasAccent bool, accent int, hasHighlight bool, highlight string) {
	macos.ResetAccent(macos.AccentState{
		HasAccent:    hasAccent,
		Accent:       accent,
		HasHighlight: hasHighlight,
		Highlight:    highlight,
	})
}

// Env injects filesystem paths, command execution, and macOS API calls so
// adapters can be tested hermetically in a temporary directory.
type Env struct {
	HomeDir   string
	AppDirs   []string
	LookPath  func(string) (string, error)
	RunCmd    func(name string, args ...string) error
	MacSystem MacSystemController
}

// DefaultEnv returns an Env configured for the current macOS user session.
func DefaultEnv() *Env {
	home, _ := os.UserHomeDir()
	appDirs := []string{"/Applications"}
	if home != "" {
		appDirs = append(appDirs, filepath.Join(home, "Applications"))
	}
	return &Env{
		HomeDir:  home,
		AppDirs:  appDirs,
		LookPath: exec.LookPath,
		RunCmd: func(name string, args ...string) error {
			return exec.Command(name, args...).Run()
		},
		MacSystem: realMacSystem{},
	}
}

// Registry manages all available theming adapters.
type Registry struct {
	env      *Env
	adapters []Adapter
}

// NewRegistry creates a Registry backed by env (or DefaultEnv when nil).
func NewRegistry(env *Env) *Registry {
	if env == nil {
		env = DefaultEnv()
	}
	return &Registry{
		env: env,
		adapters: []Adapter{
			macosAppearanceAdapter{},
			macosAccentAdapter{},
			ghosttyAdapter{},
			iterm2Adapter{},
			alacrittyAdapter{},
			kittyAdapter{},
			weztermAdapter{},
			vscodeAdapter(),
			cursorAdapter(),
			zedAdapter{},
			neovimAdapter{},
			btopAdapter{},
			tmuxAdapter{},
			obsidianAdapter{},
			starshipAdapter{},
			jankybordersAdapter{},
			sketchybarAdapter{},
			customHookAdapter{},
		},
	}
}

// List returns metadata and live detection status for all registered adapters.
func (r *Registry) List() []AdapterInfo {
	out := make([]AdapterInfo, 0, len(r.adapters))
	for _, a := range r.adapters {
		out = append(out, a.Info(r.env))
	}
	return out
}

// ApplySelected runs every enabled adapter and always updates universal exports.
func (r *Registry) ApplySelected(enabled map[string]bool, opts map[string]map[string]string, req ApplyRequest) []ApplyResult {
	results := make([]ApplyResult, 0, len(enabled)+1)
	for _, a := range r.adapters {
		info := a.Info(r.env)
		if !enabled[info.ID] {
			continue
		}
		adapterReq := req
		if perAdapter, ok := opts[info.ID]; ok {
			adapterReq.Options = cloneOptions(perAdapter)
		} else {
			adapterReq.Options = cloneOptions(req.Options)
		}

		res, err := a.Apply(r.env, adapterReq)
		if res.ID == "" {
			res.ID = info.ID
		}
		if err != nil {
			res.Applied = false
			if res.Warning == "" {
				res.Warning = err.Error()
			} else if !strings.Contains(res.Warning, err.Error()) {
				res.Warning = res.Warning + "; " + err.Error()
			}
		}
		results = append(results, res)
	}

	expRes := ApplyResult{
		ID:          "universal-exports",
		WrittenPath: shortHome(r.env, filepath.Join(r.env.HomeDir, ".config", "omarchy-themes-for-mac")),
	}
	if err := r.WriteUniversalExports(req); err != nil {
		expRes.Applied = false
		expRes.Warning = err.Error()
	} else {
		expRes.Applied = true
	}
	results = append(results, expRes)

	return results
}

// RevertAll reverts every enabled adapter and cleans up universal export files.
func (r *Registry) RevertAll(enabled map[string]bool, opts map[string]map[string]string, ctx RevertContext) []error {
	var errs []error
	for _, a := range r.adapters {
		info := a.Info(r.env)
		if !enabled[info.ID] {
			continue
		}
		adapterCtx := ctx
		if perAdapter, ok := opts[info.ID]; ok {
			adapterCtx.Options = cloneOptions(perAdapter)
		} else {
			adapterCtx.Options = cloneOptions(ctx.Options)
		}
		if err := a.Revert(r.env, adapterCtx); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", info.ID, err))
		}
	}

	if err := removeUniversalExports(r.env); err != nil {
		errs = append(errs, fmt.Errorf("universal-exports: %w", err))
	}
	return errs
}

// WriteUniversalExports writes palette.json, colors.sh, and current.json under
// ~/.config/omarchy-themes-for-mac/.
func (r *Registry) WriteUniversalExports(req ApplyRequest) error {
	return writeUniversalExports(r.env, req)
}

func cloneOptions(m map[string]string) map[string]string {
	if len(m) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func isSymlink(path string) bool {
	info, err := os.Lstat(path)
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeSymlink != 0
}

func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create dir %s: %w", dir, err)
	}

	base := filepath.Base(path)
	tmp, err := os.CreateTemp(dir, "."+base+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file for %s: %w", base, err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file for %s: %w", base, err)
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp file for %s: %w", base, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file for %s: %w", base, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("rename %s: %w", base, err)
	}
	cleanup = false
	return nil
}

func safeWriteFile(env *Env, path string, data []byte, perm os.FileMode) (written bool, warning string, err error) {
	if isSymlink(path) {
		return false, fmt.Sprintf("Skipped symlinked file %s", shortHome(env, path)), nil
	}
	if err := atomicWriteFile(path, data, perm); err != nil {
		return false, "", err
	}
	return true, "", nil
}

func removeIfNotSymlink(path string) (bool, error) {
	if isSymlink(path) {
		return false, nil
	}
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func hasApp(env *Env, appNames ...string) bool {
	if env == nil {
		return false
	}
	for _, dir := range env.AppDirs {
		if dir == "" {
			continue
		}
		for _, app := range appNames {
			if pathExists(filepath.Join(dir, app)) {
				return true
			}
		}
	}
	return false
}

func hasCmd(env *Env, name string) bool {
	if env == nil || env.LookPath == nil {
		return false
	}
	_, err := env.LookPath(name)
	return err == nil
}

func pathExists(p string) bool {
	if p == "" {
		return false
	}
	_, err := os.Lstat(p)
	return err == nil
}

func shortHome(env *Env, p string) string {
	if env == nil || env.HomeDir == "" || p == "" {
		return p
	}
	home := filepath.Clean(env.HomeDir)
	clean := filepath.Clean(p)
	if clean == home {
		return "~"
	}
	prefix := home + string(filepath.Separator)
	if strings.HasPrefix(clean, prefix) {
		return "~/" + strings.TrimPrefix(clean, prefix)
	}
	return p
}

func runCmdIgnoreError(env *Env, name string, args ...string) {
	if env == nil || env.RunCmd == nil {
		return
	}
	_ = env.RunCmd(name, args...)
}

func marshalPrettyJSON(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
