package app

import "testing"

func TestNormalizeImagePageSize(t *testing.T) {
	cases := []struct {
		in, want int
	}{
		{0, 24},
		{24, 24},
		{1, 1},
		{12, 12},
		{100, 100},
		{-8, 1},
		{101, 100},
		{1000, 100},
	}
	for _, tc := range cases {
		if got := normalizeImagePageSize(tc.in); got != tc.want {
			t.Fatalf("normalizeImagePageSize(%d)=%d want %d", tc.in, got, tc.want)
		}
	}
}
