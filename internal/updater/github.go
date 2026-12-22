package updater

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	// DefaultRepository is the public GitHub release mirror for Omarchy Themes for Mac.
	DefaultRepository = "crueber/apple-omarchy-themes"
	// DefaultAPIBaseURL is the GitHub REST API base URL.
	DefaultAPIBaseURL = "https://api.github.com"

	githubAPIVersion    = "2022-11-28"
	maxChecksumsSize    = 1 << 20 // 1 MiB
	maxReleaseJSONSize  = 4 << 20 // 4 MiB
	maxErrorBodySnippet = 256
	progressMinInterval = 100 * time.Millisecond
)

// Release describes a GitHub release selected for updating the app.
type Release struct {
	Version     string
	TagName     string
	Name        string
	Notes       string
	HTMLURL     string
	PublishedAt string
	AssetName   string
	AssetURL    string
	AssetSize   int64
	SHA256      []byte
}

type githubRelease struct {
	TagName     string        `json:"tag_name"`
	Name        string        `json:"name"`
	Body        string        `json:"body"`
	HTMLURL     string        `json:"html_url"`
	PublishedAt string        `json:"published_at"`
	Draft       bool          `json:"draft"`
	Prerelease  bool          `json:"prerelease"`
	Assets      []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	URL                string `json:"url"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

// FetchLatestRelease queries GitHub's latest release endpoint, selects the macOS
// zip asset, fetches SHA256SUMS, and returns the verified release metadata.
// Returns (nil, nil) on HTTP 404 or when the latest release is a draft or prerelease.
func FetchLatestRelease(ctx context.Context, client *http.Client, apiBase, repo, currentVersion string) (*Release, error) {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	base := strings.TrimRight(strings.TrimSpace(apiBase), "/")
	if base == "" {
		base = DefaultAPIBaseURL
	}
	repository := strings.Trim(strings.TrimSpace(repo), "/")
	if repository == "" {
		repository = DefaultRepository
	}
	uaVersion := strings.TrimSpace(currentVersion)
	if uaVersion == "" {
		uaVersion = "dev"
	}

	endpoint := fmt.Sprintf("%s/repos/%s/releases/latest", base, repository)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build release request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", githubAPIVersion)
	req.Header.Set("User-Agent", "Omarchy-Themes-for-Mac/"+uaVersion)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch latest release: %w", err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, nil
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		return nil, fmt.Errorf("GitHub API rate limit exceeded (HTTP %d)", resp.StatusCode)
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		snippet := readBodySnippet(resp.Body, maxErrorBodySnippet)
		if snippet != "" {
			return nil, fmt.Errorf("GitHub API returned HTTP %d: %s", resp.StatusCode, snippet)
		}
		return nil, fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReleaseJSONSize+1))
	if err != nil {
		return nil, fmt.Errorf("read release response: %w", err)
	}
	if len(body) > maxReleaseJSONSize {
		return nil, errors.New("release response exceeds size limit")
	}

	var payload githubRelease
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode release JSON: %w", err)
	}

	if payload.Draft || payload.Prerelease {
		return nil, nil
	}

	zipAsset, ok := selectZipAsset(payload.Assets)
	if !ok {
		return nil, errors.New("release does not contain a macOS .zip asset")
	}
	assetURL := assetDownloadURL(zipAsset)
	if assetURL == "" {
		return nil, fmt.Errorf("selected asset %q has no download URL", zipAsset.Name)
	}

	sumsAsset, ok := findAssetExact(payload.Assets, "SHA256SUMS")
	if !ok {
		return nil, errors.New("release is missing required SHA256SUMS asset")
	}
	sumsURL := assetDownloadURL(sumsAsset)
	if sumsURL == "" {
		return nil, errors.New("SHA256SUMS asset has no download URL")
	}

	digest, err := fetchExpectedSHA256(ctx, client, sumsURL, zipAsset.Name, uaVersion)
	if err != nil {
		return nil, err
	}

	version := strings.TrimPrefix(strings.TrimSpace(payload.TagName), "v")
	return &Release{
		Version:     version,
		TagName:     payload.TagName,
		Name:        payload.Name,
		Notes:       payload.Body,
		HTMLURL:     payload.HTMLURL,
		PublishedAt: payload.PublishedAt,
		AssetName:   zipAsset.Name,
		AssetURL:    assetURL,
		AssetSize:   zipAsset.Size,
		SHA256:      digest,
	}, nil
}

// DownloadAndVerify streams downloadURL into dstPath while computing its SHA-256
// digest and comparing it in constant time against expectedSHA256.
// Enforces HTTPS on the initial URL and all redirects unless allowHTTP is true.
func DownloadAndVerify(
	ctx context.Context,
	client *http.Client,
	downloadURL string,
	expectedSHA256 []byte,
	dstPath string,
	expectedSize int64,
	allowHTTP bool,
	onProgress func(written, total int64),
) error {
	if len(expectedSHA256) != sha256.Size {
		return fmt.Errorf("invalid expected SHA-256 length: got %d, want %d", len(expectedSHA256), sha256.Size)
	}
	if err := validateDownloadURL(downloadURL, allowHTTP); err != nil {
		return err
	}

	dlClient := cloneClientWithSchemeCheck(client, allowHTTP)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return fmt.Errorf("build download request: %w", err)
	}
	req.Header.Set("Accept", "application/octet-stream")
	req.Header.Set("User-Agent", "Omarchy-Themes-for-Mac")

	resp, err := dlClient.Do(req)
	if err != nil {
		return fmt.Errorf("download update: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := readBodySnippet(resp.Body, maxErrorBodySnippet)
		if snippet != "" {
			return fmt.Errorf("download returned HTTP %d: %s", resp.StatusCode, snippet)
		}
		return fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}

	total := expectedSize
	if total <= 0 && resp.ContentLength > 0 {
		total = resp.ContentLength
	}

	f, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("create destination file: %w", err)
	}
	success := false
	defer func() {
		if !success {
			_ = f.Close()
			_ = os.Remove(dstPath)
		}
	}()

	hasher := sha256.New()
	buf := make([]byte, 32*1024)
	var written int64
	lastReport := time.Time{}

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			if _, writeErr := f.Write(chunk); writeErr != nil {
				return fmt.Errorf("write update file: %w", writeErr)
			}
			hasher.Write(chunk)
			written += int64(n)

			if onProgress != nil {
				now := time.Now()
				if lastReport.IsZero() || now.Sub(lastReport) >= progressMinInterval {
					lastReport = now
					onProgress(written, total)
				}
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return fmt.Errorf("read update stream: %w", readErr)
		}
	}

	if err := f.Close(); err != nil {
		return fmt.Errorf("close update file: %w", err)
	}

	if expectedSize > 0 && written != expectedSize {
		_ = os.Remove(dstPath)
		return fmt.Errorf("downloaded size mismatch: got %d bytes, want %d bytes", written, expectedSize)
	}

	sum := hasher.Sum(nil)
	if subtle.ConstantTimeCompare(sum, expectedSHA256) != 1 {
		_ = os.Remove(dstPath)
		return fmt.Errorf("SHA-256 checksum mismatch for downloaded asset")
	}

	success = true
	if onProgress != nil {
		onProgress(written, total)
	}
	return nil
}

func selectZipAsset(assets []githubAsset) (githubAsset, bool) {
	var fallback githubAsset
	hasFallback := false

	for _, a := range assets {
		lower := strings.ToLower(a.Name)
		if !strings.HasSuffix(lower, ".zip") {
			continue
		}
		if isSidecarZipName(lower) {
			continue
		}
		if strings.HasSuffix(lower, "-universal.zip") {
			return a, true
		}
		if !hasFallback {
			fallback = a
			hasFallback = true
		}
	}
	return fallback, hasFallback
}

func isSidecarZipName(lower string) bool {
	for _, marker := range []string{".sig", ".asc", ".sha256", ".sha512", "checksums"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func findAssetExact(assets []githubAsset, name string) (githubAsset, bool) {
	for _, a := range assets {
		if a.Name == name {
			return a, true
		}
	}
	return githubAsset{}, false
}

func assetDownloadURL(a githubAsset) string {
	if u := strings.TrimSpace(a.BrowserDownloadURL); u != "" {
		return u
	}
	return strings.TrimSpace(a.URL)
}

func fetchExpectedSHA256(ctx context.Context, client *http.Client, sumsURL, assetName, uaVersion string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sumsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build SHA256SUMS request: %w", err)
	}
	req.Header.Set("Accept", "application/octet-stream")
	req.Header.Set("User-Agent", "Omarchy-Themes-for-Mac/"+uaVersion)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch SHA256SUMS: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := readBodySnippet(resp.Body, maxErrorBodySnippet)
		if snippet != "" {
			return nil, fmt.Errorf("SHA256SUMS fetch returned HTTP %d: %s", resp.StatusCode, snippet)
		}
		return nil, fmt.Errorf("SHA256SUMS fetch returned HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxChecksumsSize+1))
	if err != nil {
		return nil, fmt.Errorf("read SHA256SUMS: %w", err)
	}
	if len(data) > maxChecksumsSize {
		return nil, errors.New("SHA256SUMS exceeds 1 MiB limit")
	}

	return parseSHA256Sums(data, assetName)
}

func parseSHA256Sums(data []byte, assetName string) ([]byte, error) {
	var found []byte
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 4096), maxChecksumsSize+1)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Split digest from filename on first ASCII whitespace.
		sepIdx := strings.IndexAny(line, " \t")
		if sepIdx < 0 {
			continue
		}
		hexPart := line[:sepIdx]
		namePart := strings.TrimSpace(line[sepIdx+1:])
		// Tolerate binary-mode marker "*" and leading "./".
		namePart = strings.TrimPrefix(namePart, "*")
		namePart = strings.TrimPrefix(namePart, "./")

		if namePart != assetName {
			continue
		}
		if len(hexPart) != 64 {
			return nil, fmt.Errorf("malformed SHA-256 digest length for %q: got %d hex chars", assetName, len(hexPart))
		}
		digest, err := hex.DecodeString(hexPart)
		if err != nil || len(digest) != sha256.Size {
			return nil, fmt.Errorf("malformed SHA-256 digest for %q", assetName)
		}
		if found != nil && subtle.ConstantTimeCompare(found, digest) != 1 {
			return nil, fmt.Errorf("conflicting SHA-256 entries for %q in SHA256SUMS", assetName)
		}
		found = digest
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan SHA256SUMS: %w", err)
	}
	if found == nil {
		return nil, fmt.Errorf("SHA256SUMS does not contain an entry for %q", assetName)
	}
	return found, nil
}

func validateDownloadURL(rawURL string, allowHTTP bool) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid download URL: %w", err)
	}
	if parsed.Host == "" {
		return errors.New("download URL missing host")
	}
	switch strings.ToLower(parsed.Scheme) {
	case "https":
		return nil
	case "http":
		if allowHTTP {
			return nil
		}
		return errors.New("refusing insecure HTTP download URL")
	default:
		return fmt.Errorf("unsupported download URL scheme %q", parsed.Scheme)
	}
}

func cloneClientWithSchemeCheck(base *http.Client, allowHTTP bool) *http.Client {
	var c http.Client
	if base != nil {
		c = *base
	} else {
		c = http.Client{}
	}
	prev := c.CheckRedirect
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if err := validateDownloadURL(req.URL.String(), allowHTTP); err != nil {
			return err
		}
		if prev != nil {
			return prev(req, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	return &c
}

func readBodySnippet(r io.Reader, limit int) string {
	b, err := io.ReadAll(io.LimitReader(r, int64(limit)))
	if err != nil || len(b) == 0 {
		return ""
	}
	return strings.TrimSpace(string(b))
}
