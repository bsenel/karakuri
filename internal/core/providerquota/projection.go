package providerquota

// ProjectedShare is the share of w that will be used at its reset if the window
// goes on burning as it has so far: the used share divided by the elapsed part of
// the window. False means there is no answer, which is not the same as 0%: the
// share, the start or the reset is unknown, the observation is outside the
// window, or less than a tenth of the window has passed. Before a tenth the
// divisor is so small that one early burst is multiplied more than tenfold.
//
// A full window is already used up, so it answers at least 1 however early.
func ProjectedShare(w Window) (float64, bool) {
	if w.UsedShare == nil || w.StartsAt == nil || w.ResetsAt == nil {
		return 0, false
	}
	elapsed, total := w.ObservedAt.Sub(*w.StartsAt), w.ResetsAt.Sub(*w.StartsAt)
	if total <= 0 || elapsed < 0 || elapsed > total {
		return 0, false
	}
	if elapsed < total/10 {
		// Not divided: elapsed may be zero, and a full window needs no rate.
		if *w.UsedShare >= 1 {
			return *w.UsedShare, true
		}
		return 0, false
	}
	return *w.UsedShare / (float64(elapsed) / float64(total)), true
}
