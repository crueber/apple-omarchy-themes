package catalog

import (
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

var (
	imageExts = map[string]bool{
		".webp": true,
		".png":  true,
		".jpg":  true,
		".jpeg": true,
		".bmp":  true,
		".gif":  true,
	}

	videoExts = map[string]bool{
		".mp4":  true,
		".m4v":  true,
		".mov":  true,
		".webm": true,
		".mkv":  true,
		".avi":  true,
	}

	leadingNumPrefixRe = regexp.MustCompile(`^\d+[-_\s]+`)
)

// ExtractScenes parses installed_files from a theme into sorted, structured Scene entries.
func ExtractScenes(installedFiles []string) []Scene {
	byStem := make(map[string]*Scene)
	stillIsGif := make(map[string]bool)

	getOrCreate := func(stem string) *Scene {
		if s, ok := byStem[stem]; ok {
			return s
		}
		s := &Scene{Stem: stem}
		byStem[stem] = s
		return s
	}

	// Pass 1: direct stills and direct videos in backgrounds/<file>.
	for _, f := range installedFiles {
		if !strings.HasPrefix(f, "backgrounds/") {
			continue
		}
		rest := strings.TrimPrefix(f, "backgrounds/")
		if rest == "" || strings.Contains(rest, "/") {
			continue
		}
		rawExt := path.Ext(rest)
		ext := strings.ToLower(rawExt)
		stem := strings.TrimSuffix(rest, rawExt)
		if stem == "" {
			continue
		}

		if imageExts[ext] {
			s := getOrCreate(stem)
			isGif := ext == ".gif"
			if !s.HasStill || (stillIsGif[stem] && !isGif) {
				s.StillPath = f
				s.HasStill = true
				stillIsGif[stem] = isGif
			}
		} else if videoExts[ext] {
			s := getOrCreate(stem)
			if !s.HasDirectVideo {
				s.DirectVideoPath = f
				s.HasDirectVideo = true
				s.HasLoop = true
			}
		}
	}

	// Pass 2: companion intros and loops in backgrounds/intros/ and backgrounds/loops/.
	for _, f := range installedFiles {
		if !strings.HasPrefix(f, "backgrounds/") {
			continue
		}
		rest := strings.TrimPrefix(f, "backgrounds/")

		switch {
		case strings.HasPrefix(rest, "intros/"):
			sub := strings.TrimPrefix(rest, "intros/")
			if sub == "" || strings.Contains(sub, "/") {
				continue
			}
			rawExt := path.Ext(sub)
			ext := strings.ToLower(rawExt)
			stem := strings.TrimSuffix(sub, rawExt)
			if stem == "" || !videoExts[ext] {
				continue
			}
			if existing, ok := byStem[stem]; ok {
				// Per Omarchy spec, do not match companion intros to .gif-only stills.
				if existing.HasStill && stillIsGif[stem] && !existing.HasDirectVideo && !existing.HasLoop {
					continue
				}
				if existing.IntroPath == "" {
					existing.IntroPath = f
					existing.HasIntro = true
				}
			} else {
				// Preserve standalone intro scene defensively when no still exists.
				byStem[stem] = &Scene{
					Stem:      stem,
					IntroPath: f,
					HasIntro:  true,
				}
			}

		case strings.HasPrefix(rest, "loops/"):
			sub := strings.TrimPrefix(rest, "loops/")
			if sub == "" || strings.Contains(sub, "/") {
				continue
			}
			rawExt := path.Ext(sub)
			ext := strings.ToLower(rawExt)
			stem := strings.TrimSuffix(sub, rawExt)
			if stem == "" || !videoExts[ext] {
				continue
			}
			s := getOrCreate(stem)
			if s.LoopPath == "" {
				s.LoopPath = f
				s.HasLoop = true
			}
		}
	}

	scenes := make([]Scene, 0, len(byStem))
	for _, s := range byStem {
		s.DisplayName = formatDisplayName(s.Stem)
		scenes = append(scenes, *s)
	}

	sort.Slice(scenes, func(i, j int) bool {
		return naturalLess(scenes[i].Stem, scenes[j].Stem)
	})

	return scenes
}

// PopulateDerived computes Scenes and video capability flags on t directly from
// InstalledFiles, intentionally ignoring t.Backgrounds.HasVideo.
func PopulateDerived(t *CatalogTheme) {
	if t == nil {
		return
	}
	t.Scenes = ExtractScenes(t.InstalledFiles)
	t.HasIntro = false
	t.HasLoop = false
	t.HasDirectVideo = false
	t.HasAnyVideo = false

	for _, s := range t.Scenes {
		if s.HasIntro {
			t.HasIntro = true
		}
		if s.HasLoop {
			t.HasLoop = true
		}
		if s.HasDirectVideo {
			t.HasDirectVideo = true
		}
	}
	t.HasAnyVideo = t.HasIntro || t.HasLoop || t.HasDirectVideo
}

// PopulateDerived populates derived scene and video fields on the receiver.
func (t *CatalogTheme) PopulateDerived() {
	PopulateDerived(t)
}

func formatDisplayName(stem string) string {
	name := strings.TrimSpace(stem)
	if stripped := leadingNumPrefixRe.ReplaceAllString(name, ""); strings.TrimSpace(stripped) != "" {
		name = stripped
	}
	name = strings.NewReplacer("-", " ", "_", " ").Replace(name)
	fields := strings.Fields(name)
	if len(fields) == 0 {
		return strings.TrimSpace(stem)
	}
	for i, w := range fields {
		fields[i] = titleWord(w)
	}
	return strings.Join(fields, " ")
}

func titleWord(w string) string {
	runes := []rune(w)
	if len(runes) == 0 {
		return w
	}
	// Preserve short all-caps acronyms (e.g. "UI", "4K", "OLED").
	if len(runes) > 1 && isAllUpperOrDigit(runes) {
		return w
	}
	runes[0] = unicode.ToUpper(runes[0])
	for i := 1; i < len(runes); i++ {
		runes[i] = unicode.ToLower(runes[i])
	}
	return string(runes)
}

func isAllUpperOrDigit(runes []rune) bool {
	hasLetter := false
	for _, r := range runes {
		if unicode.IsLetter(r) {
			hasLetter = true
			if !unicode.IsUpper(r) {
				return false
			}
		} else if !unicode.IsDigit(r) {
			return false
		}
	}
	return hasLetter
}

// naturalLess compares strings so numeric runs sort by value (e.g. "2-b" < "10-a").
func naturalLess(a, b string) bool {
	ai, bi := 0, 0
	for ai < len(a) && bi < len(b) {
		aIsDigit := a[ai] >= '0' && a[ai] <= '9'
		bIsDigit := b[bi] >= '0' && b[bi] <= '9'

		if aIsDigit && bIsDigit {
			aStart, bStart := ai, bi
			for ai < len(a) && a[ai] >= '0' && a[ai] <= '9' {
				ai++
			}
			for bi < len(b) && b[bi] >= '0' && b[bi] <= '9' {
				bi++
			}
			aNum, aErr := strconv.ParseUint(a[aStart:ai], 10, 64)
			bNum, bErr := strconv.ParseUint(b[bStart:bi], 10, 64)
			if aErr == nil && bErr == nil && aNum != bNum {
				return aNum < bNum
			}
			if a[aStart:ai] != b[bStart:bi] {
				if len(a[aStart:ai]) != len(b[bStart:bi]) {
					return len(a[aStart:ai]) < len(b[bStart:bi])
				}
				return a[aStart:ai] < b[bStart:bi]
			}
			continue
		}

		al := toLowerASCII(a[ai])
		bl := toLowerASCII(b[bi])
		if al != bl {
			return al < bl
		}
		ai++
		bi++
	}
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

func toLowerASCII(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}
