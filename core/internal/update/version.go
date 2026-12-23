package update

import (
	"fmt"
	"strconv"
	"strings"
)

// version is a semantic version without build metadata. Versions compare by
// their numbers, then by pre-release: a release is newer than its own
// pre-releases.
type version struct {
	major, minor, patch int
	pre                 []string
}

// parseVersion reads MAJOR.MINOR.PATCH with an optional -PRERELEASE part,
// following https://semver.org.
func parseVersion(text string) (version, error) {
	core, pre, hasPre := strings.Cut(text, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return version{}, fmt.Errorf("invalid version %q", text)
	}
	var numbers [3]int
	for i, part := range parts {
		if !isNumber(part) {
			return version{}, fmt.Errorf("invalid version %q", text)
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return version{}, fmt.Errorf("invalid version %q", text)
		}
		numbers[i] = n
	}
	v := version{major: numbers[0], minor: numbers[1], patch: numbers[2]}
	if hasPre {
		for _, id := range strings.Split(pre, ".") {
			if !isIdentifier(id) {
				return version{}, fmt.Errorf("invalid version %q", text)
			}
			v.pre = append(v.pre, id)
		}
	}
	return v, nil
}

// compare returns -1, 0 or 1 as v is older than, equal to or newer than w.
func (v version) compare(w version) int {
	for _, pair := range [][2]int{{v.major, w.major}, {v.minor, w.minor}, {v.patch, w.patch}} {
		if c := compareInt(pair[0], pair[1]); c != 0 {
			return c
		}
	}
	switch {
	case len(v.pre) == 0 && len(w.pre) == 0:
		return 0
	case len(v.pre) == 0:
		return 1
	case len(w.pre) == 0:
		return -1
	}
	for i := 0; i < len(v.pre) && i < len(w.pre); i++ {
		if c := comparePreRelease(v.pre[i], w.pre[i]); c != 0 {
			return c
		}
	}
	return compareInt(len(v.pre), len(w.pre))
}

// comparePreRelease orders identifiers: numbers by value, text by bytes, and
// a number before text.
func comparePreRelease(a, b string) int {
	switch aNum, bNum := isNumber(a), isNumber(b); {
	case aNum && bNum:
		// No leading zeros, so a longer number is a bigger one.
		if c := compareInt(len(a), len(b)); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	case aNum:
		return -1
	case bNum:
		return 1
	default:
		return strings.Compare(a, b)
	}
}

func compareInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

// isNumber reports whether s is a decimal number without leading zeros.
func isNumber(s string) bool {
	if s == "" || (len(s) > 1 && s[0] == '0') {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// isIdentifier reports whether s is a pre-release identifier: letters, digits
// and hyphens, and no leading zeros when it is a number.
func isIdentifier(s string) bool {
	if s == "" {
		return false
	}
	digits := true
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '-':
			digits = false
		default:
			return false
		}
	}
	return !digits || isNumber(s)
}
