package loop

import "strings"

// pathsOverlap reports whether two declared path lists could name the same
// path. A nil list declares nothing and so touches everything; two lists
// overlap when any pair of their patterns does. It is conservative: it may
// report an overlap that cannot happen, never a disjoint pair that can match
// the same path.
func pathsOverlap(a, b *[]string) bool {
	if a == nil || b == nil {
		return true
	}
	for _, pa := range *a {
		for _, pb := range *b {
			if patternsOverlap(pa, pb) {
				return true
			}
		}
	}
	return false
}

// patternsOverlap compares two patterns by the literal text before their first
// wildcard. Equal patterns overlap; two literals that differ do not; otherwise
// a wildcard pattern may match anything under its prefix, so the two overlap
// when one prefix starts the other.
func patternsOverlap(a, b string) bool {
	if a == b {
		return true
	}
	pa, wa := literalPrefix(a)
	pb, wb := literalPrefix(b)
	if !wa && !wb {
		return false
	}
	return strings.HasPrefix(pa, pb) || strings.HasPrefix(pb, pa)
}

// literalPrefix returns the text before the first '*', '?' or '[', and whether
// the pattern has such a wildcard.
func literalPrefix(p string) (string, bool) {
	if i := strings.IndexAny(p, "*?["); i >= 0 {
		return p[:i], true
	}
	return p, false
}
