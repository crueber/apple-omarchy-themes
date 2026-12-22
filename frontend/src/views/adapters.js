import { createToggle, el, setChildren } from "../dom.js";
import { CATEGORY_ORDER, formatBytes, formatLastChecked } from "../constants.js";

export function createAdaptersView({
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
}) {
  let state = {
    adapters: [],
    settings: null,
    live: null,
    cacheInfo: null,
    updateStatus: null,
  };
  let confirmRevert = false;

  const systemCard = el("div", { className: "card" });
  const updatesCard = el("div", { className: "card" });
  const groupsSlot = el("div", { style: { display: "flex", flexDirection: "column", gap: "16px" } });
  const exportCard = el(
    "div",
    { className: "card" },
    el(
      "div",
      { className: "card-heading" },
      el(
        "div",
        null,
        el("h2", null, "Universal Palette Export"),
        el(
          "p",
          { className: "card-subtitle" },
          "Every theme apply also writes ",
          el("code", null, "~/.config/omarchy-themes-for-mac/palette.json"),
          ", ",
          el("code", null, "colors.sh"),
          " (with ",
          el("code", null, "FZF_DEFAULT_OPTS"),
          "), and ",
          el("code", null, "current.json"),
          " for your own scripts."
        )
      )
    )
  );

  const root = el("div", { className: "panel-stack" }, systemCard, updatesCard, groupsSlot, exportCard);

  function toggleAdapter(id) {
    const settings = state.settings;
    const nextAdapters = { ...(settings.adapters ?? {}) };
    nextAdapters[id] = !nextAdapters[id];
    onUpdateSettings({ ...settings, adapters: nextAdapters });
  }

  function setAdapterOption(id, key, value) {
    const settings = state.settings;
    const opts = { ...(settings.adapter_options ?? {}) };
    opts[id] = { ...(opts[id] ?? {}), [key]: value };
    onUpdateSettings({ ...settings, adapter_options: opts });
  }

  function enableDetected() {
    const settings = state.settings;
    const nextAdapters = { ...(settings.adapters ?? {}) };
    for (const a of state.adapters) {
      if (a.installed && a.category !== "Hooks" && a.id !== "macos-accent") {
        nextAdapters[a.id] = true;
      }
    }
    onUpdateSettings({ ...settings, adapters: nextAdapters });
  }

  function getUpdateSummary(up) {
    switch (up.state) {
      case "checking":
        return "Checking GitHub Releases…";
      case "up_to_date":
        return "You are up to date.";
      case "available":
        return `Version v${up.latest_version} is available.`;
      case "downloading":
        return `Downloading v${up.latest_version} (${up.download_percent}%)…`;
      case "verifying":
        return `Verifying SHA-256 checksum for v${up.latest_version}…`;
      case "installing":
        return `Installing v${up.latest_version}…`;
      case "restarting":
        return `Restarting into v${up.latest_version}…`;
      case "error":
        return up.error || "Update check failed.";
      default:
        return "Checks GitHub Releases once a day for new versions.";
    }
  }

  function renderSystemCard() {
    const settings = state.settings;
    const live = state.live || {};
    const ci = state.cacheInfo || { bytes: 0, theme_count: 0, file_count: 0 };

    setChildren(
      systemCard,
      el(
        "div",
        { className: "card-heading" },
        el(
          "div",
          null,
          el("h2", null, "System & Safety Controls"),
          el(
            "p",
            { className: "card-subtitle" },
            "All adapters are non-destructive and skip symlinked dotfiles automatically."
          )
        ),
        el(
          "div",
          { style: { display: "flex", gap: "8px", flexWrap: "wrap" } },
          el("button", { type: "button", className: "btn btn-sm", onClick: enableDetected }, "Enable Detected Apps"),
          ...(confirmRevert
            ? [
                el(
                  "button",
                  {
                    type: "button",
                    className: "btn btn-sm btn-danger",
                    onClick: () => {
                      confirmRevert = false;
                      renderSystemCard();
                      onRevert();
                    },
                  },
                  "Confirm Revert"
                ),
                el(
                  "button",
                  {
                    type: "button",
                    className: "btn btn-sm",
                    onClick: () => {
                      confirmRevert = false;
                      renderSystemCard();
                    },
                  },
                  "Cancel"
                ),
              ]
            : [
                el(
                  "button",
                  {
                    type: "button",
                    className: "btn btn-sm btn-danger",
                    disabled: !live.has_original_state,
                    onClick: () => {
                      confirmRevert = true;
                      renderSystemCard();
                    },
                  },
                  "Revert to Original Mac State"
                ),
              ])
        )
      ),
      el(
        "div",
        { className: "control-grid" },
        el(
          "div",
          { className: "setting-row" },
          el(
            "div",
            { className: "setting-text" },
            el("span", { className: "setting-title" }, "Launch at Login"),
            el(
              "span",
              { className: "setting-desc" },
              "Start Omarchy Themes for Mac in the menu bar via macOS Login Items."
            )
          ),
          createToggle({
            on: Boolean(settings.launch_at_login),
            label: "Launch at login",
            onToggle: () =>
              onUpdateSettings({ ...settings, launch_at_login: !settings.launch_at_login }),
          })
        ),
        el(
          "div",
          { className: "setting-row" },
          el(
            "div",
            { className: "setting-text" },
            el("span", { className: "setting-title" }, "Cached Theme Media"),
            el(
              "span",
              { className: "setting-desc" },
              `${formatBytes(ci.bytes)} across ${ci.theme_count} theme(s) (${ci.file_count} files).`
            )
          ),
          el("button", { type: "button", className: "btn btn-sm", onClick: () => onClearCache() }, "Clear Unused")
        )
      )
    );
  }

  function renderUpdatesCard() {
    const settings = state.settings;
    const up = state.updateStatus || {};
    const updateBusy =
      up.state === "checking" ||
      up.state === "downloading" ||
      up.state === "verifying" ||
      up.state === "installing" ||
      up.state === "restarting";
    const skipped = up.skipped_version || settings.updates?.skipped_version || "";
    const autoCheck = settings.updates?.auto_check ?? true;
    const lastChecked = up.last_checked_at || settings.updates?.last_checked_at || "";

    setChildren(
      updatesCard,
      el(
        "div",
        { className: "card-heading" },
        el(
          "div",
          null,
          el("h2", null, "Software Updates"),
          el(
            "p",
            { className: "card-subtitle" },
            `Version v${up.current_version || "0.3.2"} · ${getUpdateSummary(up)}`
          )
        ),
        el(
          "div",
          { style: { display: "flex", gap: "8px", flexWrap: "wrap" } },
          el(
            "button",
            {
              type: "button",
              className: "btn btn-sm",
              disabled: updateBusy,
              onClick: () => onCheckForUpdates(),
            },
            up.state === "checking" ? "Checking…" : "Check Now"
          ),
          up.state === "available" &&
            up.can_self_install &&
            el(
              "button",
              {
                type: "button",
                className: "btn btn-sm btn-primary",
                onClick: () => onInstallUpdate(),
              },
              "Install & Restart"
            ),
          up.state === "available" &&
            !up.can_self_install &&
            up.release_url &&
            el(
              "button",
              {
                type: "button",
                className: "btn btn-sm btn-primary",
                onClick: () => onOpenExternalURL(up.release_url),
              },
              "Download on GitHub"
            )
        )
      ),
      el(
        "div",
        { className: "control-grid" },
        el(
          "div",
          { className: "setting-row" },
          el(
            "div",
            { className: "setting-text" },
            el("span", { className: "setting-title" }, "Check Automatically (Daily)"),
            el(
              "span",
              { className: "setting-desc" },
              "Checks GitHub Releases once every 24 hours for new versions."
            )
          ),
          createToggle({
            on: Boolean(autoCheck),
            label: "Check for updates daily",
            onToggle: () =>
              onUpdateSettings({
                ...settings,
                updates: {
                  auto_check: !autoCheck,
                  last_checked_at: settings.updates?.last_checked_at ?? "",
                  skipped_version: settings.updates?.skipped_version ?? "",
                },
              }),
          })
        ),
        el(
          "div",
          { className: "setting-row" },
          el(
            "div",
            { className: "setting-text" },
            el("span", { className: "setting-title" }, "Update Status"),
            el("span", { className: "setting-desc" }, `Last checked: ${formatLastChecked(lastChecked)}`),
            !up.can_self_install &&
              up.install_block_reason &&
              el("span", { className: "hint-note" }, up.install_block_reason),
            skipped &&
              el(
                "span",
                { className: "hint-note", style: { display: "flex", gap: "6px", alignItems: "center" } },
                el("span", { className: "badge badge-soft" }, `Skipped v${skipped}`)
              )
          ),
          skipped
            ? el(
                "button",
                {
                  type: "button",
                  className: "btn btn-sm",
                  onClick: () => onClearSkippedUpdate(),
                },
                "Reset"
              )
            : up.state === "up_to_date"
              ? el("span", { className: "badge badge-ok" }, "Current")
              : up.state === "available"
                ? el("span", { className: "badge badge-intro" }, `v${up.latest_version}`)
                : null
        )
      )
    );
  }

  function renderAdapterCard(a) {
    const settings = state.settings;
    const enabled = Boolean(settings.adapters?.[a.id]);
    const opts = settings.adapter_options?.[a.id] ?? {};

    return el(
      "div",
      { className: `adapter-card ${a.installed ? "installed" : ""}` },
      el(
        "div",
        { className: "adapter-head" },
        el(
          "div",
          null,
          el(
            "div",
            { className: "adapter-name" },
            el("span", null, a.name),
            a.installed
              ? el("span", { className: "badge badge-ok" }, "Installed")
              : el("span", { className: "badge badge-soft" }, "Not Detected"),
            a.live_reload && el("span", { className: "badge badge-soft" }, "Live Reload")
          )
        ),
        createToggle({
          on: enabled,
          label: `Enable ${a.name}`,
          onToggle: () => toggleAdapter(a.id),
        })
      ),
      el("div", { className: "setting-desc" }, a.description),
      a.target_path && el("div", { className: "hint-note" }, "Writes: ", el("code", null, a.target_path)),
      a.setup_hint &&
        el(
          "div",
          { className: "code-snippet" },
          el("span", { title: a.setup_hint }, a.setup_hint),
          el(
            "button",
            {
              type: "button",
              className: "btn btn-sm",
              style: { padding: "2px 6px", fontSize: "10px" },
              onClick: () => onCopy(a.setup_hint, `${a.name} snippet`),
            },
            "Copy"
          )
        ),
      a.id === "ghostty" &&
        enabled &&
        el(
          "div",
          { style: { display: "flex", flexDirection: "column", gap: "6px" } },
          el(
            "label",
            { className: "hint-note", style: { display: "flex", gap: "6px", alignItems: "center" } },
            el("input", {
              type: "checkbox",
              checked: opts.autoWireConfig === "true",
              onChange: (e) => setAdapterOption("ghostty", "autoWireConfig", String(e.target.checked)),
            }),
            "Auto-wire managed block in ~/.config/ghostty/config"
          ),
          el(
            "label",
            { className: "hint-note", style: { display: "flex", gap: "6px", alignItems: "center" } },
            el("input", {
              type: "checkbox",
              checked: opts.liveReloadSignal === "true",
              onChange: (e) =>
                setAdapterOption("ghostty", "liveReloadSignal", String(e.target.checked)),
            }),
            "Send SIGUSR2 reload (may reset active tmux/SSH modes)"
          )
        ),
      a.id === "obsidian" &&
        el(
          "div",
          { style: { display: "flex", gap: "6px", alignItems: "center" } },
          el("button", { type: "button", className: "btn btn-sm", onClick: () => onPickVault() }, "Choose Vault…"),
          el(
            "span",
            {
              className: "hint-note",
              style: { overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" },
            },
            opts.vaultPath || "No vault selected"
          )
        ),
      a.id === "custom-hook" &&
        el(
          "div",
          { style: { display: "flex", gap: "6px", alignItems: "center" } },
          el("button", { type: "button", className: "btn btn-sm", onClick: () => onPickHookScript() }, "Choose Script…"),
          el(
            "span",
            {
              className: "hint-note",
              style: { overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" },
            },
            opts.scriptPath || "No script selected"
          )
        ),
      a.notes && el("div", { className: "hint-note" }, a.notes)
    );
  }

  function renderGroups() {
    const grouped = CATEGORY_ORDER.map((cat) => ({
      category: cat,
      items: state.adapters.filter((a) => a.category === cat),
    })).filter((g) => g.items.length > 0);

    setChildren(
      groupsSlot,
      ...grouped.map((group) =>
        el(
          "div",
          { className: "card" },
          el("h3", { className: "section-label", style: { marginBottom: "0" } }, group.category),
          el("div", { className: "adapter-grid" }, ...group.items.map(renderAdapterCard))
        )
      )
    );
  }

  return {
    root,
    update(next) {
      state = { ...state, ...next };
      if (!state.settings) return;
      renderSystemCard();
      renderUpdatesCard();
      renderGroups();
    },
    destroy() {},
  };
}
