package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	CatalogURL       = "https://cdn.themes.omarchy.org/v1/catalog.json"
	CatalogSHA256URL = "https://cdn.themes.omarchy.org/v1/catalog.json.sha256"
	DefaultTTL       = 30 * time.Minute

	catalogFileName   = "catalog.json"
	catalogSHAName    = "catalog.sha256"
	defaultSHATimeout = 5 * time.Second
)

// Client fetches, validates, and caches the Omarchy theme registry catalog.
type Client struct {
	CacheDir   string
	HTTPClient *http.Client
	CatalogURL string
	SHA256URL  string
	TTL        time.Duration
}

// NewClient creates a catalog Client using the default registry URLs and TTL.
func NewClient(cacheDir string) *Client {
	return &Client{
		CacheDir:   cacheDir,
		HTTPClient: &http.Client{Timeout: 30 * time.Second},
		CatalogURL: CatalogURL,
		SHA256URL:  CatalogSHA256URL,
		TTL:        DefaultTTL,
	}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func (c *Client) catalogURL() string {
	if c.CatalogURL != "" {
		return c.CatalogURL
	}
	return CatalogURL
}

func (c *Client) sha256URL() string {
	if c.SHA256URL != "" {
		return c.SHA256URL
	}
	return CatalogSHA256URL
}

func (c *Client) ttl() time.Duration {
	if c.TTL > 0 {
		return c.TTL
	}
	return DefaultTTL
}

// Fetch returns (catalog, fetchedAt, fromCache, err).
// It serves from cache when fresh, checks the remote SHA-256 before re-downloading,
// writes updates atomically, and falls back to cached data on network errors.
func (c *Client) Fetch(ctx context.Context, forceRefresh bool) (*Catalog, time.Time, bool, error) {
	catalogPath := filepath.Join(c.CacheDir, catalogFileName)
	shaPath := filepath.Join(c.CacheDir, catalogSHAName)

	cachedCat, cachedAt, cachedSHA, hasCached := readCachedCatalog(catalogPath, shaPath)
	if hasCached && !forceRefresh && time.Since(cachedAt) < c.ttl() {
		return cachedCat, cachedAt, true, nil
	}

	// Check remote SHA-256 first with a short timeout to avoid re-downloading unchanged catalogs.
	if hasCached && cachedSHA != "" {
		if remoteSHA, err := c.fetchSHA256(ctx); err == nil && strings.EqualFold(remoteSHA, cachedSHA) {
			now := time.Now().UTC()
			_ = os.Chtimes(catalogPath, now, now)
			return cachedCat, now, true, nil
		}
	}

	raw, err := c.downloadCatalog(ctx)
	if err != nil {
		if hasCached {
			return cachedCat, cachedAt, true, nil
		}
		return nil, time.Time{}, false, err
	}

	var cat Catalog
	if err := json.Unmarshal(raw, &cat); err != nil {
		if hasCached {
			return cachedCat, cachedAt, true, nil
		}
		return nil, time.Time{}, false, fmt.Errorf("parse catalog json: %w", err)
	}
	populateAllDerived(&cat)

	sum := sha256.Sum256(raw)
	sumHex := hex.EncodeToString(sum[:])

	if err := os.MkdirAll(c.CacheDir, 0o755); err != nil {
		return nil, time.Time{}, false, fmt.Errorf("create cache dir: %w", err)
	}
	if err := writeFileAtomic(catalogPath, raw, 0o644); err != nil {
		return nil, time.Time{}, false, fmt.Errorf("write cached catalog: %w", err)
	}
	if err := writeFileAtomic(shaPath, []byte(sumHex+"\n"), 0o644); err != nil {
		return nil, time.Time{}, false, fmt.Errorf("write cached sha256: %w", err)
	}

	return &cat, time.Now().UTC(), false, nil
}

func (c *Client) fetchSHA256(ctx context.Context) (string, error) {
	shaCtx, cancel := context.WithTimeout(ctx, defaultSHATimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(shaCtx, http.MethodGet, c.sha256URL(), nil)
	if err != nil {
		return "", err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("sha256 fetch returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return "", err
	}
	return parseSHA256Text(string(body)), nil
}

func (c *Client) downloadCatalog(ctx context.Context) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.catalogURL(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("catalog fetch returned HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func readCachedCatalog(catalogPath, shaPath string) (*Catalog, time.Time, string, bool) {
	info, err := os.Stat(catalogPath)
	if err != nil {
		return nil, time.Time{}, "", false
	}
	raw, err := os.ReadFile(catalogPath)
	if err != nil {
		return nil, time.Time{}, "", false
	}
	var cat Catalog
	if err := json.Unmarshal(raw, &cat); err != nil {
		return nil, time.Time{}, "", false
	}
	populateAllDerived(&cat)

	sha := ""
	if shaBytes, err := os.ReadFile(shaPath); err == nil {
		sha = parseSHA256Text(string(shaBytes))
	}
	return &cat, info.ModTime().UTC(), sha, true
}

func parseSHA256Text(s string) string {
	fields := strings.Fields(strings.TrimSpace(s))
	if len(fields) == 0 {
		return ""
	}
	return strings.ToLower(fields[0])
}

func populateAllDerived(cat *Catalog) {
	for i := range cat.Themes {
		PopulateDerived(&cat.Themes[i])
	}
}

func writeFileAtomic(dst string, data []byte, perm os.FileMode) error {
	tmp := dst + ".part"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
