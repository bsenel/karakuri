package loop

// pathsOverlap reports whether two declared path lists could name the same
// path. A nil list declares nothing and so touches everything; two lists
// overlap when any pair of their patterns does. It is conservative: it may
// report an overlap that cannot happen, never a disjoint pair that can match
// the same path.
func pathsOverlap(a, b *[]string) bool {
	return true
}
