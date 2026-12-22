package updater

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	EnvHelper = "OMARCHY_UPDATER_HELPER"
	EnvTarget = "OMARCHY_UPDATER_TARGET"
	EnvStaged = "OMARCHY_UPDATER_STAGED"
	EnvPID    = "OMARCHY_UPDATER_PID"
	EnvReady  = "OMARCHY_UPDATER_READY"
	EnvLog    = "OMARCHY_UPDATER_LOG"

	parentExitTimeout  = 30 * time.Second
	helperReadyTimeout = 15 * time.Second
	helperPollInterval = 50 * time.Millisecond
	swapMaxAttempts    = 3
)

type processWaiter func(pid int, timeout time.Duration) error
type launcher func(target string) error

var (
	renameFunc     = os.Rename
	swapRetryDelay = 500 * time.Millisecond
)

// HandleHelperMode executes the detached self-update swap flow when invoked with
// OMARCHY_UPDATER_HELPER=1. It returns immediately in normal app launches.
func HandleHelperMode() {
	if os.Getenv(EnvHelper) != "1" {
		return
	}

	target := os.Getenv(EnvTarget)
	staged := os.Getenv(EnvStaged)
	pidStr := os.Getenv(EnvPID)
	readyPath := os.Getenv(EnvReady)
	logPath := os.Getenv(EnvLog)

	// Clear helper env vars immediately so relaunched processes never re-enter.
	for _, key := range []string{EnvHelper, EnvTarget, EnvStaged, EnvPID, EnvReady, EnvLog} {
		_ = os.Unsetenv(key)
	}

	logger, closeLog := openHelperLogger(logPath)
	defer closeLog()

	parentPID, err := strconv.Atoi(strings.TrimSpace(pidStr))
	if err != nil || parentPID < 0 {
		logger.Printf("invalid parent PID %q", pidStr)
		os.Exit(1)
	}

	if target == "" || staged == "" {
		logger.Printf("missing target (%q) or staged (%q) path", target, staged)
		os.Exit(1)
	}
	if info, err := os.Stat(target); err != nil || !info.IsDir() {
		logger.Printf("target bundle %q is not accessible: %v", target, err)
		os.Exit(1)
	}
	if info, err := os.Stat(staged); err != nil || !info.IsDir() {
		logger.Printf("staged bundle %q is not accessible: %v", staged, err)
		os.Exit(1)
	}

	if readyPath != "" {
		if err := os.WriteFile(readyPath, []byte("ready"), 0o600); err != nil {
			logger.Printf("failed to write readiness file %q: %v", readyPath, err)
			os.Exit(1)
		}
	}

	code := runHelperSwap(target, staged, parentPID, logPath, defaultProcessWaiter, defaultLauncher)
	os.Exit(code)
}

func runHelperSwap(target, staged string, parentPID int, logPath string, wait processWaiter, l launcher) int {
	logger, closeLog := openHelperLogger(logPath)
	defer closeLog()

	if wait == nil {
		wait = defaultProcessWaiter
	}
	if l == nil {
		l = defaultLauncher
	}

	if err := wait(parentPID, parentExitTimeout); err != nil {
		logger.Printf("parent PID %d did not exit in time: %v", parentPID, err)
		_ = l(target)
		return 1
	}

	if err := ValidateAppBundle(staged, target); err != nil {
		logger.Printf("staged bundle validation failed: %v", err)
		_ = l(target)
		return 1
	}

	backup := target + ".omarchy-backup"
	_ = os.RemoveAll(backup)

	if err := renameWithRetry(target, backup); err != nil {
		logger.Printf("failed to move target to backup: %v", err)
		_ = l(target)
		return 1
	}

	if err := renameOrCopy(staged, target); err != nil {
		logger.Printf("failed to install staged bundle: %v", err)
		_ = os.RemoveAll(target)
		if rerr := os.Rename(backup, target); rerr != nil {
			logger.Printf("failed to restore backup: %v", rerr)
		}
		_ = l(target)
		return 1
	}

	if err := ValidateAppBundle(target, backup); err != nil {
		logger.Printf("post-swap validation failed: %v", err)
		_ = os.RemoveAll(target)
		if rerr := os.Rename(backup, target); rerr != nil {
			logger.Printf("failed to restore backup: %v", rerr)
		}
		_ = l(target)
		return 1
	}

	if err := l(target); err != nil {
		logger.Printf("failed to relaunch updated app: %v", err)
		_ = os.RemoveAll(target)
		if rerr := os.Rename(backup, target); rerr != nil {
			logger.Printf("failed to restore backup: %v", rerr)
		}
		_ = l(target)
		return 1
	}

	_ = os.RemoveAll(backup)

	stagingDir := filepath.Dir(staged)
	if strings.HasPrefix(filepath.Base(stagingDir), stagingDirPrefix) {
		_ = os.RemoveAll(stagingDir)
	}
	return 0
}

// SpawnHelper launches a detached copy of the current executable in helper mode
// and waits until it signals readiness.
func SpawnHelper(target, staged string) error {
	exe, err := selfExecutable()
	if err != nil {
		return fmt.Errorf("locate executable for helper: %w", err)
	}

	readyFile, err := os.CreateTemp("", "omarchy-helper-ready-*")
	if err != nil {
		return fmt.Errorf("create readiness file: %w", err)
	}
	readyPath := readyFile.Name()
	_ = readyFile.Close()
	defer os.Remove(readyPath)

	logPath := filepath.Join(os.TempDir(), "omarchy-updater.log")

	cmd := exec.Command(exe)
	cmd.Env = buildHelperEnv(os.Environ(), map[string]string{
		EnvHelper: "1",
		EnvTarget: target,
		EnvStaged: staged,
		EnvPID:    strconv.Itoa(os.Getpid()),
		EnvReady:  readyPath,
		EnvLog:    logPath,
	})
	applyDetachAttrs(cmd)

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start updater helper: %w", err)
	}

	exited := make(chan error, 1)
	go func() {
		exited <- cmd.Wait()
	}()

	deadline := time.Now().Add(helperReadyTimeout)
	for {
		data, readErr := os.ReadFile(readyPath)
		if readErr == nil && strings.TrimSpace(string(data)) == "ready" {
			return nil
		}

		select {
		case waitErr := <-exited:
			if waitErr != nil {
				return fmt.Errorf("updater helper exited before becoming ready: %w", waitErr)
			}
			return errors.New("updater helper exited before signaling ready")
		default:
		}

		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			return errors.New("timed out waiting for updater helper readiness")
		}
		time.Sleep(helperPollInterval)
	}
}

func buildHelperEnv(base []string, overrides map[string]string) []string {
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		key, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if _, skip := overrides[key]; skip {
			continue
		}
		out = append(out, kv)
	}
	for k, v := range overrides {
		out = append(out, k+"="+v)
	}
	return out
}

func defaultProcessWaiter(pid int, timeout time.Duration) error {
	if pid <= 0 {
		return nil
	}
	deadline := time.Now().Add(timeout)
	for {
		if !platformIsAlive(pid) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("process %d still running after %s", pid, timeout)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func defaultLauncher(target string) error {
	if runtime.GOOS != "darwin" {
		return errors.New("relaunching .app bundles is only supported on macOS")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "open", "-n", target)
	applyDetachAttrs(cmd)
	return cmd.Run()
}

func renameWithRetry(src, dst string) error {
	var err error
	for attempt := 0; attempt < swapMaxAttempts; attempt++ {
		err = os.Rename(src, dst)
		if err == nil {
			return nil
		}
		if attempt < swapMaxAttempts-1 && swapRetryDelay > 0 {
			time.Sleep(swapRetryDelay)
		}
	}
	return err
}

func renameOrCopy(src, dst string) error {
	var err error
	for attempt := 0; attempt < swapMaxAttempts; attempt++ {
		err = renameFunc(src, dst)
		if err == nil {
			return nil
		}
		if isCrossDevice(err) {
			if copyErr := copyDirTree(src, dst); copyErr != nil {
				return fmt.Errorf("cross-device copy failed: %w", copyErr)
			}
			_ = os.RemoveAll(src)
			return nil
		}
		if attempt < swapMaxAttempts-1 && swapRetryDelay > 0 {
			time.Sleep(swapRetryDelay)
		}
	}
	return err
}

func copyDirTree(src, dst string) error {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, srcInfo.Mode().Perm()|0o700); err != nil {
		return err
	}

	return filepath.WalkDir(src, func(curr string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, curr)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		outPath := filepath.Join(dst, rel)

		info, err := d.Info()
		if err != nil {
			return err
		}
		mode := info.Mode()

		switch {
		case mode&os.ModeSymlink != 0:
			target, err := os.Readlink(curr)
			if err != nil {
				return err
			}
			return os.Symlink(target, outPath)
		case d.IsDir():
			return os.MkdirAll(outPath, mode.Perm()|0o700)
		case mode.IsRegular():
			return copyFile(curr, outPath, mode.Perm())
		default:
			return fmt.Errorf("unsupported file type %s at %q", mode.Type(), curr)
		}
	})
}

func copyFile(src, dst string, perm fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm|0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(dst)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dst)
		return closeErr
	}
	return os.Chmod(dst, perm)
}

func openHelperLogger(logPath string) (*log.Logger, func()) {
	if logPath == "" {
		return log.New(io.Discard, "", 0), func() {}
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return log.New(io.Discard, "", 0), func() {}
	}
	return log.New(f, "omarchy-updater: ", log.LstdFlags|log.LUTC), func() { _ = f.Close() }
}
