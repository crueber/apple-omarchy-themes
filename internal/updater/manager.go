package updater

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	defaultCheckInterval = 24 * time.Hour
	defaultStartupDelay  = 15 * time.Second
	defaultPollInterval  = 30 * time.Minute
	staleStagingMaxAge   = 24 * time.Hour
)

// Status represents the serialized updater state exposed to the frontend and tray.
type Status struct {
	State              string `json:"state"`
	CurrentVersion     string `json:"current_version"`
	LatestVersion      string `json:"latest_version"`
	ReleaseName        string `json:"release_name"`
	ReleaseNotes       string `json:"release_notes"`
	ReleaseURL         string `json:"release_url"`
	PublishedAt        string `json:"published_at"`
	AssetName          string `json:"asset_name"`
	AssetSize          int64  `json:"asset_size"`
	LastCheckedAt      string `json:"last_checked_at"`
	SkippedVersion     string `json:"skipped_version"`
	CanSelfInstall     bool   `json:"can_self_install"`
	InstallBlockReason string `json:"install_block_reason"`
	DownloadWritten    int64  `json:"download_written"`
	DownloadTotal      int64  `json:"download_total"`
	DownloadPercent    int    `json:"download_percent"`
	Error              string `json:"error"`
}

// Progress reports incremental download/install progress to listeners.
type Progress struct {
	Written int64  `json:"written"`
	Total   int64  `json:"total"`
	Percent int    `json:"percent"`
	Phase   string `json:"phase"`
}

// Config configures a Manager.
type Config struct {
	CurrentVersion   string
	Repository       string
	APIBaseURL       string
	CheckInterval    time.Duration
	StartupDelay     time.Duration
	PollInterval     time.Duration
	AutoCheck        bool
	LastCheckedAt    time.Time
	SkippedVersion   string
	HTTPClient       *http.Client
	AllowHTTP        bool
	Now              func() time.Time
	OnCheckRecorded  func(time.Time)
	OnSkippedChanged func(string)
	OnStatus         func(Status)
	OnProgress       func(Progress)
	OnQuit           func()
}

// Manager coordinates scheduled and manual update checks, downloads,
// verification, and detached helper-based installation.
type Manager struct {
	currentVersion string
	repository     string
	apiBaseURL     string
	checkInterval  time.Duration
	startupDelay   time.Duration
	pollInterval   time.Duration
	httpClient     *http.Client
	allowHTTP      bool
	now            func() time.Time

	onCheckRecorded  func(time.Time)
	onSkippedChanged func(string)
	onStatus         func(Status)
	onProgress       func(Progress)
	onQuit           func()

	opMu sync.Mutex

	mu             sync.Mutex
	autoCheck      bool
	lastChecked    time.Time
	skippedVersion string
	pending        *Release
	status         Status
	started        bool
	cancel         context.CancelFunc

	wg       sync.WaitGroup
	stopOnce sync.Once
}

// NewManager creates a new Manager with defaults applied.
func NewManager(cfg Config) *Manager {
	repo := strings.TrimSpace(cfg.Repository)
	if repo == "" {
		repo = DefaultRepository
	}
	apiBase := strings.TrimSpace(cfg.APIBaseURL)
	if apiBase == "" {
		apiBase = DefaultAPIBaseURL
	}
	checkInterval := cfg.CheckInterval
	if checkInterval <= 0 {
		checkInterval = defaultCheckInterval
	}
	startupDelay := cfg.StartupDelay
	if startupDelay <= 0 {
		startupDelay = defaultStartupDelay
	}
	pollInterval := cfg.PollInterval
	if pollInterval <= 0 {
		pollInterval = defaultPollInterval
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}

	skipped := normalizeSkipped(cfg.SkippedVersion)
	lastChecked := cfg.LastCheckedAt
	lastCheckedStr := ""
	if !lastChecked.IsZero() {
		lastChecked = lastChecked.UTC()
		lastCheckedStr = lastChecked.Format(time.RFC3339)
	}

	return &Manager{
		currentVersion:   strings.TrimSpace(cfg.CurrentVersion),
		repository:       repo,
		apiBaseURL:       apiBase,
		checkInterval:    checkInterval,
		startupDelay:     startupDelay,
		pollInterval:     pollInterval,
		httpClient:       httpClient,
		allowHTTP:        cfg.AllowHTTP,
		now:              nowFn,
		onCheckRecorded:  cfg.OnCheckRecorded,
		onSkippedChanged: cfg.OnSkippedChanged,
		onStatus:         cfg.OnStatus,
		onProgress:       cfg.OnProgress,
		onQuit:           cfg.OnQuit,
		autoCheck:        cfg.AutoCheck,
		lastChecked:      lastChecked,
		skippedVersion:   skipped,
		status: Status{
			State:          "idle",
			CurrentVersion: strings.TrimSpace(cfg.CurrentVersion),
			LastCheckedAt:  lastCheckedStr,
			SkippedVersion: skipped,
		},
	}
}

// Start cleans stale staging directories and starts the background check scheduler.
func (m *Manager) Start() {
	CleanupStaleStagingDirs(staleStagingMaxAge)

	m.mu.Lock()
	if m.started {
		m.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.started = true
	m.wg.Add(1)
	m.mu.Unlock()

	go func() {
		defer m.wg.Done()

		timer := time.NewTimer(m.startupDelay)
		defer timer.Stop()

		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}

		_, _ = m.Check(ctx, false)

		ticker := time.NewTicker(m.pollInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_, _ = m.Check(ctx, false)
			}
		}
	}()
}

// Stop idempotently stops the background scheduler and waits for it to exit.
func (m *Manager) Stop() {
	m.stopOnce.Do(func() {
		m.mu.Lock()
		cancel := m.cancel
		m.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		m.wg.Wait()
	})
}

// SyncPreferences updates the in-memory auto-check and skipped-version settings.
func (m *Manager) SyncPreferences(autoCheck bool, skippedVersion string) {
	norm := normalizeSkipped(skippedVersion)
	m.mu.Lock()
	m.autoCheck = autoCheck
	m.skippedVersion = norm
	m.status.SkippedVersion = norm
	m.mu.Unlock()
}

// Status returns a thread-safe snapshot of the updater status with refreshed
// self-install capability fields.
func (m *Manager) Status() Status {
	_, canInstall, reason := CheckSelfInstall()
	m.mu.Lock()
	m.status.CanSelfInstall = canInstall
	m.status.InstallBlockReason = reason
	snap := m.status
	m.mu.Unlock()
	return snap
}

// Check queries GitHub for the latest release. When manual is false, it skips
// the HTTP request if auto-check is disabled or within CheckInterval.
func (m *Manager) Check(ctx context.Context, manual bool) (Status, error) {
	if !m.opMu.TryLock() {
		return m.Status(), nil
	}
	defer m.opMu.Unlock()

	if !manual {
		m.mu.Lock()
		autoCheck := m.autoCheck
		lastChecked := m.lastChecked
		m.mu.Unlock()

		if !autoCheck {
			return m.Status(), nil
		}
		if !lastChecked.IsZero() && m.now().Sub(lastChecked) < m.checkInterval {
			return m.Status(), nil
		}
	}

	m.mu.Lock()
	m.status.State = "checking"
	m.status.Error = ""
	m.status.DownloadWritten = 0
	m.status.DownloadTotal = 0
	m.status.DownloadPercent = 0
	m.mu.Unlock()
	m.emitStatus()

	rel, err := FetchLatestRelease(ctx, m.httpClient, m.apiBaseURL, m.repository, m.currentVersion)
	if err != nil {
		m.mu.Lock()
		m.status.State = "error"
		m.status.Error = err.Error()
		m.mu.Unlock()
		return m.emitStatus(), err
	}

	checkedAt := m.now().UTC()
	m.mu.Lock()
	m.lastChecked = checkedAt
	m.status.LastCheckedAt = checkedAt.Format(time.RFC3339)
	skipped := m.skippedVersion
	m.mu.Unlock()

	if m.onCheckRecorded != nil {
		m.onCheckRecorded(checkedAt)
	}

	if rel == nil || !IsNewer(rel.Version, m.currentVersion) {
		m.mu.Lock()
		m.pending = nil
		clearReleaseFields(&m.status)
		m.status.State = "up_to_date"
		m.status.Error = ""
		m.mu.Unlock()
		return m.emitStatus(), nil
	}

	if !manual && skipped != "" && Normalize(rel.Version) == Normalize(skipped) {
		m.mu.Lock()
		m.pending = nil
		clearReleaseFields(&m.status)
		m.status.State = "up_to_date"
		m.status.Error = ""
		m.mu.Unlock()
		return m.emitStatus(), nil
	}

	m.mu.Lock()
	m.pending = rel
	m.status.State = "available"
	m.status.Error = ""
	m.status.LatestVersion = rel.Version
	m.status.ReleaseName = rel.Name
	m.status.ReleaseNotes = rel.Notes
	m.status.ReleaseURL = rel.HTMLURL
	m.status.PublishedAt = rel.PublishedAt
	m.status.AssetName = rel.AssetName
	m.status.AssetSize = rel.AssetSize
	m.mu.Unlock()
	return m.emitStatus(), nil
}

// Install downloads, verifies, extracts, validates, and spawns the detached
// helper to install the pending update.
func (m *Manager) Install(ctx context.Context) error {
	if !m.opMu.TryLock() {
		return errors.New("another update operation is already in progress")
	}
	defer m.opMu.Unlock()

	m.mu.Lock()
	rel := m.pending
	m.mu.Unlock()
	if rel == nil {
		return errors.New("no update available to install")
	}

	target, canInstall, reason := CheckSelfInstall()
	if !canInstall {
		return errors.New(reason)
	}

	stagingDir, err := os.MkdirTemp("", stagingDirPrefix+"*")
	if err != nil {
		return m.failInstall(err)
	}
	keepStaging := false
	defer func() {
		if !keepStaging {
			_ = os.RemoveAll(stagingDir)
		}
	}()

	m.mu.Lock()
	m.status.State = "downloading"
	m.status.Error = ""
	m.status.DownloadWritten = 0
	m.status.DownloadTotal = rel.AssetSize
	m.status.DownloadPercent = 0
	m.mu.Unlock()
	m.emitStatus()
	m.emitProgress(Progress{Written: 0, Total: rel.AssetSize, Percent: 0, Phase: "downloading"})

	zipPath := filepath.Join(stagingDir, filepath.Base(rel.AssetName))
	err = DownloadAndVerify(ctx, m.httpClient, rel.AssetURL, rel.SHA256, zipPath, rel.AssetSize, m.allowHTTP, func(written, total int64) {
		pct := calcPercent(written, total)
		m.mu.Lock()
		m.status.DownloadWritten = written
		m.status.DownloadTotal = total
		m.status.DownloadPercent = pct
		m.mu.Unlock()
		m.emitProgress(Progress{
			Written: written,
			Total:   total,
			Percent: pct,
			Phase:   "downloading",
		})
	})
	if err != nil {
		return m.failInstall(err)
	}

	m.mu.Lock()
	m.status.State = "verifying"
	m.mu.Unlock()
	m.emitStatus()
	m.emitProgress(Progress{Written: rel.AssetSize, Total: rel.AssetSize, Percent: 100, Phase: "verifying"})

	extractDir := filepath.Join(stagingDir, "extracted")
	m.emitProgress(Progress{Written: rel.AssetSize, Total: rel.AssetSize, Percent: 100, Phase: "extracting"})
	stagedApp, err := ExtractAppFromZip(zipPath, extractDir)
	if err != nil {
		return m.failInstall(err)
	}

	m.mu.Lock()
	m.status.State = "installing"
	m.mu.Unlock()
	m.emitStatus()

	if err := ValidateAppBundle(stagedApp, target); err != nil {
		return m.failInstall(err)
	}

	m.mu.Lock()
	m.status.State = "restarting"
	m.mu.Unlock()
	m.emitStatus()
	m.emitProgress(Progress{Written: rel.AssetSize, Total: rel.AssetSize, Percent: 100, Phase: "restarting"})

	if err := SpawnHelper(target, stagedApp); err != nil {
		return m.failInstall(err)
	}

	keepStaging = true
	if m.onQuit != nil {
		m.onQuit()
	}
	return nil
}

// SkipVersion persists the given version as skipped and suppresses an active
// "available" status if it matches.
func (m *Manager) SkipVersion(ver string) Status {
	norm := normalizeSkipped(ver)
	m.mu.Lock()
	m.skippedVersion = norm
	m.status.SkippedVersion = norm
	changed := false
	if m.status.State == "available" && norm != "" && Normalize(m.status.LatestVersion) == Normalize(norm) {
		m.pending = nil
		clearReleaseFields(&m.status)
		m.status.State = "up_to_date"
		m.status.Error = ""
		changed = true
	}
	m.mu.Unlock()

	if m.onSkippedChanged != nil {
		m.onSkippedChanged(norm)
	}
	if changed {
		return m.emitStatus()
	}
	return m.Status()
}

// ClearSkippedVersion clears any persisted skipped version.
func (m *Manager) ClearSkippedVersion() Status {
	m.mu.Lock()
	m.skippedVersion = ""
	m.status.SkippedVersion = ""
	m.mu.Unlock()

	if m.onSkippedChanged != nil {
		m.onSkippedChanged("")
	}
	return m.Status()
}

func (m *Manager) failInstall(err error) error {
	m.mu.Lock()
	m.status.State = "error"
	m.status.Error = err.Error()
	m.mu.Unlock()
	m.emitStatus()
	return err
}

func (m *Manager) emitStatus() Status {
	snap := m.Status()
	if m.onStatus != nil {
		m.onStatus(snap)
	}
	return snap
}

func (m *Manager) emitProgress(p Progress) {
	if m.onProgress != nil {
		m.onProgress(p)
	}
}

func clearReleaseFields(s *Status) {
	s.LatestVersion = ""
	s.ReleaseName = ""
	s.ReleaseNotes = ""
	s.ReleaseURL = ""
	s.PublishedAt = ""
	s.AssetName = ""
	s.AssetSize = 0
}

func normalizeSkipped(raw string) string {
	return strings.TrimPrefix(strings.TrimSpace(raw), "v")
}

func calcPercent(written, total int64) int {
	if total <= 0 {
		return 0
	}
	pct := int((written * 100) / total)
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}
