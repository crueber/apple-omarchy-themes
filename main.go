package main

import (
	"embed"
	"flag"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/dock"

	"git.packden.us/crueber/apple-omarchy-themes/internal/macos"
	"git.packden.us/crueber/apple-omarchy-themes/internal/service"
	"git.packden.us/crueber/apple-omarchy-themes/internal/updater"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed assets/tray-template.png
var trayTemplatePNG []byte

type trayRefreshFunc func()

func (f trayRefreshFunc) RefreshTray() { f() }

// localMediaMiddleware safely serves downloaded theme images and MP4 videos
// from ~/Library/Application Support/OmarchyThemesForMac/themes/ with Range support
// and explicit MIME types (raw GitHub serves MP4s as octet-stream).
func localMediaMiddleware(themesRoot string) application.Middleware {
	absRoot, err := filepath.Abs(themesRoot)
	if err != nil {
		absRoot = themesRoot
	}
	prefix := "/local-media/"

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasPrefix(r.URL.Path, prefix) {
				next.ServeHTTP(w, r)
				return
			}

			rawRel := strings.TrimPrefix(r.URL.Path, prefix)
			parts := strings.Split(rawRel, "/")
			decoded := make([]string, 0, len(parts))
			for _, p := range parts {
				if p == "" {
					continue
				}
				u, err := url.PathUnescape(p)
				if err != nil || u == "." || u == ".." || strings.ContainsAny(u, "/\\\x00") {
					http.Error(w, "invalid media path", http.StatusBadRequest)
					return
				}
				decoded = append(decoded, u)
			}
			if len(decoded) < 3 {
				http.Error(w, "invalid media path", http.StatusBadRequest)
				return
			}

			target := filepath.Join(append([]string{absRoot}, decoded...)...)
			absTarget, err := filepath.Abs(target)
			if err != nil || (absTarget != absRoot && !strings.HasPrefix(absTarget, absRoot+string(filepath.Separator))) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}

			f, err := os.Open(absTarget)
			if err != nil {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			defer f.Close()

			info, err := f.Stat()
			if err != nil || info.IsDir() {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}

			ext := strings.ToLower(filepath.Ext(absTarget))
			switch ext {
			case ".mp4", ".m4v":
				w.Header().Set("Content-Type", "video/mp4")
			case ".mov":
				w.Header().Set("Content-Type", "video/quicktime")
			case ".webm":
				w.Header().Set("Content-Type", "video/webm")
			case ".webp":
				w.Header().Set("Content-Type", "image/webp")
			case ".png":
				w.Header().Set("Content-Type", "image/png")
			case ".jpg", ".jpeg":
				w.Header().Set("Content-Type", "image/jpeg")
			case ".gif":
				w.Header().Set("Content-Type", "image/gif")
			default:
				if ct := mime.TypeByExtension(ext); ct != "" {
					w.Header().Set("Content-Type", ct)
				}
			}
			w.Header().Set("Cache-Control", "public, max-age=3600")
			http.ServeContent(w, r, info.Name(), info.ModTime(), f)
		})
	}
}

func main() {
	updater.HandleHelperMode()

	background := flag.Bool("background", false, "Start silently in the menu bar without opening the theme picker window")
	flag.Parse()

	omarchySvc, err := service.New()
	if err != nil {
		log.Fatalf("initialize Omarchy Themes for Mac service: %v", err)
	}
	dockService := dock.New()

	var (
		winMu     sync.Mutex
		pickerWin *application.WebviewWindow
		app       *application.App
	)

	openPickerWindow := func() {
		winMu.Lock()
		existing := pickerWin
		winMu.Unlock()

		if existing != nil {
			dockService.ShowAppIcon()
			existing.Show()
			existing.Focus()
			macos.ActivateApp()
			return
		}

		dockService.ShowAppIcon()
		win := app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name:             "picker",
			Title:            "Omarchy Themes for Mac",
			Width:            1180,
			Height:           780,
			MinWidth:         900,
			MinHeight:        600,
			BackgroundColour: application.NewRGB(18, 19, 24),
			URL:              "/",
			Mac: application.MacWindow{
				InvisibleTitleBarHeight: 46,
				Backdrop:                application.MacBackdropTranslucent,
				TitleBar:                application.MacTitleBarHiddenInset,
				Appearance:              application.DefaultAppearance,
			},
		})

		win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
			winMu.Lock()
			if pickerWin == win {
				pickerWin = nil
			}
			winMu.Unlock()
			dockService.HideAppIcon()
			// Allow window to actually Close() so WKWebView memory is released
			// while the menu bar app & video wallpaper continue running.
		})

		winMu.Lock()
		pickerWin = win
		winMu.Unlock()

		win.Show()
		win.Focus()
		macos.ActivateApp()
	}

	app = application.New(application.Options{
		Name:        "Omarchy Themes for Mac",
		Description: "Browse and apply themes.omarchy.org themes and animated wallpapers on macOS",
		Services: []application.Service{
			application.NewService(omarchySvc),
			application.NewService(dockService),
		},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: localMediaMiddleware(omarchySvc.ThemesDir()),
		},
		Mac: application.MacOptions{
			ActivationPolicy: application.ActivationPolicyAccessory,
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		OnShutdown: func() {
			omarchySvc.StopUpdateScheduler()
			omarchySvc.StopEngineListener()
			macos.Shutdown()
		},
	})

	omarchySvc.SetApp(app)

	// Menu bar SystemTray (starts headless with zero resident WKWebView!).
	tray := app.SystemTray.New()
	tray.SetTemplateIcon(trayTemplatePNG)
	tray.SetTooltip("Omarchy Themes for Mac")

	menu := app.NewMenu()
	statusItem := menu.Add("No active theme")
	statusItem.SetEnabled(false)
	menu.AddSeparator()
	menu.Add("Open Theme Picker").OnClick(func(ctx *application.Context) {
		openPickerWindow()
	})
	menu.AddSeparator()
	nextItem := menu.Add("Next Background")
	nextItem.OnClick(func(ctx *application.Context) {
		go func() {
			_, _ = omarchySvc.NextScene()
		}()
	})
	replayItem := menu.Add("Replay Intro")
	replayItem.OnClick(func(ctx *application.Context) {
		_ = omarchySvc.ReplayIntro()
	})
	pauseItem := menu.Add("Pause Video")
	pauseItem.OnClick(func(ctx *application.Context) {
		_, _ = omarchySvc.TogglePause()
	})
	menu.AddSeparator()
	updateItem := menu.Add("Check for Updates...")
	updateItem.OnClick(func(ctx *application.Context) {
		openPickerWindow()
		app.Event.Emit("ui:open-updates", true)
		st := omarchySvc.GetUpdateStatus()
		if st.State == "idle" || st.State == "up_to_date" || st.State == "error" {
			go func() {
				_, _ = omarchySvc.CheckForUpdates(true)
			}()
		}
	})
	revertItem := menu.Add("Revert to Original Mac State")
	revertItem.OnClick(func(ctx *application.Context) {
		go func() {
			_ = omarchySvc.RevertToOriginal()
		}()
	})
	menu.Add("Quit Omarchy Themes for Mac").OnClick(func(ctx *application.Context) {
		app.Quit()
	})
	tray.SetMenu(menu)

	refreshTray := func() {
		active := omarchySvc.GetActiveState()
		if active.ThemeSlug == "" {
			statusItem.SetLabel("No active theme")
			nextItem.SetEnabled(false)
			replayItem.SetEnabled(false)
			pauseItem.SetEnabled(false)
			pauseItem.SetLabel("Pause Video")
		} else {
			label := active.ThemeName
			if active.ResolvedMode != "" {
				label += " (" + active.ResolvedMode + ")"
			}
			statusItem.SetLabel(label)
			nextItem.SetEnabled(true)
			replayItem.SetEnabled(active.ResolvedMode == "intro" || active.ResolvedMode == "intro+loop")
			hasVideo := active.ResolvedMode != "static" && active.ResolvedMode != ""
			pauseItem.SetEnabled(hasVideo)
			if active.Paused {
				pauseItem.SetLabel("Resume Video")
			} else {
				pauseItem.SetLabel("Pause Video")
			}
		}
		revertItem.SetEnabled(omarchySvc.GetLiveStatus().HasOriginalState)
		up := omarchySvc.GetUpdateStatus()
		switch {
		case up.State == "available" && up.LatestVersion != "":
			updateItem.SetLabel("Update Available (v" + up.LatestVersion + ")...")
			updateItem.SetEnabled(true)
		case up.State == "downloading" || up.State == "verifying" || up.State == "installing" || up.State == "restarting":
			updateItem.SetLabel("Updating to v" + up.LatestVersion + "...")
			updateItem.SetEnabled(false)
		case up.State == "checking":
			updateItem.SetLabel("Checking for Updates...")
			updateItem.SetEnabled(false)
		default:
			updateItem.SetLabel("Check for Updates...")
			updateItem.SetEnabled(true)
		}
		menu.Update()
	}

	omarchySvc.SetTrayRefresher(trayRefreshFunc(refreshTray))
	refreshTray()

	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(event *application.ApplicationEvent) {
		macos.Init()
		omarchySvc.StartEngineListener()
		omarchySvc.StartUpdateScheduler()
		go omarchySvc.RestoreActiveOnLaunch()
		if !*background {
			openPickerWindow()
		}
	})

	app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(event *application.ApplicationEvent) {
		openPickerWindow()
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
