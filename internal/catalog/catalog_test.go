package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPopulateDerived_NarniaSumiArchwaveAndDirect(t *testing.T) {
	t.Run("narnia stills plus intros with misleading has_video false", func(t *testing.T) {
		theme := CatalogTheme{
			Slug:        "narnia",
			Backgrounds: BackgroundSummary{Count: 4, HasVideo: false},
			InstalledFiles: []string{
				"colors.toml",
				"backgrounds/1-lantern-waste.webp",
				"backgrounds/2-the-wardrobe.webp",
				"backgrounds/3-the-wood-between.webp",
				"backgrounds/4-the-eastern-sea.webp",
				"backgrounds/intros/1-lantern-waste.mp4",
				"backgrounds/intros/2-the-wardrobe.mp4",
				"backgrounds/intros/3-the-wood-between.mp4",
				"backgrounds/intros/4-the-eastern-sea.mp4",
			},
		}
		PopulateDerived(&theme)

		if len(theme.Scenes) != 4 {
			t.Fatalf("expected 4 scenes, got %d", len(theme.Scenes))
		}
		if !theme.HasIntro || theme.HasLoop || theme.HasDirectVideo || !theme.HasAnyVideo {
			t.Fatalf("unexpected flags: intro=%v loop=%v direct=%v any=%v",
				theme.HasIntro, theme.HasLoop, theme.HasDirectVideo, theme.HasAnyVideo)
		}
		s0 := theme.Scenes[0]
		if s0.Stem != "1-lantern-waste" || s0.DisplayName != "Lantern Waste" || !s0.HasStill || !s0.HasIntro || s0.HasLoop {
			t.Fatalf("unexpected first scene: %+v", s0)
		}
	})

	t.Run("sumi stills plus intros plus loops", func(t *testing.T) {
		theme := CatalogTheme{
			Slug:        "sumi",
			Backgrounds: BackgroundSummary{Count: 7, HasVideo: false},
			InstalledFiles: []string{
				"colors.toml",
				"backgrounds/1-gravity.webp",
				"backgrounds/2-dragon.webp",
				"backgrounds/3-pianist.webp",
				"backgrounds/4-samurai.webp",
				"backgrounds/5-staircase.webp",
				"backgrounds/6-train.webp",
				"backgrounds/7-sumi.webp",
				"backgrounds/intros/1-gravity.mp4",
				"backgrounds/intros/2-dragon.mp4",
				"backgrounds/intros/3-pianist.mp4",
				"backgrounds/intros/4-samurai.mp4",
				"backgrounds/intros/5-staircase.mp4",
				"backgrounds/intros/6-train.mp4",
				"backgrounds/intros/7-sumi.mp4",
				"backgrounds/loops/1-gravity.mp4",
				"backgrounds/loops/2-dragon.mp4",
				"backgrounds/loops/3-pianist.mp4",
				"backgrounds/loops/4-samurai.mp4",
				"backgrounds/loops/5-staircase.mp4",
				"backgrounds/loops/6-train.mp4",
				"backgrounds/loops/7-sumi.mp4",
			},
		}
		PopulateDerived(&theme)

		if len(theme.Scenes) != 7 {
			t.Fatalf("expected 7 scenes, got %d", len(theme.Scenes))
		}
		if !theme.HasIntro || !theme.HasLoop || theme.HasDirectVideo || !theme.HasAnyVideo {
			t.Fatalf("unexpected flags: intro=%v loop=%v direct=%v any=%v",
				theme.HasIntro, theme.HasLoop, theme.HasDirectVideo, theme.HasAnyVideo)
		}
		for _, s := range theme.Scenes {
			if !s.HasStill || !s.HasIntro || !s.HasLoop || s.HasDirectVideo {
				t.Fatalf("expected still+intro+loop on %s, got %+v", s.Stem, s)
			}
		}
	})

	t.Run("archwave legacy stills only", func(t *testing.T) {
		theme := CatalogTheme{
			Slug:        "archwave",
			Backgrounds: BackgroundSummary{Count: 4, HasVideo: false},
			InstalledFiles: []string{
				"alacritty.toml",
				"backgrounds/0-glow-pool.jpg",
				"backgrounds/1-rainbow-columns.jpg",
				"backgrounds/2-dawn.jpg",
				"backgrounds/3-night-error.jpg",
			},
		}
		theme.PopulateDerived()

		if len(theme.Scenes) != 4 {
			t.Fatalf("expected 4 scenes, got %d", len(theme.Scenes))
		}
		if theme.HasIntro || theme.HasLoop || theme.HasDirectVideo || theme.HasAnyVideo {
			t.Fatalf("expected no video flags, got intro=%v loop=%v direct=%v any=%v",
				theme.HasIntro, theme.HasLoop, theme.HasDirectVideo, theme.HasAnyVideo)
		}
		if theme.Scenes[0].DisplayName != "Glow Pool" {
			t.Fatalf("unexpected display name: %q", theme.Scenes[0].DisplayName)
		}
	})

	t.Run("direct video in backgrounds", func(t *testing.T) {
		theme := CatalogTheme{
			Slug:           "direct",
			InstalledFiles: []string{"backgrounds/loop.mp4"},
		}
		PopulateDerived(&theme)

		if len(theme.Scenes) != 1 {
			t.Fatalf("expected 1 scene, got %d", len(theme.Scenes))
		}
		s := theme.Scenes[0]
		if !s.HasDirectVideo || !s.HasLoop || s.HasStill || s.HasIntro || s.DirectVideoPath != "backgrounds/loop.mp4" {
			t.Fatalf("unexpected direct video scene: %+v", s)
		}
		if !theme.HasDirectVideo || !theme.HasLoop || !theme.HasAnyVideo {
			t.Fatalf("unexpected theme flags: %+v", theme)
		}
	})

	t.Run("gif only ignores companion intro while orphan intro is preserved", func(t *testing.T) {
		scenes := ExtractScenes([]string{
			"backgrounds/intros/1-anim.mp4",
			"backgrounds/1-anim.gif",
			"backgrounds/intros/2-both.mp4",
			"backgrounds/2-both.gif",
			"backgrounds/2-both.WEBP",
			"backgrounds/intros/3-orphan.mov",
		})
		if len(scenes) != 3 {
			t.Fatalf("expected 3 scenes, got %d: %+v", len(scenes), scenes)
		}
		if scenes[0].HasIntro {
			t.Fatalf("expected gif-only scene not to attach companion intro: %+v", scenes[0])
		}
		if !scenes[1].HasIntro || scenes[1].StillPath != "backgrounds/2-both.WEBP" {
			t.Fatalf("expected non-gif still to take precedence and attach intro: %+v", scenes[1])
		}
		if !scenes[2].HasIntro || scenes[2].HasStill || scenes[2].IntroPath != "backgrounds/intros/3-orphan.mov" {
			t.Fatalf("expected orphan intro preserved: %+v", scenes[2])
		}
	})
}

func TestExtractScenes_NaturalSortAndDisplayName(t *testing.T) {
	scenes := ExtractScenes([]string{
		"backgrounds/10-final-horizon.png",
		"backgrounds/2-second_act.jpg",
		"backgrounds/1-first-light.webp",
		"backgrounds/03_oled_glow.png",
	})
	var gotStems []string
	for _, s := range scenes {
		gotStems = append(gotStems, s.Stem)
	}
	wantStems := []string{"1-first-light", "2-second_act", "03_oled_glow", "10-final-horizon"}
	if !reflect.DeepEqual(gotStems, wantStems) {
		t.Fatalf("stems=%v, want %v", gotStems, wantStems)
	}
	wantNames := []string{"First Light", "Second Act", "Oled Glow", "Final Horizon"}
	for i, w := range wantNames {
		if scenes[i].DisplayName != w {
			t.Errorf("scene %d display name=%q, want %q", i, scenes[i].DisplayName, w)
		}
	}
}

func TestRawFileURLAndLocalFilePath(t *testing.T) {
	dl := NewDownloader(t.TempDir())

	u, err := dl.RawFileURL(
		"https://github.com/owner/omarchy-test-theme.git/",
		"abc123",
		"backgrounds/Atelier Estuary — dawn.webp",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "https://raw.githubusercontent.com/owner/omarchy-test-theme/abc123/backgrounds/Atelier%20Estuary%20%E2%80%94%20dawn.webp"
	if u != want {
		t.Fatalf("url=%q, want %q", u, want)
	}

	if _, err := dl.RawFileURL("https://github.com/owner/repo", "abc123", "backgrounds/../secret.txt"); err == nil {
		t.Fatal("expected traversal error for RawFileURL")
	}
	if _, err := dl.RawFileURL("https://github.com/owner/repo", "../bad", "colors.toml"); err == nil {
		t.Fatal("expected traversal error for commit")
	}
	if _, err := dl.RawFileURL("https://example.com/owner/repo", "abc123", "colors.toml"); err == nil {
		t.Fatal("expected host error for non-github repo")
	}

	if _, err := dl.LocalFilePath("sumi", "abc123", "../../etc/passwd"); err == nil {
		t.Fatal("expected traversal error for LocalFilePath")
	}
	if _, err := dl.LocalFilePath("../sumi", "abc123", "colors.toml"); err == nil {
		t.Fatal("expected traversal error for slug")
	}
	if _, err := dl.LocalFilePath("sumi", "abc123", "/abs/path"); err == nil {
		t.Fatal("expected error for absolute relPath")
	}
}

func TestResolveEffectiveMode(t *testing.T) {
	both := Scene{HasStill: true, HasIntro: true, HasLoop: true}
	introOnly := Scene{HasStill: true, HasIntro: true}
	loopOnly := Scene{HasStill: true, HasLoop: true}
	directOnly := Scene{HasDirectVideo: true, HasLoop: true}
	stillOnly := Scene{HasStill: true}

	cases := []struct {
		name  string
		scene Scene
		req   string
		want  string
	}{
		{"both auto", both, "auto", "intro+loop"},
		{"both loop", both, "loop", "loop"},
		{"both intro", both, "intro", "intro"},
		{"both static", both, "static", "static"},
		{"intro auto", introOnly, "auto", "intro"},
		{"intro req intro+loop", introOnly, "intro+loop", "intro"},
		{"intro req loop", introOnly, "loop", "static"},
		{"loop auto", loopOnly, "auto", "loop"},
		{"loop req intro+loop", loopOnly, "intro+loop", "loop"},
		{"loop req intro", loopOnly, "intro", "static"},
		{"direct auto", directOnly, "auto", "loop"},
		{"still auto", stillOnly, "auto", "static"},
		{"still intro+loop", stillOnly, "intro+loop", "static"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ResolveEffectiveMode(tc.scene, tc.req); got != tc.want {
				t.Fatalf("ResolveEffectiveMode(%q)=%q, want %q", tc.req, got, tc.want)
			}
		})
	}
}

func TestFilesForScene(t *testing.T) {
	theme := CatalogTheme{
		Slug:           "sumi",
		InstalledFiles: []string{"colors.toml", "light.mode", "alacritty.toml"},
	}
	scene := Scene{
		Stem:      "1-gravity",
		StillPath: "backgrounds/1-gravity.webp",
		IntroPath: "backgrounds/intros/1-gravity.mp4",
		LoopPath:  "backgrounds/loops/1-gravity.mp4",
		HasStill:  true,
		HasIntro:  true,
		HasLoop:   true,
	}

	got := FilesForScene(theme, scene, "auto")
	want := []string{
		"colors.toml",
		"light.mode",
		"backgrounds/1-gravity.webp",
		"backgrounds/intros/1-gravity.mp4",
		"backgrounds/loops/1-gravity.mp4",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("files=%v, want %v", got, want)
	}

	legacy := CatalogTheme{Slug: "archwave", InstalledFiles: []string{"alacritty.toml"}}
	still := Scene{Stem: "0-glow", StillPath: "backgrounds/0-glow.jpg", HasStill: true}
	gotLegacy := FilesForScene(legacy, still, "auto")
	wantLegacy := []string{"alacritty.toml", "backgrounds/0-glow.jpg"}
	if !reflect.DeepEqual(gotLegacy, wantLegacy) {
		t.Fatalf("legacy files=%v, want %v", gotLegacy, wantLegacy)
	}
}

func TestClientFetch_FreshSHAHitAndOfflineFallback(t *testing.T) {
	cat := Catalog{
		SchemaVersion: 1,
		GeneratedAt:   "2026-12-21T00:00:00Z",
		Themes: []CatalogTheme{
			{
				Slug:           "narnia",
				Name:           "Narnia",
				Backgrounds:    BackgroundSummary{Count: 1, HasVideo: false},
				InstalledFiles: []string{"backgrounds/1-lantern.webp", "backgrounds/intros/1-lantern.mp4"},
			},
		},
	}
	payload, err := json.Marshal(cat)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	shaText := hex.EncodeToString(sum[:]) + "  catalog.json\n"

	var catalogHits atomic.Int32
	var shaHits atomic.Int32
	var serveFail atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if serveFail.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		switch r.URL.Path {
		case "/catalog.json":
			catalogHits.Add(1)
			_, _ = w.Write(payload)
		case "/catalog.json.sha256":
			shaHits.Add(1)
			_, _ = w.Write([]byte(shaText))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cacheDir := t.TempDir()
	client := NewClient(cacheDir)
	client.CatalogURL = srv.URL + "/catalog.json"
	client.SHA256URL = srv.URL + "/catalog.json.sha256"
	client.TTL = 50 * time.Millisecond

	// 1. Fresh download.
	got, _, fromCache, err := client.Fetch(context.Background(), false)
	if err != nil {
		t.Fatalf("fresh fetch failed: %v", err)
	}
	if fromCache {
		t.Fatal("expected fromCache=false on first fetch")
	}
	if !got.Themes[0].HasAnyVideo || !got.Themes[0].HasIntro {
		t.Fatalf("expected derived fields populated on fetch: %+v", got.Themes[0])
	}
	if catalogHits.Load() != 1 {
		t.Fatalf("expected 1 catalog hit, got %d", catalogHits.Load())
	}

	// 2. Within TTL -> served from cache without HTTP hits.
	_, _, fromCache, err = client.Fetch(context.Background(), false)
	if err != nil || !fromCache {
		t.Fatalf("expected cache hit within TTL, fromCache=%v err=%v", fromCache, err)
	}
	if shaHits.Load() != 0 || catalogHits.Load() != 1 {
		t.Fatalf("unexpected HTTP hits within TTL: sha=%d cat=%d", shaHits.Load(), catalogHits.Load())
	}

	// 3. Forced refresh -> SHA matches, avoids catalog re-download.
	_, _, fromCache, err = client.Fetch(context.Background(), true)
	if err != nil || !fromCache {
		t.Fatalf("expected SHA cache hit, fromCache=%v err=%v", fromCache, err)
	}
	if shaHits.Load() != 1 || catalogHits.Load() != 1 {
		t.Fatalf("expected 1 sha hit and 1 catalog hit, got sha=%d cat=%d", shaHits.Load(), catalogHits.Load())
	}

	// 4. Offline/503 fallback returns cached catalog.
	serveFail.Store(true)
	fallback, _, fromCache, err := client.Fetch(context.Background(), true)
	if err != nil || !fromCache || len(fallback.Themes) != 1 {
		t.Fatalf("expected offline fallback, fromCache=%v err=%v len=%d", fromCache, err, len(fallback.Themes))
	}
}

func TestDownloaderDownloadScene_ProgressAndCacheSkip(t *testing.T) {
	files := map[string]string{
		"/owner/omarchy-sumi-theme/deadbeef/colors.toml":                      "accent = \"#ff0000\"\n",
		"/owner/omarchy-sumi-theme/deadbeef/backgrounds/1-gravity.webp":       "fake-webp-bytes",
		"/owner/omarchy-sumi-theme/deadbeef/backgrounds/intros/1-gravity.mp4": "fake-intro-mp4",
		"/owner/omarchy-sumi-theme/deadbeef/backgrounds/loops/1-gravity.mp4":  "fake-loop-mp4-data",
	}

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		data, ok := files[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(data))
	}))
	defer srv.Close()

	dl := NewDownloader(t.TempDir())
	dl.RawBaseURL = srv.URL

	theme := CatalogTheme{
		Slug:   "sumi",
		Repo:   "https://github.com/owner/omarchy-sumi-theme",
		Commit: "deadbeef",
		InstalledFiles: []string{
			"colors.toml",
			"backgrounds/1-gravity.webp",
			"backgrounds/intros/1-gravity.mp4",
			"backgrounds/loops/1-gravity.mp4",
		},
	}
	PopulateDerived(&theme)

	var progressCalls int
	paths, err := dl.DownloadScene(context.Background(), theme, theme.Scenes[0], "auto", func(file string, done, total int64, idx, count int) {
		progressCalls++
	})
	if err != nil {
		t.Fatalf("DownloadScene failed: %v", err)
	}
	if progressCalls == 0 {
		t.Fatal("expected progress callbacks")
	}
	if paths.ResolvedMode != "intro+loop" {
		t.Fatalf("ResolvedMode=%q, want intro+loop", paths.ResolvedMode)
	}
	if hits.Load() != 4 {
		t.Fatalf("expected 4 HTTP requests, got %d", hits.Load())
	}

	stillOK, introOK, loopOK := dl.SceneDownloaded(theme, theme.Scenes[0])
	if !stillOK || !introOK || !loopOK {
		t.Fatalf("expected all scene assets downloaded, got still=%v intro=%v loop=%v", stillOK, introOK, loopOK)
	}

	// Second call skips already downloaded non-empty files.
	if _, err := dl.DownloadScene(context.Background(), theme, theme.Scenes[0], "auto", nil); err != nil {
		t.Fatalf("second DownloadScene failed: %v", err)
	}
	if hits.Load() != 4 {
		t.Fatalf("expected cache skip (still 4 HTTP requests), got %d", hits.Load())
	}

	// Verify InstalledSlugs, CacheStats, and ClearCache.
	slugs := dl.InstalledSlugs()
	if !slugs["sumi"] {
		t.Fatalf("expected sumi in InstalledSlugs: %v", slugs)
	}
	bytes, themeCount, fileCount := dl.CacheStats()
	if bytes <= 0 || themeCount != 1 || fileCount != 4 {
		t.Fatalf("unexpected CacheStats: bytes=%d themes=%d files=%d", bytes, themeCount, fileCount)
	}

	// Create a second cached theme directory and verify ClearCache(keepSlug).
	otherFile := filepath.Join(dl.ThemesDir, "other", "abc", "colors.toml")
	if err := os.MkdirAll(filepath.Dir(otherFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(otherFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := dl.ClearCache("sumi"); err != nil {
		t.Fatalf("ClearCache(sumi) failed: %v", err)
	}
	if slugs := dl.InstalledSlugs(); !slugs["sumi"] || slugs["other"] {
		t.Fatalf("expected only sumi kept, got %v", slugs)
	}
	if _, err := os.Stat(strings.TrimSuffix(paths.StillPath, ".part")); err != nil {
		t.Fatalf("expected still file preserved: %v", err)
	}
	if err := dl.ClearCache(""); err != nil {
		t.Fatalf("ClearCache all failed: %v", err)
	}
	if len(dl.InstalledSlugs()) != 0 {
		t.Fatalf("expected empty cache after ClearCache(\"\")")
	}
}
