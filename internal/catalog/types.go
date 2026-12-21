package catalog

// Catalog represents the v1 Omarchy theme registry catalog.json payload.
type Catalog struct {
	SchemaVersion int            `json:"schema_version"`
	GeneratedAt   string         `json:"generated_at"`
	OmarchyMin    string         `json:"omarchy_min"`
	Themes        []CatalogTheme `json:"themes"`
	Collections   []Collection   `json:"collections"`
}

// Collection represents a curated group of themes in the registry catalog.
type Collection struct {
	Slug        string   `json:"slug"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Home        bool     `json:"home"`
	From        string   `json:"from,omitempty"`
	Until       string   `json:"until,omitempty"`
	Themes      []string `json:"themes"`
}

// Author describes a theme's upstream author.
type Author struct {
	Login string `json:"login"`
	URL   string `json:"url"`
}

// BackgroundSummary mirrors the registry's summary metadata for theme backgrounds.
// Note: Do NOT rely on HasVideo to detect animated scenes; use PopulateDerived instead.
type BackgroundSummary struct {
	Count      int   `json:"count"`
	HasVideo   bool  `json:"has_video"`
	TotalBytes int64 `json:"total_bytes"`
}

// Preview holds registry preview image metadata.
type Preview struct {
	Src         string `json:"src"`
	Thumb       string `json:"thumb"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	Placeholder string `json:"placeholder"`
}

// CatalogTheme holds all 22 live catalog.json fields plus derived scene/video flags.
type CatalogTheme struct {
	Slug             string            `json:"slug"`
	Name             string            `json:"name"`
	Repo             string            `json:"repo"`
	Author           Author            `json:"author"`
	Description      string            `json:"description"`
	License          string            `json:"license"`
	Mode             string            `json:"mode"`
	Hue              string            `json:"hue"`
	Colors           map[string]string `json:"colors"`
	Generation       string            `json:"generation"`
	IgnoredOnInstall []string          `json:"ignored_on_install"`
	InstalledFiles   []string          `json:"installed_files"`
	Backgrounds      BackgroundSummary `json:"backgrounds"`
	Preview          Preview           `json:"preview"`
	Commit           string            `json:"commit"`
	PushedAt         string            `json:"pushed_at"`
	Stars            int               `json:"stars"`
	AddedAt          string            `json:"added_at"`
	Tags             []string          `json:"tags"`
	Featured         bool              `json:"featured"`
	Warnings         []string          `json:"warnings"`
	Install          string            `json:"install"`

	// Derived fields populated by PopulateDerived.
	Scenes         []Scene `json:"scenes,omitempty"`
	HasIntro       bool    `json:"has_intro,omitempty"`
	HasLoop        bool    `json:"has_loop,omitempty"`
	HasDirectVideo bool    `json:"has_direct_video,omitempty"`
	HasAnyVideo    bool    `json:"has_any_video,omitempty"`
}

// Scene represents a single background scene composed from a still image and/or companion videos.
type Scene struct {
	Stem            string `json:"stem"`
	DisplayName     string `json:"display_name"`
	StillPath       string `json:"still_path,omitempty"`
	IntroPath       string `json:"intro_path,omitempty"`
	LoopPath        string `json:"loop_path,omitempty"`
	DirectVideoPath string `json:"direct_video_path,omitempty"`
	HasStill        bool   `json:"has_still"`
	HasIntro        bool   `json:"has_intro"`
	HasLoop         bool   `json:"has_loop"`
	HasDirectVideo  bool   `json:"has_direct_video"`
}

// ScenePaths holds resolved local filesystem paths for a downloaded scene.
type ScenePaths struct {
	ThemeDir     string `json:"theme_dir"`
	StillPath    string `json:"still_path,omitempty"`
	IntroPath    string `json:"intro_path,omitempty"`
	LoopPath     string `json:"loop_path,omitempty"`
	ResolvedMode string `json:"resolved_mode"`
}
