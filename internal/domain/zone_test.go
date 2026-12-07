package domain

import (
	"testing"
	"time"
)

func TestNextSerial(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	tests := []struct {
		name    string
		current uint32
		want    uint32
	}{
		{"new zone uses epoch", 0, 1_800_000_000},
		{"older serial jumps to epoch", 1_700_000_000, 1_800_000_000},
		{"same second increments", 1_800_000_000, 1_800_000_001},
		{"serial ahead of clock increments", 1_800_000_005, 1_800_000_006},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NextSerial(tt.current, now); got != tt.want {
				t.Errorf("NextSerial(%d) = %d, want %d", tt.current, got, tt.want)
			}
		})
	}
}
