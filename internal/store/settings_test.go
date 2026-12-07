package store

import "testing"

func TestNormalizeKeepsSupportedVideoGridColumns(t *testing.T) {
	for _, columns := range []int{0, 4, 5, 6, 7} {
		s := Settings{VideoGridColumns: columns}
		s.Normalize()
		if s.VideoGridColumns != columns {
			t.Fatalf("%d columns became %d", columns, s.VideoGridColumns)
		}
	}
	for _, columns := range []int{1, 3, 8} {
		s := Settings{VideoGridColumns: columns}
		s.Normalize()
		if s.VideoGridColumns != 0 {
			t.Fatalf("%d columns should fall back to auto, got %d", columns, s.VideoGridColumns)
		}
	}
}
