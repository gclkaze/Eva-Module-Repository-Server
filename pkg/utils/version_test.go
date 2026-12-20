package utils

import "testing"

func TestHighestVersionIndex(t *testing.T) {
	tests := []struct {
		name     string
		versions []string
		want     int
	}{
		{"empty", nil, -1},
		{"single", []string{"1.0.0"}, 0},
		{"numeric not text order", []string{"1.9.0", "1.10.0", "1.2.0"}, 1},
		{"v prefix mixed", []string{"v2.0.0", "10.0.0", "3.0.0"}, 1},
		{"prerelease is lower", []string{"1.0.0-rc.1", "1.0.0"}, 1},
		{"insert order does not matter", []string{"2.0.0", "1.0.0", "1.5.0"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := HighestVersionIndex(tt.versions); got != tt.want {
				t.Fatalf("HighestVersionIndex(%v) = %d, want %d", tt.versions, got, tt.want)
			}
		})
	}
}
