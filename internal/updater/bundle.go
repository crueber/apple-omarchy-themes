package updater

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const stagingDirPrefix = "omarchy-update-"

var (
	selfExecutable = os.Executable
	currentGOOS    = func() string { return runtime.GOOS }
)

// BundleTarget resolves symlinks (best-effort) on exe and returns the enclosing
// *.app bundle path if present.
func BundleTarget(exe string) (bundlePath string, isBundle bool) {
	if strings.TrimSpace(exe) == "" {
		return "", false
	}
	resolved := exe
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		resolved = r
	}
	dir := filepath.Clean(resolved)
	for {
		if strings.HasSuffix(filepath.Base(dir), ".app") {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// CheckSelfInstall reports whether the running process can replace its own .app
// bundle in place, returning a human-readable reason when blocked.
func CheckSelfInstall() (target string, canInstall bool, reason string) {
	if currentGOOS() != "darwin" {
		return "", false, "In-app updates are only supported on macOS."
	}

	exe, err := selfExecutable()
	if err != nil {
		return "", false, fmt.Sprintf("Unable to locate running executable: %v", err)
	}

	bundlePath, ok := BundleTarget(exe)
	if !ok {
		return "", false, "In-app updates are only available when running from an installed .app bundle."
	}

	parent := filepath.Dir(bundlePath)
	probe, err := os.CreateTemp(parent, ".omarchy-write-probe-*")
	if err != nil {
		return bundlePath, false, fmt.Sprintf("Install location %s is not writable: %v", parent, err)
	}
	probeName := probe.Name()
	_ = probe.Close()
	_ = os.Remove(probeName)

	return bundlePath, true, ""
}

// CleanupStaleStagingDirs best-effort removes temporary omarchy-update-*
// directories older than maxAge from os.TempDir().
func CleanupStaleStagingDirs(maxAge time.Duration) {
	if maxAge <= 0 {
		return
	}
	tmpDir := os.TempDir()
	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-maxAge)
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), stagingDirPrefix) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			_ = os.RemoveAll(filepath.Join(tmpDir, entry.Name()))
		}
	}
}
