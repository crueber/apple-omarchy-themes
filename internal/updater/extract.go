package updater

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	maxArchiveEntries   = 50_000
	maxArchiveTotalSize = 2 << 30 // 2 GiB
	maxSymlinkTargetLen = 4096
	maxSymlinkHops      = 40
)

type pendingSymlink struct {
	linkPath string
	target   string
}

// ExtractAppFromZip safely extracts a zip archive into destDir using two-pass
// extraction (directories/files first, then validated symlinks) and returns the
// absolute path of the single top-level .app bundle.
func ExtractAppFromZip(zipPath, destDir string) (string, error) {
	destAbs, err := filepath.Abs(destDir)
	if err != nil {
		return "", fmt.Errorf("resolve destination dir: %w", err)
	}
	destAbs = filepath.Clean(destAbs)
	if err := os.MkdirAll(destAbs, 0o755); err != nil {
		return "", fmt.Errorf("create destination dir: %w", err)
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", fmt.Errorf("open zip archive: %w", err)
	}
	defer zr.Close()

	if len(zr.File) > maxArchiveEntries {
		return "", fmt.Errorf("archive exceeds max entry count (%d)", maxArchiveEntries)
	}

	var (
		totalBytes int64
		symlinks   []pendingSymlink
	)

	// Pass 1: directories and regular files; validate and queue symlinks.
	for _, f := range zr.File {
		cleaned, err := cleanZipEntryPath(f.Name)
		if err != nil {
			return "", fmt.Errorf("unsafe zip entry %q: %w", f.Name, err)
		}
		if cleaned == "" || isIgnoredZipEntry(cleaned) {
			continue
		}

		dst, err := safeJoin(destAbs, cleaned)
		if err != nil {
			return "", fmt.Errorf("unsafe zip entry path %q: %w", f.Name, err)
		}

		mode := f.Mode()
		if mode&os.ModeSymlink != 0 {
			target, err := readZipSymlinkTarget(f)
			if err != nil {
				return "", fmt.Errorf("read symlink %q: %w", f.Name, err)
			}
			if err := validateSymlinkTarget(destAbs, dst, target); err != nil {
				return "", fmt.Errorf("unsafe symlink %q -> %q: %w", f.Name, target, err)
			}
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return "", fmt.Errorf("create parent dir for symlink %q: %w", f.Name, err)
			}
			symlinks = append(symlinks, pendingSymlink{linkPath: dst, target: target})
			continue
		}

		if f.FileInfo().IsDir() {
			perm := mode.Perm()
			if perm == 0 {
				perm = 0o755
			}
			if err := os.MkdirAll(dst, perm|0o700); err != nil {
				return "", fmt.Errorf("create dir %q: %w", f.Name, err)
			}
			continue
		}

		if !mode.IsRegular() && mode.Type() != 0 {
			return "", fmt.Errorf("unsupported special file type in archive: %q", f.Name)
		}

		if f.UncompressedSize64 > uint64(maxArchiveTotalSize) {
			return "", fmt.Errorf("archive entry %q exceeds max extracted size", f.Name)
		}
		if totalBytes > maxArchiveTotalSize {
			return "", errors.New("archive exceeds max total extracted size (2 GiB)")
		}

		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", fmt.Errorf("create parent dir for %q: %w", f.Name, err)
		}

		perm := mode.Perm()
		if perm == 0 {
			perm = 0o644
		}
		written, err := extractRegularFile(f, dst, perm, maxArchiveTotalSize-totalBytes)
		if err != nil {
			return "", fmt.Errorf("extract %q: %w", f.Name, err)
		}
		totalBytes += written
		if totalBytes > maxArchiveTotalSize {
			return "", errors.New("archive exceeds max total extracted size (2 GiB)")
		}
	}

	// Pass 2: create validated symlinks after directories/files exist.
	for _, sl := range symlinks {
		if err := validateSymlinkTarget(destAbs, sl.linkPath, sl.target); err != nil {
			return "", fmt.Errorf("unsafe symlink %q -> %q: %w", sl.linkPath, sl.target, err)
		}
		if _, err := os.Lstat(sl.linkPath); err == nil {
			if rmErr := os.Remove(sl.linkPath); rmErr != nil {
				return "", fmt.Errorf("replace existing symlink %q: %w", sl.linkPath, rmErr)
			}
		}
		if err := os.Symlink(sl.target, sl.linkPath); err != nil {
			return "", fmt.Errorf("create symlink %q -> %q: %w", sl.linkPath, sl.target, err)
		}
	}

	// Guard against chained relative symlinks that escape destAbs.
	for _, sl := range symlinks {
		if err := verifySymlinkChainInsideRoot(destAbs, sl.linkPath); err != nil {
			return "", fmt.Errorf("symlink chain escapes extraction root for %q: %w", sl.linkPath, err)
		}
	}

	entries, err := os.ReadDir(destAbs)
	if err != nil {
		return "", fmt.Errorf("read extracted directory: %w", err)
	}

	var top []os.DirEntry
	for _, e := range entries {
		name := e.Name()
		if name == "__MACOSX" || name == ".DS_Store" {
			continue
		}
		top = append(top, e)
	}
	if len(top) != 1 {
		return "", fmt.Errorf("expected exactly 1 top-level .app entry in archive, found %d", len(top))
	}
	if !top[0].IsDir() || !strings.HasSuffix(top[0].Name(), ".app") {
		return "", fmt.Errorf("expected top-level .app directory, found %q", top[0].Name())
	}

	return filepath.Join(destAbs, top[0].Name()), nil
}

func cleanZipEntryPath(name string) (string, error) {
	if strings.ContainsRune(name, '\x00') {
		return "", errors.New("contains NUL byte")
	}
	if strings.ContainsRune(name, '\\') {
		return "", errors.New("contains backslash")
	}
	if strings.HasPrefix(name, "/") {
		return "", errors.New("absolute path")
	}
	if hasDrivePrefix(name) {
		return "", errors.New("drive prefix not allowed")
	}

	for _, seg := range strings.Split(name, "/") {
		if seg == ".." {
			return "", errors.New("path traversal segment '..'")
		}
	}

	cleaned := path.Clean(name)
	if cleaned == "." || cleaned == "" {
		return "", nil
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", errors.New("path escapes root")
	}
	return cleaned, nil
}

func isIgnoredZipEntry(cleaned string) bool {
	return cleaned == "__MACOSX" ||
		strings.HasPrefix(cleaned, "__MACOSX/") ||
		path.Base(cleaned) == ".DS_Store"
}

func safeJoin(root, rel string) (string, error) {
	if strings.HasPrefix(rel, "/") || strings.ContainsRune(rel, '\\') || hasDrivePrefix(rel) {
		return "", errors.New("non-relative path")
	}
	native := filepath.Clean(filepath.FromSlash(rel))
	if !filepath.IsLocal(native) {
		return "", errors.New("path is not local to root")
	}
	joined := filepath.Clean(filepath.Join(root, native))
	check, err := filepath.Rel(root, joined)
	if err != nil {
		return "", err
	}
	if !filepath.IsLocal(check) {
		return "", errors.New("path escapes destination directory")
	}
	return joined, nil
}

func readZipSymlinkTarget(f *zip.File) (string, error) {
	rc, err := f.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()

	data, err := io.ReadAll(io.LimitReader(rc, maxSymlinkTargetLen+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxSymlinkTargetLen {
		return "", errors.New("symlink target exceeds length limit")
	}
	target := string(data)
	if target == "" {
		return "", errors.New("empty symlink target")
	}
	return target, nil
}

func validateSymlinkTarget(root, linkPath, target string) error {
	if target == "" {
		return errors.New("empty symlink target")
	}
	if strings.ContainsRune(target, '\x00') {
		return errors.New("contains NUL byte")
	}
	if strings.ContainsRune(target, '\\') {
		return errors.New("contains backslash")
	}
	if strings.HasPrefix(target, "/") || filepath.IsAbs(target) || hasDrivePrefix(target) {
		return errors.New("absolute symlink target not allowed")
	}

	resolved := filepath.Clean(filepath.Join(filepath.Dir(linkPath), filepath.FromSlash(target)))
	rel, err := filepath.Rel(root, resolved)
	if err != nil {
		return err
	}
	if rel != "." && !filepath.IsLocal(rel) {
		return errors.New("symlink target escapes destination directory")
	}
	return nil
}

func verifySymlinkChainInsideRoot(root, startPath string) error {
	target, err := os.Readlink(startPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := validateSymlinkTarget(root, startPath, target); err != nil {
		return err
	}

	dir := filepath.Dir(startPath)
	queue := splitSlashSegments(target)
	hops := 1

	for len(queue) > 0 {
		seg := queue[0]
		queue = queue[1:]

		switch seg {
		case "", ".":
			continue
		case "..":
			dir = filepath.Dir(dir)
			if !isInsideRoot(root, dir) {
				return errors.New("symlink chain traverses above extraction root")
			}
			continue
		}

		next := filepath.Join(dir, seg)
		if !isInsideRoot(root, next) {
			return errors.New("symlink chain escapes extraction root")
		}

		info, err := os.Lstat(next)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				// Continue walking remaining segments lexically to catch trailing escapes.
				dir = next
				continue
			}
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			hops++
			if hops > maxSymlinkHops {
				return errors.New("too many symlink hops")
			}
			linkTarget, err := os.Readlink(next)
			if err != nil {
				return err
			}
			if err := validateSymlinkTarget(root, next, linkTarget); err != nil {
				return err
			}
			linkSegs := splitSlashSegments(linkTarget)
			queue = append(linkSegs, queue...)
			continue
		}
		dir = next
	}
	return nil
}

func splitSlashSegments(p string) []string {
	return strings.Split(p, "/")
}

func isInsideRoot(root, candidate string) bool {
	rel, err := filepath.Rel(root, filepath.Clean(candidate))
	if err != nil {
		return false
	}
	return rel == "." || filepath.IsLocal(rel)
}

func extractRegularFile(f *zip.File, dst string, perm fs.FileMode, remaining int64) (int64, error) {
	rc, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer rc.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm|0o600)
	if err != nil {
		return 0, err
	}

	written, copyErr := io.Copy(out, io.LimitReader(rc, remaining+1))
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(dst)
		return 0, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dst)
		return 0, closeErr
	}
	if written > remaining {
		_ = os.Remove(dst)
		return 0, errors.New("archive exceeds max total extracted size (2 GiB)")
	}
	if err := os.Chmod(dst, perm); err != nil {
		return 0, err
	}
	return written, nil
}

func hasDrivePrefix(p string) bool {
	if len(p) < 2 {
		return false
	}
	c := p[0]
	isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
	return isAlpha && p[1] == ':'
}
