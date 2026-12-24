package updater

import (
	"strconv"
	"strings"
)

type semver struct {
	major, minor, patch int
	pre                 []string
	valid               bool
}

func parseSemver(raw string) semver {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	// drop build metadata
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	pre := []string{}
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		prePart := s[idx+1:]
		s = s[:idx]
		if prePart != "" {
			pre = strings.Split(prePart, ".")
		}
	}
	parts := strings.Split(s, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return semver{pre: []string{"dev"}}
	}
	nums := make([]int, 3)
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return semver{pre: []string{"dev"}}
		}
		nums[i] = n
	}
	return semver{major: nums[0], minor: nums[1], patch: nums[2], pre: pre, valid: true}
}

// CompareVersions compares two semver strings (leading v allowed).
// Returns -1 if a < b, 0 if equal, 1 if a > b.
func CompareVersions(a, b string) int {
	va := parseSemver(a)
	vb := parseSemver(b)
	if va.major != vb.major {
		return cmpInt(va.major, vb.major)
	}
	if va.minor != vb.minor {
		return cmpInt(va.minor, vb.minor)
	}
	if va.patch != vb.patch {
		return cmpInt(va.patch, vb.patch)
	}
	// Pre-release: absence means higher precedence.
	if len(va.pre) == 0 && len(vb.pre) == 0 {
		return 0
	}
	if len(va.pre) == 0 {
		return 1
	}
	if len(vb.pre) == 0 {
		return -1
	}
	for i := 0; i < len(va.pre) && i < len(vb.pre); i++ {
		if va.pre[i] == vb.pre[i] {
			continue
		}
		na, ea := strconv.Atoi(va.pre[i])
		nb, eb := strconv.Atoi(vb.pre[i])
		switch {
		case ea == nil && eb == nil:
			return cmpInt(na, nb)
		case ea == nil:
			return -1
		case eb == nil:
			return 1
		default:
			if va.pre[i] < vb.pre[i] {
				return -1
			}
			return 1
		}
	}
	return cmpInt(len(va.pre), len(vb.pre))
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
