package updater

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestSemverCompare(t *testing.T) {
	t.Run("ordering", func(t *testing.T) {
		ordered := []string{
			"0.2.0",
			"0.3.0-1",
			"0.3.0-2",
			"0.3.0-10",
			"0.3.0-alpha",
			"0.3.0-alpha.1",
			"0.3.0-beta",
			"0.3.0-rc.1",
			"0.3.0-rc.2",
			"0.3.0-rc.10",
			"0.3.0",
			"v1.0.0+build.1",
			"1.0.1",
		}
		for i := 0; i < len(ordered); i++ {
			vi, err := Parse(ordered[i])
			if err != nil {
				t.Fatalf("Parse(%q) failed: %v", ordered[i], err)
			}
			for j := i + 1; j < len(ordered); j++ {
				vj, err := Parse(ordered[j])
				if err != nil {
					t.Fatalf("Parse(%q) failed: %v", ordered[j], err)
				}
				if got := Compare(vi, vj); got != -1 {
					t.Errorf("Compare(%q, %q) = %d, want -1", ordered[i], ordered[j], got)
				}
				if got := Compare(vj, vi); got != 1 {
					t.Errorf("Compare(%q, %q) = %d, want 1", ordered[j], ordered[i], got)
				}
				if !IsNewer(ordered[j], ordered[i]) {
					t.Errorf("IsNewer(%q, %q) = false, want true", ordered[j], ordered[i])
				}
				if IsNewer(ordered[i], ordered[j]) {
					t.Errorf("IsNewer(%q, %q) = true, want false", ordered[i], ordered[j])
				}
			}
		}
	})

	t.Run("build metadata ignored", func(t *testing.T) {
		a, err := Parse("v1.2.3+build.1")
		if err != nil {
			t.Fatalf("Parse failed: %v", err)
		}
		b, err := Parse("1.2.3+build.2")
		if err != nil {
			t.Fatalf("Parse failed: %v", err)
		}
		if Compare(a, b) != 0 {
			t.Fatalf("expected equal ignoring build metadata, got %d", Compare(a, b))
		}
		if IsNewer("1.2.3+build.2", "1.2.3+build.1") {
			t.Fatal("build metadata should not make version newer")
		}
		if got := Normalize("  v1.2.3+build.9 "); got != "1.2.3" {
			t.Fatalf("Normalize = %q, want %q", got, "1.2.3")
		}
		if got := Normalize("v0.4.0-rc.1+abc"); got != "0.4.0-rc.1" {
			t.Fatalf("Normalize = %q, want %q", got, "0.4.0-rc.1")
		}
	})

	t.Run("invalid versions", func(t *testing.T) {
		invalid := []string{
			"",
			"v",
			"vv1.0.0",
			"1.2",
			"1.2.3.4",
			"01.2.3",
			"1.02.3",
			"1.2.03",
			"1.2.3-",
			"1.2.3-01",
			"1.2.3-alpha..1",
			"1.2.3+",
			"1.2.3+bad+meta",
			"not-a-version",
		}
		for _, raw := range invalid {
			if _, err := Parse(raw); err == nil {
				t.Errorf("Parse(%q) expected error, got nil", raw)
			}
			if IsNewer(raw, "0.1.0") {
				t.Errorf("IsNewer(%q, 0.1.0) = true, want false", raw)
			}
			if IsNewer("1.0.0", raw) {
				t.Errorf("IsNewer(1.0.0, %q) = true, want false", raw)
			}
		}
	})
}

func TestGitHubClient(t *testing.T) {
	ctx := context.Background()
	payload := []byte("fake-zip-archive-bytes-for-testing-updater")
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	t.Run("newer release with SHA256SUMS", func(t *testing.T) {
		var sawHeaders bool
		var mux http.ServeMux
		srv := httptest.NewServer(&mux)
		defer srv.Close()

		mux.HandleFunc("/repos/test/repo/releases/latest", func(w http.ResponseWriter, r *http.Request) {
			sawHeaders = r.Header.Get("Accept") == "application/vnd.github+json" &&
				r.Header.Get("X-GitHub-Api-Version") == "2022-11-28" &&
				strings.HasPrefix(r.Header.Get("User-Agent"), "Omarchy-Themes-for-Mac/0.1.0")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":     "v0.3.0",
				"name":         "Release 0.3.0",
				"body":         "Changelog",
				"html_url":     "https://github.com/test/repo/releases/tag/v0.3.0",
				"published_at": "2026-12-20T12:00:00Z",
				"draft":        false,
				"prerelease":   false,
				"assets": []map[string]any{
					{
						"name":                 "app-0.3.0-arm64.zip",
						"browser_download_url": srv.URL + "/arm64.zip",
						"size":                 10,
					},
					{
						"name":                 "app-0.3.0-universal.zip.sig",
						"browser_download_url": srv.URL + "/sig",
						"size":                 10,
					},
					{
						"name":                 "app-0.3.0-universal.zip",
						"browser_download_url": srv.URL + "/universal.zip",
						"size":                 len(payload),
					},
					{
						"name": "SHA256SUMS",
						"url":  srv.URL + "/sums",
						"size": 128,
					},
				},
			})
		})
		mux.HandleFunc("/sums", func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Accept") != "application/octet-stream" {
				t.Errorf("unexpected Accept for sums: %q", r.Header.Get("Accept"))
			}
			_, _ = fmt.Fprintf(w, "# comment\n%s  ./app-0.3.0-universal.zip\n", hexSum)
		})
		mux.HandleFunc("/universal.zip", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(payload)
		})

		rel, err := FetchLatestRelease(ctx, srv.Client(), srv.URL, "test/repo", "0.1.0")
		if err != nil {
			t.Fatalf("FetchLatestRelease failed: %v", err)
		}
		if !sawHeaders {
			t.Fatal("expected GitHub API headers to be sent")
		}
		if rel == nil || rel.Version != "0.3.0" || rel.TagName != "v0.3.0" {
			t.Fatalf("unexpected release: %+v", rel)
		}
		if rel.AssetName != "app-0.3.0-universal.zip" {
			t.Fatalf("expected universal zip asset, got %q", rel.AssetName)
		}
		if !bytes.Equal(rel.SHA256, sum[:]) {
			t.Fatalf("SHA256 mismatch: got %x, want %x", rel.SHA256, sum[:])
		}
		if !IsNewer(rel.Version, "0.1.0") {
			t.Fatal("expected 0.3.0 > 0.1.0")
		}
		if IsNewer(rel.Version, "0.3.0") {
			t.Fatal("expected 0.3.0 == 0.3.0 (up to date)")
		}

		// Download and verify with allowHTTP=true.
		dst := filepath.Join(t.TempDir(), "asset.zip")
		var progressCalls int32
		err = DownloadAndVerify(ctx, srv.Client(), rel.AssetURL, rel.SHA256, dst, rel.AssetSize, true, func(w, total int64) {
			atomic.AddInt32(&progressCalls, 1)
		})
		if err != nil {
			t.Fatalf("DownloadAndVerify failed: %v", err)
		}
		if atomic.LoadInt32(&progressCalls) == 0 {
			t.Fatal("expected progress callback to be called at least once")
		}
		gotBytes, err := os.ReadFile(dst)
		if err != nil || !bytes.Equal(gotBytes, payload) {
			t.Fatalf("downloaded file mismatch: err=%v len=%d", err, len(gotBytes))
		}
	})

	t.Run("checksum formats binary marker", func(t *testing.T) {
		got, err := parseSHA256Sums([]byte(hexSum+" *my-app.zip\n"), "my-app.zip")
		if err != nil || !bytes.Equal(got, sum[:]) {
			t.Fatalf("parseSHA256Sums failed: err=%v got=%x", err, got)
		}
	})

	t.Run("status codes and draft/prerelease", func(t *testing.T) {
		cases := []struct {
			name    string
			status  int
			body    any
			wantNil bool
			wantErr string
		}{
			{name: "404", status: http.StatusNotFound, wantNil: true},
			{name: "403 rate limit", status: http.StatusForbidden, body: "rate limit", wantErr: "rate limit"},
			{name: "429 rate limit", status: http.StatusTooManyRequests, body: "slow down", wantErr: "rate limit"},
			{name: "500 error", status: http.StatusInternalServerError, body: "boom", wantErr: "HTTP 500"},
			{name: "draft", status: http.StatusOK, body: map[string]any{"tag_name": "v0.9.0", "draft": true}, wantNil: true},
			{name: "prerelease", status: http.StatusOK, body: map[string]any{"tag_name": "v0.9.0-rc.1", "prerelease": true}, wantNil: true},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(tc.status)
					switch v := tc.body.(type) {
					case string:
						_, _ = w.Write([]byte(v))
					case map[string]any:
						_ = json.NewEncoder(w).Encode(v)
					}
				}))
				defer srv.Close()

				rel, err := FetchLatestRelease(ctx, srv.Client(), srv.URL, "test/repo", "0.1.0")
				if tc.wantErr != "" {
					if err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.wantErr)) {
						t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
					}
					return
				}
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if tc.wantNil && rel != nil {
					t.Fatalf("expected nil release, got %+v", rel)
				}
			})
		}
	})

	t.Run("fail closed checksum cases", func(t *testing.T) {
		cases := []struct {
			name string
			sums string
			omit bool
		}{
			{name: "missing SHA256SUMS", omit: true},
			{name: "missing asset entry", sums: hexSum + "  other-file.zip\n"},
			{name: "malformed digest length", sums: "abcd  app.zip\n"},
			{name: "malformed digest hex", sums: strings.Repeat("z", 64) + "  app.zip\n"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				var mux http.ServeMux
				srv := httptest.NewServer(&mux)
				defer srv.Close()

				assets := []map[string]any{
					{"name": "app.zip", "browser_download_url": srv.URL + "/app.zip", "size": 5},
				}
				if !tc.omit {
					assets = append(assets, map[string]any{
						"name": "SHA256SUMS", "browser_download_url": srv.URL + "/sums", "size": len(tc.sums),
					})
				}
				mux.HandleFunc("/repos/test/repo/releases/latest", func(w http.ResponseWriter, r *http.Request) {
					_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "v0.2.0", "assets": assets})
				})
				mux.HandleFunc("/sums", func(w http.ResponseWriter, r *http.Request) {
					_, _ = w.Write([]byte(tc.sums))
				})

				if _, err := FetchLatestRelease(ctx, srv.Client(), srv.URL, "test/repo", "0.1.0"); err == nil {
					t.Fatalf("expected error for %s, got nil", tc.name)
				}
			})
		}
	})

	t.Run("download digest mismatch and scheme checks", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("wrong-content"))
		}))
		defer srv.Close()

		dst := filepath.Join(t.TempDir(), "bad.zip")
		err := DownloadAndVerify(ctx, srv.Client(), srv.URL+"/bad.zip", sum[:], dst, 0, true, nil)
		if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
			t.Fatalf("expected checksum mismatch error, got %v", err)
		}
		if _, statErr := os.Stat(dst); !os.IsNotExist(statErr) {
			t.Fatalf("expected mismatched file to be removed, stat err=%v", statErr)
		}

		// HTTP rejected when allowHTTP=false.
		if err := DownloadAndVerify(ctx, srv.Client(), srv.URL+"/bad.zip", sum[:], dst, 0, false, nil); err == nil {
			t.Fatal("expected HTTP URL to be rejected when allowHTTP=false")
		}

		// Empty expected SHA-256 rejected.
		if err := DownloadAndVerify(ctx, srv.Client(), srv.URL+"/bad.zip", nil, dst, 0, true, nil); err == nil {
			t.Fatal("expected empty expectedSHA256 to be rejected")
		}

		// HTTPS -> HTTP redirect rejected when allowHTTP=false.
		tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, srv.URL+"/bad.zip", http.StatusFound)
		}))
		defer tlsSrv.Close()
		if err := DownloadAndVerify(ctx, tlsSrv.Client(), tlsSrv.URL+"/redirect", sum[:], dst, 0, false, nil); err == nil {
			t.Fatal("expected HTTPS->HTTP redirect to be rejected when allowHTTP=false")
		}
	})
}

func TestExtractAppFromZip(t *testing.T) {
	t.Run("valid app with MACOSX and DS_Store and internal symlink", func(t *testing.T) {
		zipPath := filepath.Join(t.TempDir(), "valid.zip")
		writeZip(t, zipPath, []zipEntry{
			{name: "__MACOSX/._MyApp.app", body: "junk", mode: 0o644},
			{name: ".DS_Store", body: "junk", mode: 0o644},
			{name: "MyApp.app/Contents/Info.plist", body: "<plist/>", mode: 0o644},
			{name: "MyApp.app/Contents/.DS_Store", body: "junk", mode: 0o644},
			{name: "MyApp.app/Contents/MacOS/MyApp", body: "#!/bin/sh\nexit 0\n", mode: 0o755},
			{name: "MyApp.app/Contents/Resources/real.txt", body: "hello", mode: 0o644},
			{name: "MyApp.app/Contents/Resources/link.txt", body: "real.txt", mode: os.ModeSymlink | 0o777},
		})

		dest := filepath.Join(t.TempDir(), "out")
		appPath, err := ExtractAppFromZip(zipPath, dest)
		if err != nil {
			t.Fatalf("ExtractAppFromZip failed: %v", err)
		}
		if filepath.Base(appPath) != "MyApp.app" {
			t.Fatalf("unexpected app path: %q", appPath)
		}

		execInfo, err := os.Stat(filepath.Join(appPath, "Contents", "MacOS", "MyApp"))
		if err != nil {
			t.Fatalf("stat executable: %v", err)
		}
		if execInfo.Mode().Perm()&0o111 == 0 {
			t.Fatalf("expected executable permission to be preserved, got %v", execInfo.Mode().Perm())
		}

		linkPath := filepath.Join(appPath, "Contents", "Resources", "link.txt")
		target, err := os.Readlink(linkPath)
		if err != nil || target != "real.txt" {
			t.Fatalf("expected internal symlink to real.txt, got target=%q err=%v", target, err)
		}
		if _, err := os.Stat(filepath.Join(dest, "__MACOSX")); !os.IsNotExist(err) {
			t.Fatal("expected __MACOSX to be ignored")
		}
	})

	t.Run("rejects unsafe archives", func(t *testing.T) {
		cases := []struct {
			name    string
			entries []zipEntry
		}{
			{
				name:    "zip slip parent",
				entries: []zipEntry{{name: "../evil", body: "x", mode: 0o644}},
			},
			{
				name:    "absolute path",
				entries: []zipEntry{{name: "/etc/evil", body: "x", mode: 0o644}},
			},
			{
				name:    "backslash escape",
				entries: []zipEntry{{name: `MyApp.app\..\evil`, body: "x", mode: 0o644}},
			},
			{
				name: "escaping relative symlink",
				entries: []zipEntry{
					{name: "MyApp.app/escape", body: "../../outside", mode: os.ModeSymlink | 0o777},
				},
			},
			{
				name: "absolute symlink",
				entries: []zipEntry{
					{name: "MyApp.app/escape", body: "/etc/passwd", mode: os.ModeSymlink | 0o777},
				},
			},
			{
				name: "chained symlink escape",
				entries: []zipEntry{
					{name: "MyApp.app/a/b", body: "..", mode: os.ModeSymlink | 0o777},
					{name: "MyApp.app/c", body: "a/b/../../outside", mode: os.ModeSymlink | 0o777},
				},
			},
			{
				name: "multiple top-level entries",
				entries: []zipEntry{
					{name: "One.app/Contents/Info.plist", body: "a", mode: 0o644},
					{name: "Two.app/Contents/Info.plist", body: "b", mode: 0o644},
				},
			},
			{
				name: "non-app top-level entry",
				entries: []zipEntry{
					{name: "NotAnApp/file.txt", body: "a", mode: 0o644},
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				zipPath := filepath.Join(t.TempDir(), "bad.zip")
				writeZip(t, zipPath, tc.entries)
				dest := filepath.Join(t.TempDir(), "out")
				if _, err := ExtractAppFromZip(zipPath, dest); err == nil {
					t.Fatalf("expected error for %s, got nil", tc.name)
				}
			})
		}
	})
}

func TestValidateAppBundle(t *testing.T) {
	validPlist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key>
	<string>%s</string>
	<key>CFBundleExecutable</key>
	<string>OmarchyThemes</string>
	<key>Nested</key>
	<dict>
		<key>CFBundleIdentifier</key>
		<string>com.evil.nested</string>
	</dict>
</dict>
</plist>`, ExpectedBundleID)

	t.Run("valid signed bundle", func(t *testing.T) {
		bundle := createTestAppBundle(t, t.TempDir(), "Omarchy.app", validPlist, "OmarchyThemes", "#!/bin/sh\nexit 0\n", 0o755, true)
		if err := ValidateAppBundle(bundle, ""); err != nil {
			t.Fatalf("ValidateAppBundle failed: %v", err)
		}
	})

	t.Run("mismatched bundle ID", func(t *testing.T) {
		badPlist := strings.ReplaceAll(validPlist, ExpectedBundleID, "com.example.wrong")
		bundle := createTestAppBundle(t, t.TempDir(), "Omarchy.app", badPlist, "OmarchyThemes", "#!/bin/sh\nexit 0\n", 0o755, false)
		if err := ValidateAppBundle(bundle, ""); err == nil {
			t.Fatal("expected error for mismatched CFBundleIdentifier")
		}
	})

	t.Run("missing executable", func(t *testing.T) {
		bundle := createTestAppBundle(t, t.TempDir(), "Omarchy.app", validPlist, "", "", 0, false)
		if err := ValidateAppBundle(bundle, ""); err == nil {
			t.Fatal("expected error for missing executable")
		}
	})

	t.Run("non-executable file", func(t *testing.T) {
		bundle := createTestAppBundle(t, t.TempDir(), "Omarchy.app", validPlist, "OmarchyThemes", "#!/bin/sh\nexit 0\n", 0o644, false)
		if err := ValidateAppBundle(bundle, ""); err == nil {
			t.Fatal("expected error for non-executable file")
		}
	})

	t.Run("empty executable", func(t *testing.T) {
		bundle := createTestAppBundle(t, t.TempDir(), "Omarchy.app", validPlist, "OmarchyThemes", "", 0o755, false)
		if err := ValidateAppBundle(bundle, ""); err == nil {
			t.Fatal("expected error for empty executable")
		}
	})

	t.Run("malformed XML plists", func(t *testing.T) {
		badPlists := []string{
			`<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>` + ExpectedBundleID + `</string>`,
			`<plist version="1.0"><dict></dict><dict></dict></plist>`,
			`<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>` + ExpectedBundleID + `</string></dict></plist><garbage/>`,
			`not xml at all`,
		}
		for i, plist := range badPlists {
			t.Run(fmt.Sprintf("case_%d", i), func(t *testing.T) {
				bundle := createTestAppBundle(t, t.TempDir(), "Omarchy.app", plist, "OmarchyThemes", "#!/bin/sh\nexit 0\n", 0o755, false)
				if err := ValidateAppBundle(bundle, ""); err == nil {
					t.Fatalf("expected error for malformed plist: %s", plist)
				}
			})
		}
	})

	if runtime.GOOS == "darwin" {
		t.Run("unsigned rejected when original is signed, tolerated when original unsigned", func(t *testing.T) {
			unsigned := createTestAppBundle(t, t.TempDir(), "New.app", validPlist, "OmarchyThemes", "#!/bin/sh\nexit 0\n", 0o755, false)
			signedOrig := createTestAppBundle(t, t.TempDir(), "OrigSigned.app", validPlist, "OmarchyThemes", "#!/bin/sh\nexit 0\n", 0o755, true)
			unsignedOrig := createTestAppBundle(t, t.TempDir(), "OrigUnsigned.app", validPlist, "OmarchyThemes", "#!/bin/sh\nexit 0\n", 0o755, false)

			if err := ValidateAppBundle(unsigned, signedOrig); err == nil {
				t.Fatal("expected unsigned bundle to be rejected when original is signed")
			}
			if err := ValidateAppBundle(unsigned, unsignedOrig); err != nil {
				t.Fatalf("expected unsigned bundle to be tolerated when original is also unsigned, got %v", err)
			}
		})
	}
}

func TestRunHelperSwap(t *testing.T) {
	validPlist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key>
	<string>%s</string>
	<key>CFBundleExecutable</key>
	<string>OmarchyThemes</string>
</dict>
</plist>`, ExpectedBundleID)

	oldDelay := swapRetryDelay
	swapRetryDelay = time.Millisecond
	t.Cleanup(func() { swapRetryDelay = oldDelay })

	t.Run("happy path swap relaunch and cleanup", func(t *testing.T) {
		base := t.TempDir()
		target := createTestAppBundle(t, base, "Omarchy.app", validPlist, "OmarchyThemes", "#!/bin/sh\necho old\n", 0o755, true)
		stagingDir := filepath.Join(base, "omarchy-update-123")
		if err := os.MkdirAll(stagingDir, 0o755); err != nil {
			t.Fatal(err)
		}
		staged := createTestAppBundle(t, stagingDir, "Omarchy.app", validPlist, "OmarchyThemes", "#!/bin/sh\necho new\n", 0o755, true)
		logPath := filepath.Join(base, "helper.log")

		var launched []string
		code := runHelperSwap(target, staged, 42, logPath,
			func(pid int, timeout time.Duration) error { return nil },
			func(tgt string) error {
				launched = append(launched, tgt)
				return nil
			},
		)
		if code != 0 {
			t.Fatalf("expected exit code 0, got %d", code)
		}
		if len(launched) != 1 || launched[0] != target {
			t.Fatalf("unexpected launched targets: %v", launched)
		}
		body, err := os.ReadFile(filepath.Join(target, "Contents", "MacOS", "OmarchyThemes"))
		if err != nil || !strings.Contains(string(body), "echo new") {
			t.Fatalf("expected updated executable, got %q err=%v", string(body), err)
		}
		if _, err := os.Stat(target + ".omarchy-backup"); !os.IsNotExist(err) {
			t.Fatal("expected backup to be cleaned up")
		}
		if _, err := os.Stat(stagingDir); !os.IsNotExist(err) {
			t.Fatal("expected staging dir to be cleaned up")
		}
	})

	if runtime.GOOS != "windows" {
		t.Run("cross-device EXDEV fallback", func(t *testing.T) {
			base := t.TempDir()
			target := createTestAppBundle(t, base, "Omarchy.app", validPlist, "OmarchyThemes", "#!/bin/sh\necho old\n", 0o755, true)
			stagingDir := filepath.Join(base, "omarchy-update-exdev")
			if err := os.MkdirAll(stagingDir, 0o755); err != nil {
				t.Fatal(err)
			}
			staged := createTestAppBundle(t, stagingDir, "Omarchy.app", validPlist, "OmarchyThemes", "#!/bin/sh\necho new\n", 0o755, true)
			// Add a symlink inside staged to verify copyDirTree preserves symlinks.
			resDir := filepath.Join(staged, "Contents", "Resources")
			_ = os.MkdirAll(resDir, 0o755)
			_ = os.WriteFile(filepath.Join(resDir, "data.txt"), []byte("ok"), 0o644)
			_ = os.Symlink("data.txt", filepath.Join(resDir, "alias.txt"))
			if runtime.GOOS == "darwin" {
				_ = exec.Command("codesign", "--force", "--deep", "--sign", "-", staged).Run()
			}

			origRename := renameFunc
			renameFunc = func(oldpath, newpath string) error {
				return &os.LinkError{Op: "rename", Old: oldpath, New: newpath, Err: syscall.EXDEV}
			}
			t.Cleanup(func() { renameFunc = origRename })

			var launched int
			code := runHelperSwap(target, staged, 42, filepath.Join(base, "helper.log"),
				func(pid int, timeout time.Duration) error { return nil },
				func(tgt string) error { launched++; return nil },
			)
			if code != 0 || launched != 1 {
				t.Fatalf("expected EXDEV fallback success, code=%d launched=%d", code, launched)
			}
			body, err := os.ReadFile(filepath.Join(target, "Contents", "MacOS", "OmarchyThemes"))
			if err != nil || !strings.Contains(string(body), "echo new") {
				t.Fatalf("expected copied executable, got %q err=%v", string(body), err)
			}
			linkTarget, err := os.Readlink(filepath.Join(target, "Contents", "Resources", "alias.txt"))
			if err != nil || linkTarget != "data.txt" {
				t.Fatalf("expected symlink preserved across EXDEV copy, got %q err=%v", linkTarget, err)
			}
		})
	}

	t.Run("swap error rollback", func(t *testing.T) {
		base := t.TempDir()
		target := createTestAppBundle(t, base, "Omarchy.app", validPlist, "OmarchyThemes", "#!/bin/sh\necho old\n", 0o755, true)
		staged := createTestAppBundle(t, base, "Staged.app", validPlist, "OmarchyThemes", "#!/bin/sh\necho new\n", 0o755, true)

		origRename := renameFunc
		renameFunc = func(oldpath, newpath string) error {
			return errors.New("simulated rename failure")
		}
		t.Cleanup(func() { renameFunc = origRename })

		var launched int
		code := runHelperSwap(target, staged, 42, "",
			func(pid int, timeout time.Duration) error { return nil },
			func(tgt string) error { launched++; return nil },
		)
		if code == 0 || launched != 1 {
			t.Fatalf("expected rollback on swap error, code=%d launched=%d", code, launched)
		}
		body, err := os.ReadFile(filepath.Join(target, "Contents", "MacOS", "OmarchyThemes"))
		if err != nil || !strings.Contains(string(body), "echo old") {
			t.Fatalf("expected original app restored, got %q err=%v", string(body), err)
		}
	})

	t.Run("post-swap validation failure rollback", func(t *testing.T) {
		base := t.TempDir()
		target := createTestAppBundle(t, base, "Omarchy.app", validPlist, "OmarchyThemes", "#!/bin/sh\necho old\n", 0o755, true)
		staged := createTestAppBundle(t, base, "Staged.app", validPlist, "OmarchyThemes", "#!/bin/sh\necho new\n", 0o755, true)

		origRename := renameFunc
		renameFunc = func(oldpath, newpath string) error {
			if err := os.Rename(oldpath, newpath); err != nil {
				return err
			}
			// Corrupt the swapped bundle so post-swap ValidateAppBundle fails.
			return os.WriteFile(filepath.Join(newpath, "Contents", "Info.plist"), []byte("corrupt"), 0o644)
		}
		t.Cleanup(func() { renameFunc = origRename })

		var launched int
		code := runHelperSwap(target, staged, 42, "",
			func(pid int, timeout time.Duration) error { return nil },
			func(tgt string) error { launched++; return nil },
		)
		if code == 0 || launched != 1 {
			t.Fatalf("expected rollback on post-swap validation failure, code=%d launched=%d", code, launched)
		}
		body, err := os.ReadFile(filepath.Join(target, "Contents", "MacOS", "OmarchyThemes"))
		if err != nil || !strings.Contains(string(body), "echo old") {
			t.Fatalf("expected original app restored, got %q err=%v", string(body), err)
		}
	})

	t.Run("launch failure rollback", func(t *testing.T) {
		base := t.TempDir()
		target := createTestAppBundle(t, base, "Omarchy.app", validPlist, "OmarchyThemes", "#!/bin/sh\necho old\n", 0o755, true)
		staged := createTestAppBundle(t, base, "Staged.app", validPlist, "OmarchyThemes", "#!/bin/sh\necho new\n", 0o755, true)

		var calls int
		code := runHelperSwap(target, staged, 42, "",
			func(pid int, timeout time.Duration) error { return nil },
			func(tgt string) error {
				calls++
				if calls == 1 {
					return errors.New("launch failed")
				}
				return nil
			},
		)
		if code == 0 || calls != 2 {
			t.Fatalf("expected rollback and relaunch of backup, code=%d calls=%d", code, calls)
		}
		body, err := os.ReadFile(filepath.Join(target, "Contents", "MacOS", "OmarchyThemes"))
		if err != nil || !strings.Contains(string(body), "echo old") {
			t.Fatalf("expected original app restored, got %q err=%v", string(body), err)
		}
	})

	t.Run("parent timeout abort", func(t *testing.T) {
		base := t.TempDir()
		target := createTestAppBundle(t, base, "Omarchy.app", validPlist, "OmarchyThemes", "#!/bin/sh\necho old\n", 0o755, true)
		staged := createTestAppBundle(t, base, "Staged.app", validPlist, "OmarchyThemes", "#!/bin/sh\necho new\n", 0o755, true)

		var launched int
		code := runHelperSwap(target, staged, 42, "",
			func(pid int, timeout time.Duration) error { return errors.New("timeout") },
			func(tgt string) error { launched++; return nil },
		)
		if code == 0 || launched != 1 {
			t.Fatalf("expected abort on parent timeout, code=%d launched=%d", code, launched)
		}
		body, err := os.ReadFile(filepath.Join(target, "Contents", "MacOS", "OmarchyThemes"))
		if err != nil || !strings.Contains(string(body), "echo old") {
			t.Fatalf("expected original app untouched, got %q err=%v", string(body), err)
		}
	})
}

func TestManagerDailyScheduleAndManualCheck(t *testing.T) {
	payload := []byte("asset-bytes")
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	var hits int32
	var mux http.ServeMux
	srv := httptest.NewServer(&mux)
	defer srv.Close()

	mux.HandleFunc("/repos/test/repo/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name":     "v0.4.0",
			"name":         "v0.4.0",
			"body":         "Release notes",
			"html_url":     "https://github.com/test/repo/releases/tag/v0.4.0",
			"published_at": "2026-12-22T00:00:00Z",
			"assets": []map[string]any{
				{"name": "Omarchy-0.4.0-universal.zip", "browser_download_url": srv.URL + "/asset.zip", "size": len(payload)},
				{"name": "SHA256SUMS", "browser_download_url": srv.URL + "/sums", "size": 100},
			},
		})
	})
	mux.HandleFunc("/sums", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, "%s  Omarchy-0.4.0-universal.zip\n", hexSum)
	})

	ctx := context.Background()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	var recorded []time.Time
	var skippedHistory []string

	m := NewManager(Config{
		CurrentVersion:   "0.2.0",
		Repository:       "test/repo",
		APIBaseURL:       srv.URL,
		CheckInterval:    24 * time.Hour,
		StartupDelay:     time.Hour,
		PollInterval:     time.Hour,
		AutoCheck:        true,
		LastCheckedAt:    now.Add(-2 * time.Hour),
		HTTPClient:       srv.Client(),
		AllowHTTP:        true,
		Now:              func() time.Time { return now },
		OnCheckRecorded:  func(ts time.Time) { mu.Lock(); recorded = append(recorded, ts); mu.Unlock() },
		OnSkippedChanged: func(v string) { mu.Lock(); skippedHistory = append(skippedHistory, v); mu.Unlock() },
	})

	// Within 24h: automatic check skipped.
	st, err := m.Check(ctx, false)
	if err != nil {
		t.Fatalf("Check(false) failed: %v", err)
	}
	if got := atomic.LoadInt32(&hits); got != 0 {
		t.Fatalf("expected 0 HTTP hits within 24h, got %d", got)
	}
	if st.State != "idle" {
		t.Fatalf("expected idle state, got %q", st.State)
	}

	// Simulate restart with lastChecked > 24h ago.
	m2 := NewManager(Config{
		CurrentVersion:   "0.2.0",
		Repository:       "test/repo",
		APIBaseURL:       srv.URL,
		CheckInterval:    24 * time.Hour,
		AutoCheck:        true,
		LastCheckedAt:    now.Add(-25 * time.Hour),
		HTTPClient:       srv.Client(),
		AllowHTTP:        true,
		Now:              func() time.Time { return now },
		OnCheckRecorded:  func(ts time.Time) { mu.Lock(); recorded = append(recorded, ts); mu.Unlock() },
		OnSkippedChanged: func(v string) { mu.Lock(); skippedHistory = append(skippedHistory, v); mu.Unlock() },
	})
	st, err = m2.Check(ctx, false)
	if err != nil {
		t.Fatalf("Check(false) after 24h failed: %v", err)
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("expected 1 HTTP hit after 24h, got %d", got)
	}
	if st.State != "available" || st.LatestVersion != "0.4.0" {
		t.Fatalf("expected available 0.4.0, got %+v", st)
	}

	// SkipVersion suppresses active available state and background nags.
	st = m2.SkipVersion("v0.4.0")
	if st.State != "up_to_date" || st.SkippedVersion != "0.4.0" {
		t.Fatalf("expected up_to_date after skip, got %+v", st)
	}

	// Advance clock by 25h: background check runs but suppresses skipped version.
	now = now.Add(25 * time.Hour)
	st, err = m2.Check(ctx, false)
	if err != nil {
		t.Fatalf("background Check after skip failed: %v", err)
	}
	if got := atomic.LoadInt32(&hits); got != 2 {
		t.Fatalf("expected 2nd HTTP hit after 25h, got %d", got)
	}
	if st.State != "up_to_date" {
		t.Fatalf("expected skipped version suppressed in background, got %q", st.State)
	}

	// Manual check bypasses 24h window AND surfaces skipped version.
	st, err = m2.Check(ctx, true)
	if err != nil {
		t.Fatalf("manual Check failed: %v", err)
	}
	if got := atomic.LoadInt32(&hits); got != 3 {
		t.Fatalf("expected 3rd HTTP hit on manual check, got %d", got)
	}
	if st.State != "available" || st.LatestVersion != "0.4.0" {
		t.Fatalf("expected manual check to surface skipped version, got %+v", st)
	}

	// AutoCheck=false suppresses automatic check even after 48h.
	m2.SyncPreferences(false, "")
	now = now.Add(48 * time.Hour)
	_, err = m2.Check(ctx, false)
	if err != nil {
		t.Fatalf("Check with AutoCheck=false failed: %v", err)
	}
	if got := atomic.LoadInt32(&hits); got != 3 {
		t.Fatalf("expected no HTTP hit with AutoCheck=false, got %d", got)
	}

	st = m2.ClearSkippedVersion()
	if st.SkippedVersion != "" {
		t.Fatalf("expected cleared skipped version, got %q", st.SkippedVersion)
	}

	mu.Lock()
	if len(recorded) != 3 {
		t.Errorf("expected 3 recorded check timestamps, got %d", len(recorded))
	}
	if len(skippedHistory) != 2 || skippedHistory[0] != "0.4.0" || skippedHistory[1] != "" {
		t.Errorf("unexpected skipped history: %v", skippedHistory)
	}
	mu.Unlock()
}

func TestBundleHelpers(t *testing.T) {
	origGOOS := currentGOOS
	origExe := selfExecutable
	t.Cleanup(func() {
		currentGOOS = origGOOS
		selfExecutable = origExe
	})

	currentGOOS = func() string { return "linux" }
	if _, ok, reason := CheckSelfInstall(); ok || reason == "" {
		t.Fatalf("expected non-darwin blocked, ok=%v reason=%q", ok, reason)
	}

	currentGOOS = func() string { return "darwin" }
	selfExecutable = func() (string, error) { return "/usr/local/bin/omarchy", nil }
	if _, ok, reason := CheckSelfInstall(); ok || reason == "" {
		t.Fatalf("expected non-bundle blocked, ok=%v reason=%q", ok, reason)
	}

	parent := t.TempDir()
	exe := filepath.Join(parent, "Omarchy.app", "Contents", "MacOS", "Omarchy")
	selfExecutable = func() (string, error) { return exe, nil }
	target, ok, reason := CheckSelfInstall()
	if !ok || reason != "" || target != filepath.Join(parent, "Omarchy.app") {
		t.Fatalf("expected writable bundle allowed, target=%q ok=%v reason=%q", target, ok, reason)
	}

	// Test CleanupStaleStagingDirs.
	tmpDir := t.TempDir()
	t.Setenv("TMPDIR", tmpDir)
	oldDir := filepath.Join(tmpDir, "omarchy-update-old")
	freshDir := filepath.Join(tmpDir, "omarchy-update-fresh")
	if err := os.MkdirAll(oldDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(freshDir, 0o755); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(oldDir, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	CleanupStaleStagingDirs(24 * time.Hour)
	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Fatal("expected stale staging dir to be removed")
	}
	if _, err := os.Stat(freshDir); err != nil {
		t.Fatalf("expected fresh staging dir to remain: %v", err)
	}
}

type zipEntry struct {
	name string
	body string
	mode os.FileMode
}

func writeZip(t *testing.T, zipPath string, entries []zipEntry) {
	t.Helper()
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, e := range entries {
		hdr := &zip.FileHeader{
			Name:   e.name,
			Method: zip.Deflate,
		}
		hdr.SetMode(e.mode)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, e.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func createTestAppBundle(t *testing.T, parent, appName, plist, execName, execBody string, execPerm os.FileMode, sign bool) string {
	t.Helper()
	bundle := filepath.Join(parent, appName)
	macosDir := filepath.Join(bundle, "Contents", "MacOS")
	if err := os.MkdirAll(macosDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bundle, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	if execName != "" {
		execPath := filepath.Join(macosDir, execName)
		if err := os.WriteFile(execPath, []byte(execBody), execPerm); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(execPath, execPerm); err != nil {
			t.Fatal(err)
		}
	}
	if sign && runtime.GOOS == "darwin" {
		cmd := exec.Command("codesign", "--force", "--deep", "--sign", "-", bundle)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("codesign test bundle failed: %v: %s", err, string(out))
		}
	}
	return bundle
}
