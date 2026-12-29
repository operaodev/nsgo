package web

// lisKeep marks the indices in [0, m) that form a longest strictly increasing
// subsequence of seq so syncOrder leaves already-ordered DOM siblings in place.
func lisKeep(seq []int, m int) []bool {
	keep := make([]bool, m)
	if len(seq) == 0 {
		return keep
	}
	tails := make([]int, 0, len(seq))
	prev := make([]int, len(seq))
	for i, v := range seq {
		if v < 0 || v >= m {
			prev[i] = -1
			continue
		}
		lo, hi := 0, len(tails)
		for lo < hi {
			mid := (lo + hi) / 2
			if seq[tails[mid]] < v {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		if lo > 0 {
			prev[i] = tails[lo-1]
		} else {
			prev[i] = -1
		}
		if lo == len(tails) {
			tails = append(tails, i)
		} else {
			tails[lo] = i
		}
	}
	if len(tails) > 0 {
		for i := tails[len(tails)-1]; i >= 0; i = prev[i] {
			keep[seq[i]] = true
		}
	}
	return keep
}
