package catalog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const defaultRawBaseURL = "https://raw.githubusercontent.com"

// ProgressFunc reports per-file download progress.
type ProgressFunc func(file string, bytesDone, bytesTotal int64, fileIdx, fileCount int)

// Downloader fetches theme files and media assets pinned to a commit SHA.
type Downloader struct {
	ThemesDir  string
	HTTPClient *http.Client
	RawBaseURL string
}

// NewDownloader creates a Downloader writing theme assets under themesDir.
func NewDownloader(themesDir string) *Downloader {
	return &Downloader{
		ThemesDir:  themesDir,
		HTTPClient: &http.Client{Timeout: 5 * time.Minute},
		RawBaseURL: defaultRawBaseURL,
	}
}

func (d *Downloader) httpClient() *http.Client {
	if d.HTTPClient != nil {
		return d.HTTPClient
	}
	return &http.Client{Timeout: 5 * time.Minute}
}

func (d *Downloader) rawBaseURL() string {
	if d.RawBaseURL != "" {
		return strings.TrimRight(d.RawBaseURL, "/")
	}
	return defaultRawBaseURL
}

// ThemeDir returns the local directory for a theme pinned to a commit.
func (d *Downloader) ThemeDir(slug, commit string) string {
	if commit == "" {
		commit = "default"
	}
	return filepath.Join(d.ThemesDir, slug, commit)
}

// RawFileURL builds the commit-pinned raw download URL for a theme repository file.
// It handles https://github.com/<owner>/<repo> (trimming trailing "/" or ".git"),
// escapes each path segment while preserving "/", and rejects path traversal.
func (d *Downloader) RawFileURL(repoURL, commit, relPath string) (string, error) {
	if err := validateSingleSegment(commit, "commit"); err != nil {
		return "", err
	}
	segments, err := validateRelPath(relPath)
	if err != nil {
		return "", err
	}

	u, err := url.Parse(strings.TrimSpace(repoURL))
	if err != nil {
		return "", fmt.Errorf("invalid repo URL %q: %w", repoURL, err)
	}
	if !strings.EqualFold(u.Scheme, "https") && !strings.EqualFold(u.Scheme, "http") {
		return "", fmt.Errorf("unsupported repo URL scheme %q", u.Scheme)
	}
	if !strings.EqualFold(u.Host, "github.com") {
		return "", fmt.Errorf("unsupported repo host %q (expected github.com)", u.Host)
	}

	cleaned := strings.TrimSuffix(strings.TrimRight(u.Path, "/"), ".git")
	cleaned = strings.TrimLeft(cleaned, "/")
	parts := strings.Split(cleaned, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", fmt.Errorf("repo URL must be https://github.com/<owner>/<repo>, got %q", repoURL)
	}
	owner, repo := parts[0], parts[1]

	escaped := make([]string, len(segments))
	for i, seg := range segments {
		escaped[i] = url.PathEscape(seg)
	}

	return fmt.Sprintf("%s/%s/%s/%s/%s",
		d.rawBaseURL(),
		url.PathEscape(owner),
		url.PathEscape(repo),
		url.PathEscape(commit),
		strings.Join(escaped, "/"),
	), nil
}

// LocalFilePath resolves a theme-relative file path inside ThemesDir, rejecting traversal.
func (d *Downloader) LocalFilePath(slug, commit, relPath string) (string, error) {
	if err := validateSingleSegment(slug, "slug"); err != nil {
		return "", err
	}
	if commit == "" {
		commit = "default"
	}
	if err := validateSingleSegment(commit, "commit"); err != nil {
		return "", err
	}
	segments, err := validateRelPath(relPath)
	if err != nil {
		return "", err
	}

	base := filepath.Clean(d.ThemeDir(slug, commit))
	elems := append([]string{base}, segments...)
	target := filepath.Clean(filepath.Join(elems...))

	rel, err := filepath.Rel(base, target)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path traversal rejected for %q", relPath)
	}
	return target, nil
}

// DownloadFiles downloads the specified theme-relative files atomically, skipping
// already-downloaded non-empty files and invoking onProgress when provided.
func (d *Downloader) DownloadFiles(ctx context.Context, theme CatalogTheme, relPaths []string, onProgress ProgressFunc) error {
	unique := dedupeNonEmpty(relPaths)
	if len(unique) == 0 {
		return nil
	}

	for i, relPath := range unique {
		localPath, err := d.LocalFilePath(theme.Slug, theme.Commit, relPath)
		if err != nil {
			return err
		}

		if info, statErr := os.Stat(localPath); statErr == nil && info.Mode().IsRegular() && info.Size() > 0 {
			if onProgress != nil {
				onProgress(relPath, info.Size(), info.Size(), i, len(unique))
			}
			continue
		}

		rawURL, err := d.RawFileURL(theme.Repo, theme.Commit, relPath)
		if err != nil {
			return err
		}

		if err := os.MkdirAll(filepath.Dir(localPath), 0o755); err != nil {
			return fmt.Errorf("create dir for %s: %w", relPath, err)
		}

		if err := d.downloadOne(ctx, rawURL, localPath, relPath, i, len(unique), onProgress); err != nil {
			return err
		}
	}
	return nil
}

func (d *Downloader) downloadOne(
	ctx context.Context,
	rawURL, localPath, relPath string,
	fileIdx, fileCount int,
	onProgress ProgressFunc,
) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	resp, err := d.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("download %s: %w", relPath, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s returned HTTP %d", relPath, resp.StatusCode)
	}

	tmp := localPath + ".part"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("create temp file for %s: %w", relPath, err)
	}

	total := resp.ContentLength
	var done int64
	buf := make([]byte, 32*1024)
	var lastReport time.Time

	cleanup := func() {
		_ = f.Close()
		_ = os.Remove(tmp)
	}

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := f.Write(buf[:n]); wErr != nil {
				cleanup()
				return fmt.Errorf("write %s: %w", relPath, wErr)
			}
			done += int64(n)
			if onProgress != nil && (time.Since(lastReport) >= 50*time.Millisecond || readErr == io.EOF) {
				onProgress(relPath, done, total, fileIdx, fileCount)
				lastReport = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			cleanup()
			return fmt.Errorf("read %s: %w", relPath, readErr)
		}
	}

	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("close %s: %w", relPath, err)
	}
	if err := os.Rename(tmp, localPath); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("commit %s: %w", relPath, err)
	}
	if onProgress != nil && (done == 0 || lastReport.IsZero()) {
		onProgress(relPath, done, total, fileIdx, fileCount)
	}
	return nil
}

// ResolveEffectiveMode maps a requested playback mode ("auto", "intro+loop", "loop",
// "intro", "static") onto the best supported mode for scene.
func ResolveEffectiveMode(scene Scene, requestedMode string) string {
	hasIntro := scene.HasIntro
	hasLoop := scene.HasLoop || scene.HasDirectVideo

	switch strings.ToLower(strings.TrimSpace(requestedMode)) {
	case "", "auto":
		switch {
		case hasIntro && hasLoop:
			return "intro+loop"
		case hasLoop:
			return "loop"
		case hasIntro:
			return "intro"
		default:
			return "static"
		}
	case "intro+loop":
		switch {
		case hasIntro && hasLoop:
			return "intro+loop"
		case hasLoop:
			return "loop"
		case hasIntro:
			return "intro"
		default:
			return "static"
		}
	case "loop":
		if hasLoop {
			return "loop"
		}
		return "static"
	case "intro":
		if hasIntro {
			return "intro"
		}
		return "static"
	case "static":
		return "static"
	default:
		return ResolveEffectiveMode(scene, "auto")
	}
}

// FilesForScene lists the theme-relative files required to apply scene in mode,
// including palette metadata and the still image (when present) for Lock Screen/fallback sync.
func FilesForScene(theme CatalogTheme, scene Scene, mode string) []string {
	var files []string
	if hasInstalledFile(theme, "colors.toml") {
		files = append(files, "colors.toml")
	} else if hasInstalledFile(theme, "alacritty.toml") {
		files = append(files, "alacritty.toml")
	}
	if hasInstalledFile(theme, "light.mode") {
		files = append(files, "light.mode")
	}

	if scene.StillPath != "" {
		files = append(files, scene.StillPath)
	}

	effective := ResolveEffectiveMode(scene, mode)
	loopRel := sceneLoopRelPath(scene)

	switch effective {
	case "intro+loop":
		if scene.IntroPath != "" {
			files = append(files, scene.IntroPath)
		}
		if loopRel != "" {
			files = append(files, loopRel)
		}
	case "loop":
		if loopRel != "" {
			files = append(files, loopRel)
		}
	case "intro":
		if scene.IntroPath != "" {
			files = append(files, scene.IntroPath)
		}
	}

	return dedupeNonEmpty(files)
}

// DownloadScene downloads all assets required for scene in mode and returns their local paths.
func (d *Downloader) DownloadScene(ctx context.Context, theme CatalogTheme, scene Scene, mode string, onProgress ProgressFunc) (ScenePaths, error) {
	effective := ResolveEffectiveMode(scene, mode)
	files := FilesForScene(theme, scene, effective)

	if err := d.DownloadFiles(ctx, theme, files, onProgress); err != nil {
		return ScenePaths{}, err
	}

	paths := ScenePaths{
		ThemeDir:     d.ThemeDir(theme.Slug, theme.Commit),
		ResolvedMode: effective,
	}

	var err error
	if scene.StillPath != "" {
		if paths.StillPath, err = d.LocalFilePath(theme.Slug, theme.Commit, scene.StillPath); err != nil {
			return ScenePaths{}, err
		}
	}
	if (effective == "intro" || effective == "intro+loop") && scene.IntroPath != "" {
		if paths.IntroPath, err = d.LocalFilePath(theme.Slug, theme.Commit, scene.IntroPath); err != nil {
			return ScenePaths{}, err
		}
	}
	if effective == "loop" || effective == "intro+loop" {
		if loopRel := sceneLoopRelPath(scene); loopRel != "" {
			if paths.LoopPath, err = d.LocalFilePath(theme.Slug, theme.Commit, loopRel); err != nil {
				return ScenePaths{}, err
			}
		}
	}

	return paths, nil
}

// DownloadAllScenes downloads metadata and all scene media files for theme.
func (d *Downloader) DownloadAllScenes(ctx context.Context, theme CatalogTheme, onProgress ProgressFunc) error {
	var files []string
	if hasInstalledFile(theme, "colors.toml") {
		files = append(files, "colors.toml")
	} else if hasInstalledFile(theme, "alacritty.toml") {
		files = append(files, "alacritty.toml")
	}
	if hasInstalledFile(theme, "light.mode") {
		files = append(files, "light.mode")
	}

	scenes := theme.Scenes
	if len(scenes) == 0 {
		scenes = ExtractScenes(theme.InstalledFiles)
	}
	for _, s := range scenes {
		files = append(files, s.StillPath, s.IntroPath, s.LoopPath, s.DirectVideoPath)
	}
	return d.DownloadFiles(ctx, theme, files, onProgress)
}

// SceneDownloaded reports whether a scene's still, intro, and loop/direct video assets
// exist locally as non-empty files.
func (d *Downloader) SceneDownloaded(theme CatalogTheme, scene Scene) (stillOK, introOK, loopOK bool) {
	if scene.StillPath != "" {
		if p, err := d.LocalFilePath(theme.Slug, theme.Commit, scene.StillPath); err == nil {
			stillOK = fileExistsNonEmpty(p)
		}
	}
	if scene.IntroPath != "" {
		if p, err := d.LocalFilePath(theme.Slug, theme.Commit, scene.IntroPath); err == nil {
			introOK = fileExistsNonEmpty(p)
		}
	}
	if loopRel := sceneLoopRelPath(scene); loopRel != "" {
		if p, err := d.LocalFilePath(theme.Slug, theme.Commit, loopRel); err == nil {
			loopOK = fileExistsNonEmpty(p)
		}
	}
	return stillOK, introOK, loopOK
}

// InstalledSlugs returns the set of theme slugs with at least one downloaded non-empty file.
func (d *Downloader) InstalledSlugs() map[string]bool {
	slugs := make(map[string]bool)
	entries, err := os.ReadDir(d.ThemesDir)
	if err != nil {
		return slugs
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		dir := filepath.Join(d.ThemesDir, entry.Name())
		if dirHasFile(dir) {
			slugs[entry.Name()] = true
		}
	}
	return slugs
}

// CacheStats returns total downloaded bytes, theme count, and regular file count under ThemesDir.
func (d *Downloader) CacheStats() (bytes int64, themeCount int, fileCount int) {
	entries, err := os.ReadDir(d.ThemesDir)
	if err != nil {
		return 0, 0, 0
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		hasThemeFile := false
		slugDir := filepath.Join(d.ThemesDir, entry.Name())
		_ = filepath.WalkDir(slugDir, func(path string, de fs.DirEntry, err error) error {
			if err != nil || de.IsDir() || strings.HasSuffix(de.Name(), ".part") {
				return nil
			}
			info, err := de.Info()
			if err != nil || !info.Mode().IsRegular() {
				return nil
			}
			bytes += info.Size()
			fileCount++
			if info.Size() > 0 {
				hasThemeFile = true
			}
			return nil
		})
		if hasThemeFile {
			themeCount++
		}
	}
	return bytes, themeCount, fileCount
}

// ClearCache removes cached theme directories, optionally keeping keepSlug.
func (d *Downloader) ClearCache(keepSlug string) error {
	entries, err := os.ReadDir(d.ThemesDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if keepSlug != "" && entry.Name() == keepSlug {
			continue
		}
		if err := os.RemoveAll(filepath.Join(d.ThemesDir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func sceneLoopRelPath(scene Scene) string {
	if scene.LoopPath != "" {
		return scene.LoopPath
	}
	return scene.DirectVideoPath
}

func hasInstalledFile(theme CatalogTheme, name string) bool {
	for _, f := range theme.InstalledFiles {
		if f == name {
			return true
		}
	}
	return false
}

func dedupeNonEmpty(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func fileExistsNonEmpty(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}

func dirHasFile(dir string) bool {
	found := false
	_ = filepath.WalkDir(dir, func(path string, de fs.DirEntry, err error) error {
		if err != nil || de.IsDir() || strings.HasSuffix(de.Name(), ".part") {
			return nil
		}
		info, err := de.Info()
		if err == nil && info.Mode().IsRegular() && info.Size() > 0 {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found
}

func validateSingleSegment(seg, label string) error {
	if seg == "" {
		return fmt.Errorf("%s must not be empty", label)
	}
	if seg == "." || seg == ".." {
		return fmt.Errorf("invalid %s %q", label, seg)
	}
	if strings.ContainsAny(seg, "/\\\x00") {
		return fmt.Errorf("invalid %s %q: must not contain path separators", label, seg)
	}
	return nil
}

func validateRelPath(relPath string) ([]string, error) {
	if relPath == "" {
		return nil, errors.New("relative path must not be empty")
	}
	if strings.HasPrefix(relPath, "/") || strings.ContainsAny(relPath, "\\\x00") {
		return nil, fmt.Errorf("invalid relative path %q", relPath)
	}
	segments := strings.Split(relPath, "/")
	for _, seg := range segments {
		if seg == "" || seg == "." || seg == ".." {
			return nil, fmt.Errorf("invalid relative path segment %q in %q", seg, relPath)
		}
	}
	return segments, nil
}
