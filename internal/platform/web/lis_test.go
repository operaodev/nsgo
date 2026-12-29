package web

import "testing"

func TestLISKeep(t *testing.T) {
	for _, tc := range []struct {
		name     string
		seq      []int
		m        int
		wantKept int
	}{
		{"empty", nil, 3, 0},
		{"already_ordered", []int{0, 1, 2, 3}, 4, 4},
		{"recycled_head_to_tail", []int{3, 0, 1, 2}, 4, 3},
		{"recycled_tail_to_head", []int{1, 2, 3, 0}, 4, 3},
		{"reversed", []int{3, 2, 1, 0}, 4, 1},
		{"zindex_middle_raised", []int{0, 2, 1}, 3, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			keep := lisKeep(tc.seq, tc.m)
			if len(keep) != tc.m {
				t.Fatalf("len(keep) = %d, want %d", len(keep), tc.m)
			}
			kept := 0
			last := -1
			for _, v := range tc.seq {
				if v >= 0 && v < tc.m && keep[v] {
					if v <= last {
						t.Fatalf("kept indices not strictly increasing in seq %v: %d after %d (keep=%v)", tc.seq, v, last, keep)
					}
					last = v
					kept++
				}
			}
			if kept != tc.wantKept {
				t.Fatalf("kept = %d, want %d (keep=%v)", kept, tc.wantKept, keep)
			}
		})
	}
}
