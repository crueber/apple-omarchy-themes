package service

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"git.packden.us/crueber/apple-omarchy-themes/internal/adapters"
	"git.packden.us/crueber/apple-omarchy-themes/internal/catalog"
	"git.packden.us/crueber/apple-omarchy-themes/internal/macos"
	"git.packden.us/crueber/apple-omarchy-themes/internal/palette"
	"git.packden.us/crueber/apple-omarchy-themes/internal/state"
	"git.packden.us/crueber/apple-omarchy-themes/internal/updater"
	"git.packden.us/crueber/apple-omarchy-themes/internal/version"
)

// CatalogResponse is returned to the frontend when loading the Omarchy catalog.
type CatalogResponse struct {
	SchemaVersion  int                    `json:"schema_version"`
	GeneratedAt    string                 `json:"generated_at"`
	FetchedAt      string                 `json:"fetched_at"`
	FromCache      bool                   `json:"from_cache"`
	Themes         []catalog.CatalogTheme `json:"themes"`
	Collections    []catalog.Collection   `json:"collections"`
	InstalledSlugs []string               `json:"installed_slugs"`
}

// SceneStatus extends a catalog Scene with local cache/download status and preview URLs.
type SceneStatus struct {
	catalog.Scene
	StillDownloaded bool   `json:"still_downloaded"`
	IntroDownloaded bool   `json:"intro_downloaded"`
	LoopDownloaded  bool   `json:"loop_downloaded"`
	StillURL        string `json:"still_url,omitempty"`
	IntroURL        string `json:"intro_url,omitempty"`
	LoopURL         string `json:"loop_url,omitempty"`
}

// ThemeDetailResponse bundles a theme's resolved palette and per-scene download state.
type ThemeDetailResponse struct {
	Theme          catalog.CatalogTheme `json:"theme"`
	Palette        palette.Palette      `json:"palette"`
	Scenes         []SceneStatus        `json:"scenes"`
	MacAccentIndex int                  `json:"mac_accent_index"`
	MacAccentName  string               `json:"mac_accent_name"`
}

// ApplyThemeRequest configures applying a theme and optionally a specific scene/mode.
type ApplyThemeRequest struct {
	Slug          string `json:"slug"`
	SceneStem     string `json:"scene_stem"`
	WallpaperMode string `json:"wallpaper_mode"`
}

// ApplyThemeResult returns the updated active state and any non-fatal adapter results.
type ApplyThemeResult struct {
	Active         state.ActiveState      `json:"active"`
	AdapterResults []adapters.ApplyResult `json:"adapter_results"`
}

// DownloadProgressPayload is emitted on the "download:progress" event.
type DownloadProgressPayload struct {
	Slug       string `json:"slug"`
	File       string `json:"file"`
	BytesDone  int64  `json:"bytes_done"`
	BytesTotal int64  `json:"bytes_total"`
	FileIdx    int    `json:"file_idx"`
	FileCount  int    `json:"file_count"`
}

// LiveStatus reports real-time desktop visibility and playback state.
type LiveStatus struct {
	UncoveredPct     int    `json:"uncovered_pct"`
	Occluded         bool   `json:"occluded"`
	Playing          bool   `json:"playing"`
	Paused           bool   `json:"paused"`
	Phase            string `json:"phase"`
	LastTrigger      string `json:"last_trigger"`
	LastTriggerAt    string `json:"last_trigger_at"`
	LoginItemEnabled bool   `json:"login_item_enabled"`
	IsDarkMode       bool   `json:"is_dark_mode"`
	HasOriginalState bool   `json:"has_original_state"`
}

// CacheInfo summarizes downloaded theme storage.
type CacheInfo struct {
	Bytes      int64  `json:"bytes"`
	ThemeCount int    `json:"theme_count"`
	FileCount  int    `json:"file_count"`
	ThemesDir  string `json:"themes_dir"`
}

// TrayRefresher is notified whenever active or live playback state updates.
type TrayRefresher interface {
	RefreshTray()
}

// OmarchyService is the Wails-bound application service.
type OmarchyService struct {
	store      *state.Store
	catalog    *catalog.Client
	downloader *catalog.Downloader
	registry   *adapters.Registry
	updater    *updater.Manager

	mu            sync.RWMutex
	app           *application.App
	cachedCatalog *catalog.Catalog
	fetchedAt     time.Time
	live          LiveStatus
	trayRefresher TrayRefresher
	stopCh        chan struct{}
	stopOnce      sync.Once
}

// New constructs an OmarchyService backed by the default Application Support directory.
func New() (*OmarchyService, error) {
	baseDir, err := state.DefaultBaseDir()
	if err != nil {
		return nil, err
	}
	store, err := state.NewStore(baseDir)
	if err != nil {
		return nil, err
	}
	svc := &OmarchyService{
		store:      store,
		catalog:    catalog.NewClient(store.CacheDir()),
		downloader: catalog.NewDownloader(store.ThemesDir()),
		registry:   adapters.NewRegistry(adapters.DefaultEnv()),
		stopCh:     make(chan struct{}),
		live: LiveStatus{
			Phase: "idle",
		},
	}
	initSettings := store.GetSettings()
	var lastChecked time.Time
	if initSettings.Updates.LastCheckedAt != "" {
		if parsed, err := time.Parse(time.RFC3339, initSettings.Updates.LastCheckedAt); err == nil {
			lastChecked = parsed
		}
	}
	svc.updater = updater.NewManager(updater.Config{
		CurrentVersion: version.Current(),
		Repository:     updater.DefaultRepository,
		CheckInterval:  24 * time.Hour,
		AutoCheck:      initSettings.Updates.AutoCheck,
		LastCheckedAt:  lastChecked,
		SkippedVersion: initSettings.Updates.SkippedVersion,
		OnCheckRecorded: func(t time.Time) {
			_ = svc.store.RecordUpdateCheck(t)
			svc.emit("state:changed", svc.store.GetActiveState())
		},
		OnSkippedChanged: func(ver string) {
			_ = svc.store.SetSkippedUpdateVersion(ver)
			svc.emit("state:changed", svc.store.GetActiveState())
		},
		OnStatus: func(st updater.Status) {
			svc.emit("update:status", st)
			svc.notifyTray()
		},
		OnProgress: func(p updater.Progress) {
			svc.emit("update:progress", p)
		},
		OnQuit: func() {
			svc.mu.RLock()
			app := svc.app
			svc.mu.RUnlock()
			if app != nil {
				app.Quit()
			}
		},
	})
	return svc, nil
}

// SetApp attaches the Wails application instance for event emission and dialogs.
func (s *OmarchyService) SetApp(app *application.App) {
	s.mu.Lock()
	s.app = app
	s.mu.Unlock()
}

// SetTrayRefresher registers a hook invoked whenever active/live state updates.
func (s *OmarchyService) SetTrayRefresher(r TrayRefresher) {
	s.mu.Lock()
	s.trayRefresher = r
	s.mu.Unlock()
}

// ThemesDir returns the root directory containing cached theme assets.
func (s *OmarchyService) ThemesDir() string {
	return s.store.ThemesDir()
}

// StartEngineListener begins forwarding native macOS engine events to Wails and the tray.
func (s *OmarchyService) StartEngineListener() {
	s.pushMonitorConfig(s.store.GetSettings())

	go func() {
		for {
			select {
			case <-s.stopCh:
				return
			case ev := <-macos.Events():
				s.handleEngineEvent(ev)
			}
		}
	}()
}

// StopEngineListener stops the background native event forwarding goroutine.
func (s *OmarchyService) StopEngineListener() {
	s.stopOnce.Do(func() {
		close(s.stopCh)
	})
}

func (s *OmarchyService) handleEngineEvent(ev macos.EngineEvent) {
	s.mu.Lock()
	switch ev.Kind {
	case "coverage":
		s.live.UncoveredPct = ev.UncoveredPct
		s.live.Occluded = ev.Occluded
	case "playback":
		s.live.Playing = ev.Playing
		s.live.Paused = ev.Paused
		if ev.Phase != "" {
			s.live.Phase = ev.Phase
		}
	case "trigger":
		s.live.LastTrigger = ev.Reason
		s.live.LastTriggerAt = time.Now().Format(time.RFC3339)
		if ev.UncoveredPct >= 0 {
			s.live.UncoveredPct = ev.UncoveredPct
		}
	}
	snapshot := s.currentLiveSnapshotLocked()
	app := s.app
	trayRef := s.trayRefresher
	s.mu.Unlock()

	if app != nil {
		if ev.Kind == "trigger" {
			app.Event.Emit("engine:trigger", map[string]any{
				"reason":        ev.Reason,
				"uncovered_pct": ev.UncoveredPct,
				"at":            snapshot.LastTriggerAt,
			})
		}
		app.Event.Emit("engine:status", snapshot)
	}
	if ev.Kind == "playback" && trayRef != nil {
		trayRef.RefreshTray()
	}
}

func (s *OmarchyService) currentLiveSnapshotLocked() LiveStatus {
	out := s.live
	out.LoginItemEnabled = macos.IsLoginItemEnabled()
	out.IsDarkMode = macos.IsDarkMode()
	out.HasOriginalState = s.store.GetOriginalState().Captured
	return out
}

func (s *OmarchyService) emit(name string, data any) {
	s.mu.RLock()
	app := s.app
	s.mu.RUnlock()
	if app != nil {
		app.Event.Emit(name, data)
	}
}

func (s *OmarchyService) notifyTray() {
	s.mu.RLock()
	r := s.trayRefresher
	s.mu.RUnlock()
	if r != nil {
		r.RefreshTray()
	}
}

// RestoreActiveOnLaunch restores the last applied wallpaper/video overlay from local cache.
func (s *OmarchyService) RestoreActiveOnLaunch() {
	active := s.store.GetActiveState()
	if active.ThemeSlug == "" || active.Commit == "" {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cat, err := s.ensureCatalog(ctx, false)
	if err != nil {
		return
	}
	theme, ok := findTheme(cat, active.ThemeSlug)
	if !ok {
		return
	}
	scene, ok := findScene(theme, active.SceneStem)
	if !ok {
		return
	}

	stillOK, introOK, loopOK := s.downloader.SceneDownloaded(theme, scene)
	themeDir := s.downloader.ThemeDir(theme.Slug, theme.Commit)
	var stillPath, introPath, loopPath string
	if stillOK && scene.StillPath != "" {
		stillPath = filepath.Join(themeDir, filepath.FromSlash(scene.StillPath))
	}
	if introOK && scene.IntroPath != "" {
		introPath = filepath.Join(themeDir, filepath.FromSlash(scene.IntroPath))
	}
	if loopOK {
		if scene.LoopPath != "" {
			loopPath = filepath.Join(themeDir, filepath.FromSlash(scene.LoopPath))
		} else if scene.DirectVideoPath != "" {
			loopPath = filepath.Join(themeDir, filepath.FromSlash(scene.DirectVideoPath))
		}
	}
	if stillPath == "" && introPath == "" && loopPath == "" {
		return
	}

	settings := s.store.GetSettings()
	mode := active.ResolvedMode
	if mode == "" {
		mode = catalog.ResolveEffectiveMode(scene, settings.WallpaperMode)
	}
	s.pushMonitorConfig(settings)
	macos.ApplyWallpaper(macos.WallpaperConfig{
		WallMode:      wallModeFromString(mode),
		StillPath:     stillPath,
		IntroPath:     introPath,
		LoopPath:      loopPath,
		BehindWidgets: settings.Display.BehindWidgets,
	})
	if active.Paused {
		macos.SetPaused(true)
	}
}

func (s *OmarchyService) ensureCatalog(ctx context.Context, forceRefresh bool) (*catalog.Catalog, error) {
	s.mu.RLock()
	cached := s.cachedCatalog
	fetched := s.fetchedAt
	s.mu.RUnlock()

	if !forceRefresh && cached != nil && time.Since(fetched) < catalog.DefaultTTL {
		return cached, nil
	}
	cat, at, _, err := s.catalog.Fetch(ctx, forceRefresh)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.cachedCatalog = cat
	s.fetchedAt = at
	s.mu.Unlock()
	return cat, nil
}

// GetCatalog fetches (or returns cached) themes.omarchy.org catalog data.
func (s *OmarchyService) GetCatalog(forceRefresh bool) (*CatalogResponse, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	cat, fetchedAt, fromCache, err := s.catalog.Fetch(ctx, forceRefresh)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.cachedCatalog = cat
	s.fetchedAt = fetchedAt
	s.mu.Unlock()

	slugsMap := s.downloader.InstalledSlugs()
	installed := make([]string, 0, len(slugsMap))
	for slug := range slugsMap {
		installed = append(installed, slug)
	}

	return &CatalogResponse{
		SchemaVersion:  cat.SchemaVersion,
		GeneratedAt:    cat.GeneratedAt,
		FetchedAt:      fetchedAt.Format(time.RFC3339),
		FromCache:      fromCache,
		Themes:         cat.Themes,
		Collections:    cat.Collections,
		InstalledSlugs: installed,
	}, nil
}

// GetThemeDetail resolves a theme's 25-color palette and per-scene download state.
func (s *OmarchyService) GetThemeDetail(slug string) (*ThemeDetailResponse, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cat, err := s.ensureCatalog(ctx, false)
	if err != nil {
		return nil, err
	}
	theme, ok := findTheme(cat, slug)
	if !ok {
		return nil, fmt.Errorf("theme %q not found", slug)
	}

	localDir := s.downloader.ThemeDir(theme.Slug, theme.Commit)
	pal := palette.Resolve(theme.Colors, theme.Mode, localDir)
	accentIdx := palette.NearestMacAccentColor(pal.Accent)

	scenes := make([]SceneStatus, 0, len(theme.Scenes))
	for _, sc := range theme.Scenes {
		stillOK, introOK, loopOK := s.downloader.SceneDownloaded(theme, sc)
		st := SceneStatus{
			Scene:           sc,
			StillDownloaded: stillOK,
			IntroDownloaded: introOK,
			LoopDownloaded:  loopOK,
		}
		if stillOK && sc.StillPath != "" {
			st.StillURL = localMediaURL(theme.Slug, theme.Commit, sc.StillPath)
		}
		if introOK && sc.IntroPath != "" {
			st.IntroURL = localMediaURL(theme.Slug, theme.Commit, sc.IntroPath)
		}
		if loopOK {
			if sc.LoopPath != "" {
				st.LoopURL = localMediaURL(theme.Slug, theme.Commit, sc.LoopPath)
			} else if sc.DirectVideoPath != "" {
				st.LoopURL = localMediaURL(theme.Slug, theme.Commit, sc.DirectVideoPath)
			}
		}
		scenes = append(scenes, st)
	}

	return &ThemeDetailResponse{
		Theme:          theme,
		Palette:        pal,
		Scenes:         scenes,
		MacAccentIndex: accentIdx,
		MacAccentName:  palette.MacAccentName(accentIdx),
	}, nil
}

// ApplyTheme downloads the selected scene assets, updates the wallpaper engine, and runs enabled adapters.
func (s *OmarchyService) ApplyTheme(req ApplyThemeRequest) (*ApplyThemeResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	cat, err := s.ensureCatalog(ctx, false)
	if err != nil {
		return nil, err
	}
	theme, ok := findTheme(cat, req.Slug)
	if !ok {
		return nil, fmt.Errorf("theme %q not found", req.Slug)
	}

	settings := s.store.GetSettings()
	requestedMode := req.WallpaperMode
	if requestedMode == "" {
		requestedMode = settings.WallpaperMode
	}

	// Capture original Mac state once before the very first apply.
	if !s.store.GetOriginalState().Captured {
		wallpapers, _ := macos.GetCurrentStaticWallpapers()
		accent := macos.GetAccentState()
		_, _ = s.store.CaptureOriginalIfNeeded(state.OriginalMacState{
			Captured:          true,
			CapturedAt:        time.Now().Format(time.RFC3339),
			WallpaperPaths:    wallpapers,
			DarkMode:          macos.IsDarkMode(),
			HasAccentColor:    accent.HasAccent,
			AccentColor:       accent.Accent,
			HasHighlightColor: accent.HasHighlight,
			HighlightColor:    accent.Highlight,
			AdapterBackups:    map[string]string{},
		})
	}

	var scene catalog.Scene
	if len(theme.Scenes) > 0 {
		if req.SceneStem != "" {
			if sc, found := findScene(theme, req.SceneStem); found {
				scene = sc
			} else {
				scene = theme.Scenes[0]
			}
		} else {
			scene = theme.Scenes[0]
		}
	}

	var paths catalog.ScenePaths
	if scene.Stem != "" {
		paths, err = s.downloader.DownloadScene(ctx, theme, scene, requestedMode, func(file string, done, total int64, idx, count int) {
			s.emit("download:progress", DownloadProgressPayload{
				Slug:       theme.Slug,
				File:       file,
				BytesDone:  done,
				BytesTotal: total,
				FileIdx:    idx,
				FileCount:  count,
			})
		})
		if err != nil {
			return nil, fmt.Errorf("download scene: %w", err)
		}
	} else {
		// Theme has no scenes (defensive): still fetch colors.toml if present.
		files := catalog.FilesForScene(theme, scene, "static")
		if len(files) > 0 {
			_ = s.downloader.DownloadFiles(ctx, theme, files, nil)
		}
		paths = catalog.ScenePaths{
			ThemeDir:     s.downloader.ThemeDir(theme.Slug, theme.Commit),
			ResolvedMode: "static",
		}
	}

	// Push monitor config & apply wallpaper stack.
	s.pushMonitorConfig(settings)
	macos.ApplyWallpaper(macos.WallpaperConfig{
		WallMode:      wallModeFromString(paths.ResolvedMode),
		StillPath:     paths.StillPath,
		IntroPath:     paths.IntroPath,
		LoopPath:      paths.LoopPath,
		BehindWidgets: settings.Display.BehindWidgets,
	})
	macos.SetPaused(false)
	if settings.Triggers.OnThemeSwitch && paths.IntroPath != "" && (paths.ResolvedMode == "intro" || paths.ResolvedMode == "intro+loop") {
		macos.ReplayIntro("theme-switch")
	}

	// Resolve full palette and run selected macOS adapters.
	pal := palette.Resolve(theme.Colors, theme.Mode, paths.ThemeDir)
	adapterResults := s.registry.ApplySelected(settings.Adapters, settings.AdapterOptions, adapters.ApplyRequest{
		ThemeSlug: theme.Slug,
		ThemeName: theme.Name,
		ThemeDir:  paths.ThemeDir,
		Palette:   pal,
		StoreBackup: func(key, val string) error {
			return s.store.SetAdapterBackup(key, val)
		},
		GetBackup: func(key string) (string, bool) {
			orig := s.store.GetOriginalState()
			v, ok := orig.AdapterBackups[key]
			return v, ok
		},
	})

	appliedIDs := make([]string, 0, len(adapterResults))
	for _, r := range adapterResults {
		if r.Applied {
			appliedIDs = append(appliedIDs, r.ID)
		}
	}

	active := state.ActiveState{
		ThemeSlug:       theme.Slug,
		ThemeName:       theme.Name,
		Commit:          theme.Commit,
		SceneStem:       scene.Stem,
		ResolvedMode:    paths.ResolvedMode,
		AppliedAt:       time.Now().Format(time.RFC3339),
		Paused:          false,
		AppliedAdapters: appliedIDs,
	}
	if err := s.store.SaveActiveState(active); err != nil {
		return nil, err
	}

	s.emit("state:changed", active)
	s.emit("engine:status", s.GetLiveStatus())
	s.notifyTray()

	return &ApplyThemeResult{
		Active:         active,
		AdapterResults: adapterResults,
	}, nil
}

// DownloadAllScenes caches every background still and video for a theme.
func (s *OmarchyService) DownloadAllScenes(slug string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cat, err := s.ensureCatalog(ctx, false)
	if err != nil {
		return err
	}
	theme, ok := findTheme(cat, slug)
	if !ok {
		return fmt.Errorf("theme %q not found", slug)
	}
	return s.downloader.DownloadAllScenes(ctx, theme, func(file string, done, total int64, idx, count int) {
		s.emit("download:progress", DownloadProgressPayload{
			Slug:       theme.Slug,
			File:       file,
			BytesDone:  done,
			BytesTotal: total,
			FileIdx:    idx,
			FileCount:  count,
		})
	})
}

// SwitchScene switches the currently active theme to another scene stem.
func (s *OmarchyService) SwitchScene(sceneStem string) (*state.ActiveState, error) {
	active := s.store.GetActiveState()
	if active.ThemeSlug == "" {
		return nil, fmt.Errorf("no active theme")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cat, err := s.ensureCatalog(ctx, false)
	if err != nil {
		return nil, err
	}
	theme, ok := findTheme(cat, active.ThemeSlug)
	if !ok {
		return nil, fmt.Errorf("theme %q not found", active.ThemeSlug)
	}
	scene, ok := findScene(theme, sceneStem)
	if !ok {
		return nil, fmt.Errorf("scene %q not found", sceneStem)
	}

	settings := s.store.GetSettings()
	paths, err := s.downloader.DownloadScene(ctx, theme, scene, settings.WallpaperMode, func(file string, done, total int64, idx, count int) {
		s.emit("download:progress", DownloadProgressPayload{
			Slug:       theme.Slug,
			File:       file,
			BytesDone:  done,
			BytesTotal: total,
			FileIdx:    idx,
			FileCount:  count,
		})
	})
	if err != nil {
		return nil, err
	}

	s.pushMonitorConfig(settings)
	macos.ApplyWallpaper(macos.WallpaperConfig{
		WallMode:      wallModeFromString(paths.ResolvedMode),
		StillPath:     paths.StillPath,
		IntroPath:     paths.IntroPath,
		LoopPath:      paths.LoopPath,
		BehindWidgets: settings.Display.BehindWidgets,
	})
	macos.SetPaused(false)
	if settings.Triggers.OnThemeSwitch && paths.IntroPath != "" && (paths.ResolvedMode == "intro" || paths.ResolvedMode == "intro+loop") {
		macos.ReplayIntro("scene-switch")
	}

	active.SceneStem = scene.Stem
	active.ResolvedMode = paths.ResolvedMode
	active.AppliedAt = time.Now().Format(time.RFC3339)
	active.Paused = false
	if err := s.store.SaveActiveState(active); err != nil {
		return nil, err
	}
	s.emit("state:changed", active)
	s.notifyTray()
	return &active, nil
}

// NextScene advances to the next scene in the active theme.
func (s *OmarchyService) NextScene() (*state.ActiveState, error) {
	active := s.store.GetActiveState()
	if active.ThemeSlug == "" {
		return nil, fmt.Errorf("no active theme")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cat, err := s.ensureCatalog(ctx, false)
	if err != nil {
		return nil, err
	}
	theme, ok := findTheme(cat, active.ThemeSlug)
	if !ok || len(theme.Scenes) == 0 {
		return nil, fmt.Errorf("no scenes available")
	}
	nextIdx := 0
	for i, sc := range theme.Scenes {
		if sc.Stem == active.SceneStem {
			nextIdx = (i + 1) % len(theme.Scenes)
			break
		}
	}
	return s.SwitchScene(theme.Scenes[nextIdx].Stem)
}

// ReplayIntro replays the active scene's intro video immediately.
func (s *OmarchyService) ReplayIntro() error {
	macos.ReplayIntro("manual")
	return nil
}

// TogglePause flips the user pause state for animated desktop playback.
func (s *OmarchyService) TogglePause() (bool, error) {
	active := s.store.GetActiveState()
	next := !active.Paused
	macos.SetPaused(next)
	active.Paused = next
	if active.ThemeSlug != "" {
		_ = s.store.SaveActiveState(active)
	}
	s.mu.Lock()
	s.live.Paused = next
	s.mu.Unlock()
	s.emit("state:changed", active)
	s.emit("engine:status", s.GetLiveStatus())
	s.notifyTray()
	return next, nil
}

// GetSettings returns current persisted user preferences.
func (s *OmarchyService) GetSettings() state.Settings {
	settings := s.store.GetSettings()
	settings.LaunchAtLogin = macos.IsLoginItemEnabled()
	return settings
}

// UpdateSettings persists settings and immediately applies monitor, display, and login-item changes.
func (s *OmarchyService) UpdateSettings(next state.Settings) (state.Settings, error) {
	prev := s.store.GetSettings()
	if err := s.store.SaveSettings(next); err != nil {
		return prev, err
	}
	saved := s.store.GetSettings()
	s.pushMonitorConfig(saved)
	s.updater.SyncPreferences(saved.Updates.AutoCheck, saved.Updates.SkippedVersion)

	if prev.LaunchAtLogin != saved.LaunchAtLogin {
		if err := macos.SetLoginItemEnabled(saved.LaunchAtLogin); err != nil {
			// Keep user preferences saved but report login-item failure clearly.
			return saved, fmt.Errorf("login item update failed: %w", err)
		}
	}

	// If desktop layer placement or wallpaper mode changed while a theme is active, refresh overlay.
	active := s.store.GetActiveState()
	if active.ThemeSlug != "" && (prev.Display.BehindWidgets != saved.Display.BehindWidgets || prev.WallpaperMode != saved.WallpaperMode) {
		_, _ = s.SwitchScene(active.SceneStem)
	}

	s.emit("engine:status", s.GetLiveStatus())
	return saved, nil
}

func (s *OmarchyService) pushMonitorConfig(settings state.Settings) {
	macos.UpdateMonitorConfig(macos.MonitorConfig{
		OnWake:              settings.Triggers.OnWake,
		OnUnlock:            settings.Triggers.OnUnlock,
		OnSessionActive:     settings.Triggers.OnSessionActive,
		OnSpaceSwitch:       settings.Triggers.OnSpaceSwitch,
		OnDesktopReveal:     settings.Triggers.OnDesktopReveal,
		RevealThresholdPct:  settings.Triggers.RevealThresholdPct,
		CooldownSeconds:     settings.Triggers.CooldownSeconds,
		PauseWhenOccluded:   settings.Power.PauseWhenOccluded,
		PauseOnLowPowerMode: settings.Power.PauseOnLowPowerMode,
		PauseOnBattery:      settings.Power.PauseOnBattery,
	})
}

// GetActiveState returns the currently applied theme metadata.
func (s *OmarchyService) GetActiveState() state.ActiveState {
	return s.store.GetActiveState()
}

// GetAdapters lists all supported macOS adapters with live detection status.
func (s *OmarchyService) GetAdapters() []adapters.AdapterInfo {
	return s.registry.List()
}

// PickObsidianVault opens a native macOS folder picker for selecting an Obsidian vault.
func (s *OmarchyService) PickObsidianVault() (string, error) {
	s.mu.RLock()
	app := s.app
	s.mu.RUnlock()
	if app == nil {
		return "", fmt.Errorf("application not ready")
	}
	return app.Dialog.OpenFile().
		SetTitle("Select Obsidian Vault Folder").
		CanChooseDirectories(true).
		CanChooseFiles(false).
		PromptForSingleSelection()
}

// PickHookScript opens a native macOS file picker for selecting a custom hook script.
func (s *OmarchyService) PickHookScript() (string, error) {
	s.mu.RLock()
	app := s.app
	s.mu.RUnlock()
	if app == nil {
		return "", fmt.Errorf("application not ready")
	}
	return app.Dialog.OpenFile().
		SetTitle("Select Executable Theme Hook Script").
		CanChooseDirectories(false).
		CanChooseFiles(true).
		PromptForSingleSelection()
}

// RevertToOriginal removes the animated overlay and restores captured Mac appearance, wallpapers, and adapters.
func (s *OmarchyService) RevertToOriginal() error {
	macos.ClearOverlay()

	orig := s.store.GetOriginalState()
	settings := s.store.GetSettings()

	// Restore only non-directory wallpaper file paths cleanly.
	if orig.Captured && len(orig.WallpaperPaths) > 0 {
		filesOnly := make(map[string]string, len(orig.WallpaperPaths))
		for k, p := range orig.WallpaperPaths {
			if info, err := os.Stat(p); err == nil && !info.IsDir() {
				filesOnly[k] = p
			}
		}
		if len(filesOnly) > 0 {
			macos.SetStaticByMap(filesOnly)
		}
	}

	// Revert all enabled adapters (including appearance/accent/editors/terminals).
	revertErrs := s.registry.RevertAll(settings.Adapters, settings.AdapterOptions, adapters.RevertContext{
		Original: orig,
		GetBackup: func(key string) (string, bool) {
			v, ok := orig.AdapterBackups[key]
			return v, ok
		},
	})

	_ = s.store.ClearActiveState()
	_ = s.store.ResetOriginalState()

	s.mu.Lock()
	s.live.Playing = false
	s.live.Paused = false
	s.live.Phase = "idle"
	s.mu.Unlock()

	s.emit("state:changed", state.ActiveState{})
	s.emit("engine:status", s.GetLiveStatus())
	s.notifyTray()

	if len(revertErrs) > 0 {
		return fmt.Errorf("revert completed with warnings: %v", revertErrs[0])
	}
	return nil
}

// GetCacheInfo returns disk usage of cached theme files.
func (s *OmarchyService) GetCacheInfo() CacheInfo {
	bytes, themes, files := s.downloader.CacheStats()
	return CacheInfo{
		Bytes:      bytes,
		ThemeCount: themes,
		FileCount:  files,
		ThemesDir:  s.store.ThemesDir(),
	}
}

// ClearCache deletes cached themes except the currently active theme.
func (s *OmarchyService) ClearCache() error {
	active := s.store.GetActiveState()
	return s.downloader.ClearCache(active.ThemeSlug)
}

// GetLiveStatus returns the current desktop coverage, playback phase, and system flags.
func (s *OmarchyService) GetLiveStatus() LiveStatus {
	s.mu.Lock()
	s.live.UncoveredPct = macos.CurrentUncoveredPct()
	snap := s.currentLiveSnapshotLocked()
	s.mu.Unlock()
	return snap
}

// OpenExternalURL opens an http/https link in the user's default browser.
func (s *OmarchyService) OpenExternalURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return fmt.Errorf("invalid URL")
	}
	s.mu.RLock()
	app := s.app
	s.mu.RUnlock()
	if app == nil {
		return fmt.Errorf("application not ready")
	}
	return app.Browser.OpenURL(u.String())
}

func findTheme(cat *catalog.Catalog, slug string) (catalog.CatalogTheme, bool) {
	for _, t := range cat.Themes {
		if t.Slug == slug {
			return t, true
		}
	}
	return catalog.CatalogTheme{}, false
}

// StartUpdateScheduler starts daily GitHub Releases update checks.
func (s *OmarchyService) StartUpdateScheduler() {
	s.updater.Start()
}

// StopUpdateScheduler stops the background update check scheduler.
func (s *OmarchyService) StopUpdateScheduler() {
	s.updater.Stop()
}

// GetAppVersion returns the running application version without a leading "v".
func (s *OmarchyService) GetAppVersion() string {
	return version.Current()
}

// GetUpdateStatus returns the current auto-updater status snapshot.
func (s *OmarchyService) GetUpdateStatus() updater.Status {
	return s.updater.Status()
}

// CheckForUpdates checks GitHub Releases for a newer version.
// When manual is false, auto_check and the 24-hour interval are respected.
func (s *OmarchyService) CheckForUpdates(manual bool) (updater.Status, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	return s.updater.Check(ctx, manual)
}

// InstallUpdate downloads, verifies, extracts, validates, and stages the available update,
// then spawns the detached swap helper and quits the application.
func (s *OmarchyService) InstallUpdate() error {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	return s.updater.Install(ctx)
}

// SkipUpdateVersion records a version to suppress daily automatic update prompts for.
func (s *OmarchyService) SkipUpdateVersion(ver string) updater.Status {
	return s.updater.SkipVersion(ver)
}

// ClearSkippedUpdateVersion clears any skipped update version preference.
func (s *OmarchyService) ClearSkippedUpdateVersion() updater.Status {
	return s.updater.ClearSkippedVersion()
}

func findScene(theme catalog.CatalogTheme, stem string) (catalog.Scene, bool) {
	if len(theme.Scenes) == 0 {
		return catalog.Scene{}, false
	}
	if stem == "" {
		return theme.Scenes[0], true
	}
	for _, sc := range theme.Scenes {
		if sc.Stem == stem {
			return sc, true
		}
	}
	return theme.Scenes[0], true
}

func wallModeFromString(mode string) macos.WallMode {
	switch mode {
	case "intro+loop":
		return macos.WallIntroLoop
	case "loop":
		return macos.WallLoop
	case "intro":
		return macos.WallIntro
	default:
		return macos.WallStatic
	}
}

func localMediaURL(slug, commit, relPath string) string {
	parts := strings.Split(filepath.ToSlash(relPath), "/")
	escaped := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			escaped = append(escaped, url.PathEscape(p))
		}
	}
	return "/local-media/" + url.PathEscape(slug) + "/" + url.PathEscape(commit) + "/" + strings.Join(escaped, "/")
}
