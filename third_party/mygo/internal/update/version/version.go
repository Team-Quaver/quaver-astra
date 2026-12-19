// Package version compares release version strings as mygo's updater does.
// It depends only on package strings so callers such as browser builds can
// compare versions without linking the updater's HTTP or archive code.
package version

import "strings"

// Compare compares versions such as 1.2.3 and 1.3.0-beta.1 like semantic
// versioning does: numbers numerically, a pre-release before its release.
func Compare(a, b string) int {
	a, b = strings.TrimPrefix(a, "v"), strings.TrimPrefix(b, "v")
	a, _, _ = strings.Cut(a, "+")
	b, _, _ = strings.Cut(b, "+")
	ar, apre, _ := strings.Cut(a, "-")
	br, bpre, _ := strings.Cut(b, "-")
	if c := compareFields(ar, br); c != 0 {
		return c
	}
	switch {
	case apre == bpre:
		return 0
	case apre == "":
		return 1
	case bpre == "":
		return -1
	}
	return compareFields(apre, bpre)
}

func compareFields(a, b string) int {
	af, bf := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(af) || i < len(bf); i++ {
		var x, y string
		if i < len(af) {
			x = af[i]
		}
		if i < len(bf) {
			y = bf[i]
		}
		switch {
		case x == y:
			continue
		case x == "":
			return -1
		case y == "":
			return 1
		}
		// Semantic version numbers have no size limit. Compare decimal
		// strings directly so a field too large for an int is still a
		// number, both against another number and against a word.
		xnum, ynum := decimal(x), decimal(y)
		switch {
		case xnum && ynum:
			// Fields equal as numbers but written with different digits
			// (leading zeros) still leave the later fields to compare.
			if c := compareDecimal(x, y); c != 0 {
				return c
			}
			continue
		case xnum:
			return -1 // numbers sort before words
		case ynum:
			return 1
		}
		// Identifiers with letters or hyphens compare in ASCII order.
		return strings.Compare(x, y)
	}
	return 0
}

// decimal reports whether s is a non-empty string of decimal digits.
func decimal(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// compareDecimal compares two strings of decimal digits numerically.
func compareDecimal(a, b string) int {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	if a == "" {
		a = "0"
	}
	if b == "" {
		b = "0"
	}
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}
