import React, { useState } from "react";
import {
  AdapterInfo,
  CacheInfo,
  LiveStatus,
  Settings,
  UpdateStatus,
  formatBytes,
} from "../types";

interface AdaptersPanelProps {
  adapters: AdapterInfo[];
  settings: Settings;
  live: LiveStatus;
  cacheInfo: CacheInfo;
  updateStatus: UpdateStatus;
  onUpdateSettings: (next: Settings) => void;
  onPickVault: () => void;
  onPickHookScript: () => void;
  onRevert: () => void;
  onClearCache: () => void;
  onCheckForUpdates: () => void;
  onInstallUpdate: () => void;
  onClearSkippedUpdate: () => void;
  onOpenExternalURL: (url: string) => void;
  onCopy: (text: string, label: string) => void;
}

const Toggle: React.FC<{ on: boolean; onToggle: () => void; label: string }> = ({
  on,
  onToggle,
  label,
}) => (
  <button
    type="button"
    className={`toggle ${on ? "on" : ""}`}
    onClick={onToggle}
    aria-label={label}
    aria-pressed={on}
  >
    <span className="toggle-knob" />
  </button>
);

const CATEGORY_ORDER = ["System", "Terminals", "Editors", "TUI & Bars", "Apps", "Hooks"];

export const AdaptersPanel: React.FC<AdaptersPanelProps> = ({
  adapters,
  settings,
  live,
  cacheInfo,
  updateStatus,
  onUpdateSettings,
  onPickVault,
  onPickHookScript,
  onRevert,
  onClearCache,
  onCheckForUpdates,
  onInstallUpdate,
  onClearSkippedUpdate,
  onOpenExternalURL,
  onCopy,
}) => {
  const [confirmRevert, setConfirmRevert] = useState(false);

  const updateBusy =
    updateStatus.state === "checking" ||
    updateStatus.state === "downloading" ||
    updateStatus.state === "verifying" ||
    updateStatus.state === "installing" ||
    updateStatus.state === "restarting";

  const formatLastChecked = (iso: string) => {
    if (!iso) return "Never checked";
    const dt = new Date(iso);
    if (Number.isNaN(dt.getTime())) return iso;
    return dt.toLocaleString(undefined, {
      dateStyle: "medium",
      timeStyle: "short",
    });
  };

  const updateSummary = (() => {
    switch (updateStatus.state) {
      case "checking":
        return "Checking GitHub Releases…";
      case "up_to_date":
        return "You are up to date.";
      case "available":
        return `Version v${updateStatus.latest_version} is available.`;
      case "downloading":
        return `Downloading v${updateStatus.latest_version} (${updateStatus.download_percent}%)…`;
      case "verifying":
        return `Verifying SHA-256 checksum for v${updateStatus.latest_version}…`;
      case "installing":
        return `Installing v${updateStatus.latest_version}…`;
      case "restarting":
        return `Restarting into v${updateStatus.latest_version}…`;
      case "error":
        return updateStatus.error || "Update check failed.";
      default:
        return "Checks GitHub Releases once a day for new versions.";
    }
  })();

  const toggleAdapter = (id: string) => {
    const nextAdapters = { ...(settings.adapters ?? {}) };
    nextAdapters[id] = !nextAdapters[id];
    onUpdateSettings({ ...settings, adapters: nextAdapters });
  };

  const setAdapterOption = (id: string, key: string, value: string) => {
    const opts = { ...(settings.adapter_options ?? {}) };
    opts[id] = { ...(opts[id] ?? {}), [key]: value };
    onUpdateSettings({ ...settings, adapter_options: opts });
  };

  const enableDetected = () => {
    const nextAdapters = { ...(settings.adapters ?? {}) };
    for (const a of adapters) {
      if (a.installed && a.category !== "Hooks" && a.id !== "macos-accent") {
        nextAdapters[a.id] = true;
      }
    }
    onUpdateSettings({ ...settings, adapters: nextAdapters });
  };

  const grouped = CATEGORY_ORDER.map((cat) => ({
    category: cat,
    items: adapters.filter((a) => a.category === cat),
  })).filter((g) => g.items.length > 0);

  return (
    <div className="panel-stack">
      <div className="card">
        <div className="card-heading">
          <div>
            <h2>System &amp; Safety Controls</h2>
            <p className="card-subtitle">
              All adapters are non-destructive and skip symlinked dotfiles automatically.
            </p>
          </div>
          <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
            <button className="btn btn-sm" onClick={enableDetected}>
              Enable Detected Apps
            </button>
            {confirmRevert ? (
              <>
                <button
                  className="btn btn-sm btn-danger"
                  onClick={() => {
                    setConfirmRevert(false);
                    onRevert();
                  }}
                >
                  Confirm Revert
                </button>
                <button className="btn btn-sm" onClick={() => setConfirmRevert(false)}>
                  Cancel
                </button>
              </>
            ) : (
              <button
                className="btn btn-sm btn-danger"
                disabled={!live.has_original_state}
                onClick={() => setConfirmRevert(true)}
              >
                Revert to Original Mac State
              </button>
            )}
          </div>
        </div>

        <div className="control-grid">
          <div className="setting-row">
            <div className="setting-text">
              <span className="setting-title">Launch at Login</span>
              <span className="setting-desc">
                Start Omarchy Themes for Mac in the menu bar via macOS Login Items.
              </span>
            </div>
            <Toggle
              on={settings.launch_at_login}
              label="Launch at login"
              onToggle={() =>
                onUpdateSettings({ ...settings, launch_at_login: !settings.launch_at_login })
              }
            />
          </div>

          <div className="setting-row">
            <div className="setting-text">
              <span className="setting-title">Cached Theme Media</span>
              <span className="setting-desc">
                {formatBytes(cacheInfo.bytes)} across {cacheInfo.theme_count} theme(s) (
                {cacheInfo.file_count} files).
              </span>
            </div>
            <button className="btn btn-sm" onClick={onClearCache}>
              Clear Unused
            </button>
          </div>
        </div>
      </div>

      <div className="card">
        <div className="card-heading">
          <div>
            <h2>Software Updates</h2>
            <p className="card-subtitle">
              Version v{updateStatus.current_version || "0.3.0"} · {updateSummary}
            </p>
          </div>
          <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
            <button className="btn btn-sm" disabled={updateBusy} onClick={onCheckForUpdates}>
              {updateStatus.state === "checking" ? "Checking…" : "Check Now"}
            </button>
            {updateStatus.state === "available" && updateStatus.can_self_install && (
              <button className="btn btn-sm btn-primary" onClick={onInstallUpdate}>
                Install &amp; Restart
              </button>
            )}
            {updateStatus.state === "available" &&
              !updateStatus.can_self_install &&
              updateStatus.release_url && (
                <button
                  className="btn btn-sm btn-primary"
                  onClick={() => onOpenExternalURL(updateStatus.release_url)}
                >
                  Download on GitHub
                </button>
              )}
          </div>
        </div>

        <div className="control-grid">
          <div className="setting-row">
            <div className="setting-text">
              <span className="setting-title">Check Automatically (Daily)</span>
              <span className="setting-desc">
                Checks GitHub Releases once every 24 hours for new versions.
              </span>
            </div>
            <Toggle
              on={settings.updates?.auto_check ?? true}
              label="Check for updates daily"
              onToggle={() =>
                onUpdateSettings({
                  ...settings,
                  updates: {
                    auto_check: !(settings.updates?.auto_check ?? true),
                    last_checked_at: settings.updates?.last_checked_at ?? "",
                    skipped_version: settings.updates?.skipped_version ?? "",
                  },
                })
              }
            />
          </div>

          <div className="setting-row">
            <div className="setting-text">
              <span className="setting-title">Update Status</span>
              <span className="setting-desc">
                Last checked:{" "}
                {formatLastChecked(updateStatus.last_checked_at || settings.updates?.last_checked_at || "")}
              </span>
              {!updateStatus.can_self_install && updateStatus.install_block_reason && (
                <span className="hint-note">{updateStatus.install_block_reason}</span>
              )}
              {(updateStatus.skipped_version || settings.updates?.skipped_version) && (
                <span className="hint-note" style={{ display: "flex", gap: 6, alignItems: "center" }}>
                  <span className="badge badge-soft">
                    Skipped v{updateStatus.skipped_version || settings.updates?.skipped_version}
                  </span>
                </span>
              )}
            </div>
            {(updateStatus.skipped_version || settings.updates?.skipped_version) ? (
              <button className="btn btn-sm" onClick={onClearSkippedUpdate}>
                Reset
              </button>
            ) : updateStatus.state === "up_to_date" ? (
              <span className="badge badge-ok">Current</span>
            ) : updateStatus.state === "available" ? (
              <span className="badge badge-intro">v{updateStatus.latest_version}</span>
            ) : null}
          </div>
        </div>
      </div>

      {grouped.map((group) => (
        <div key={group.category} className="card">
          <h3 className="section-label" style={{ marginBottom: 0 }}>
            {group.category}
          </h3>
          <div className="adapter-grid">
            {group.items.map((a) => {
              const enabled = Boolean(settings.adapters?.[a.id]);
              const opts = settings.adapter_options?.[a.id] ?? {};
              return (
                <div key={a.id} className={`adapter-card ${a.installed ? "installed" : ""}`}>
                  <div className="adapter-head">
                    <div>
                      <div className="adapter-name">
                        <span>{a.name}</span>
                        {a.installed ? (
                          <span className="badge badge-ok">Installed</span>
                        ) : (
                          <span className="badge badge-soft">Not Detected</span>
                        )}
                        {a.live_reload && <span className="badge badge-soft">Live Reload</span>}
                      </div>
                    </div>
                    <Toggle
                      on={enabled}
                      label={`Enable ${a.name}`}
                      onToggle={() => toggleAdapter(a.id)}
                    />
                  </div>

                  <div className="setting-desc">{a.description}</div>

                  {a.target_path && (
                    <div className="hint-note">
                      Writes: <code>{a.target_path}</code>
                    </div>
                  )}

                  {a.setup_hint && (
                    <div className="code-snippet">
                      <span title={a.setup_hint}>{a.setup_hint}</span>
                      <button
                        className="btn btn-sm"
                        style={{ padding: "2px 6px", fontSize: 10 }}
                        onClick={() => onCopy(a.setup_hint, `${a.name} snippet`)}
                      >
                        Copy
                      </button>
                    </div>
                  )}

                  {a.id === "ghostty" && enabled && (
                    <div style={{ display: "flex", flexDirection: "column", gap: 6 }}>
                      <label className="hint-note" style={{ display: "flex", gap: 6, alignItems: "center" }}>
                        <input
                          type="checkbox"
                          checked={opts.autoWireConfig === "true"}
                          onChange={(e) =>
                            setAdapterOption("ghostty", "autoWireConfig", String(e.target.checked))
                          }
                        />
                        Auto-wire managed block in ~/.config/ghostty/config
                      </label>
                      <label className="hint-note" style={{ display: "flex", gap: 6, alignItems: "center" }}>
                        <input
                          type="checkbox"
                          checked={opts.liveReloadSignal === "true"}
                          onChange={(e) =>
                            setAdapterOption("ghostty", "liveReloadSignal", String(e.target.checked))
                          }
                        />
                        Send SIGUSR2 reload (may reset active tmux/SSH modes)
                      </label>
                    </div>
                  )}

                  {a.id === "obsidian" && (
                    <div style={{ display: "flex", gap: 6, alignItems: "center" }}>
                      <button className="btn btn-sm" onClick={onPickVault}>
                        Choose Vault…
                      </button>
                      <span className="hint-note" style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                        {opts.vaultPath || "No vault selected"}
                      </span>
                    </div>
                  )}

                  {a.id === "custom-hook" && (
                    <div style={{ display: "flex", gap: 6, alignItems: "center" }}>
                      <button className="btn btn-sm" onClick={onPickHookScript}>
                        Choose Script…
                      </button>
                      <span className="hint-note" style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                        {opts.scriptPath || "No script selected"}
                      </span>
                    </div>
                  )}

                  {a.notes && <div className="hint-note">{a.notes}</div>}
                </div>
              );
            })}
          </div>
        </div>
      ))}

      <div className="card">
        <div className="card-heading">
          <div>
            <h2>Universal Palette Export</h2>
            <p className="card-subtitle">
              Every theme apply also writes <code>~/.config/omarchy-themes-for-mac/palette.json</code>,{" "}
              <code>colors.sh</code> (with <code>FZF_DEFAULT_OPTS</code>), and{" "}
              <code>current.json</code> for your own scripts.
            </p>
          </div>
        </div>
      </div>
    </div>
  );
};
