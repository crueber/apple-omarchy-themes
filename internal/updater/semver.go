package updater

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Semver represents a parsed SemVer 2.0.0 version without build metadata.
type Semver struct {
	Major      int
	Minor      int
	Patch      int
	Prerelease []string
}

// Parse strictly parses a SemVer 2.0.0 version string.
// An optional single leading "v" is stripped and "+build" metadata is validated
// then ignored for comparison purposes.
func Parse(raw string) (Semver, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return Semver{}, errors.New("empty version string")
	}
	s = strings.TrimPrefix(s, "v")
	if s == "" {
		return Semver{}, fmt.Errorf("invalid version %q", raw)
	}

	// Split and validate optional build metadata.
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		build := s[idx+1:]
		s = s[:idx]
		if build == "" || strings.ContainsRune(build, '+') {
			return Semver{}, fmt.Errorf("invalid build metadata in version %q", raw)
		}
		for _, id := range strings.Split(build, ".") {
			if !isValidIdentifier(id) {
				return Semver{}, fmt.Errorf("invalid build identifier %q in version %q", id, raw)
			}
		}
	}

	// Split optional prerelease identifiers.
	core, pre, hasPre := strings.Cut(s, "-")

	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return Semver{}, fmt.Errorf("invalid version core %q", raw)
	}

	nums := make([]int, 3)
	for i, p := range parts {
		if !isASCIIUintNoLeadingZero(p) {
			return Semver{}, fmt.Errorf("invalid version number %q in %q", p, raw)
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return Semver{}, fmt.Errorf("version number out of range %q in %q", p, raw)
		}
		nums[i] = n
	}

	var preIDs []string
	if hasPre {
		if pre == "" {
			return Semver{}, fmt.Errorf("empty prerelease in version %q", raw)
		}
		preIDs = strings.Split(pre, ".")
		for _, id := range preIDs {
			if !isValidIdentifier(id) {
				return Semver{}, fmt.Errorf("invalid prerelease identifier %q in version %q", id, raw)
			}
			if isAllDigits(id) && len(id) > 1 && id[0] == '0' {
				return Semver{}, fmt.Errorf("leading zero in numeric prerelease identifier %q in version %q", id, raw)
			}
		}
	}

	return Semver{
		Major:      nums[0],
		Minor:      nums[1],
		Patch:      nums[2],
		Prerelease: preIDs,
	}, nil
}

// Normalize trims whitespace and an optional leading "v".
// If raw is a valid SemVer string, build metadata is stripped.
func Normalize(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	if v, err := Parse(s); err == nil {
		out := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
		if len(v.Prerelease) > 0 {
			out += "-" + strings.Join(v.Prerelease, ".")
		}
		return out
	}
	return s
}

// Compare returns -1 if a < b, 0 if a == b, and +1 if a > b per SemVer 2.0.0.
func Compare(a, b Semver) int {
	if a.Major != b.Major {
		return cmpInt(a.Major, b.Major)
	}
	if a.Minor != b.Minor {
		return cmpInt(a.Minor, b.Minor)
	}
	if a.Patch != b.Patch {
		return cmpInt(a.Patch, b.Patch)
	}

	aPre := len(a.Prerelease)
	bPre := len(b.Prerelease)
	if aPre == 0 && bPre == 0 {
		return 0
	}
	if aPre == 0 {
		return 1
	}
	if bPre == 0 {
		return -1
	}

	minLen := aPre
	if bPre < minLen {
		minLen = bPre
	}
	for i := 0; i < minLen; i++ {
		ai := a.Prerelease[i]
		bi := b.Prerelease[i]
		if ai == bi {
			continue
		}
		aNum := isAllDigits(ai)
		bNum := isAllDigits(bi)
		switch {
		case aNum && bNum:
			return cmpNumericStrings(ai, bi)
		case aNum && !bNum:
			return -1
		case !aNum && bNum:
			return 1
		default:
			return strings.Compare(ai, bi)
		}
	}

	return cmpInt(aPre, bPre)
}

// IsNewer reports whether candidate is strictly newer than current.
// Returns false if either version string cannot be parsed.
func IsNewer(candidate, current string) bool {
	c, err := Parse(candidate)
	if err != nil {
		return false
	}
	cur, err := Parse(current)
	if err != nil {
		return false
	}
	return Compare(c, cur) > 0
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func cmpNumericStrings(a, b string) int {
	a = strings.TrimLeft(a, "0")
	b = strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		return cmpInt(len(a), len(b))
	}
	return strings.Compare(a, b)
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isASCIIUintNoLeadingZero(s string) bool {
	if !isAllDigits(s) {
		return false
	}
	if len(s) > 1 && s[0] == '0' {
		return false
	}
	return true
}

func isValidIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isDigit := c >= '0' && c <= '9'
		isUpper := c >= 'A' && c <= 'Z'
		isLower := c >= 'a' && c <= 'z'
		if !isDigit && !isUpper && !isLower && c != '-' {
			return false
		}
	}
	return true
}
