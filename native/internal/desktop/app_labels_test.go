package desktop

import (
	"testing"
	"time"
)

func TestEstimateOutputTokens(t *testing.T) {
	cases := []struct {
		text string
		want float64
	}{
		{"", 0},
		{"你好", 2},
		{"abcd", 1},
		{"你好abcd", 3},
	}
	for _, tc := range cases {
		if got := estimateOutputTokens(tc.text); got != tc.want {
			t.Fatalf("estimateOutputTokens(%q) = %v, want %v", tc.text, got, tc.want)
		}
	}
}

func TestUsageSpeedLabelOnlyProjectsLiveSamples(t *testing.T) {
	a := testApp()
	a.running = true
	a.genSpeed = 42.4
	a.genSpeedAt = time.Now()
	if got := a.usageSpeedLabel(); got != "42 tok/s" {
		t.Fatalf("speed label = %q, want 42 tok/s", got)
	}

	a.running = false
	if got := a.usageSpeedLabel(); got != "" {
		t.Fatalf("idle speed label = %q, want hidden", got)
	}

	a.running = true
	a.genSpeedAt = time.Now().Add(-5 * time.Second)
	if got := a.usageSpeedLabel(); got != "" {
		t.Fatalf("stale speed label = %q, want hidden", got)
	}
}

func TestNoteOutputStreamSamplesAfterOneSecond(t *testing.T) {
	a := testApp()
	a.genSpeedWindow = time.Now().Add(-2 * time.Second)
	a.noteOutputStream("你好")
	if a.genSpeed <= 0 {
		t.Fatalf("genSpeed = %v after a two-second window", a.genSpeed)
	}
	if a.genSpeedWindow.IsZero() || a.genSpeedTokens != 0 {
		t.Fatalf("sample window not restarted: window zero=%v tokens=%v", a.genSpeedWindow.IsZero(), a.genSpeedTokens)
	}
}
