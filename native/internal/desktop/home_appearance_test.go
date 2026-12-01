package desktop

import (
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestHomeBackgroundBrightnessRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), nativePreferencesFile)
	a := testApp()
	a.prefsPath = path
	if a.home.backgroundBrightness != 1 {
		t.Fatalf("default brightness = %v, want 1", a.home.backgroundBrightness)
	}
	a.home.backgroundBrightness = 0.35
	a.saveNativePreferences()

	prefs, ok := loadNativePreferences(path)
	if !ok {
		t.Fatal("preferences not saved")
	}
	if prefs.HomeBackgroundBrightness == nil || *prefs.HomeBackgroundBrightness != 0.35 {
		t.Fatalf("brightness = %+v, want 0.35", prefs.HomeBackgroundBrightness)
	}

	restored := testApp()
	restored.prefsPath = path
	restored.applyNativePreferences(prefs)
	if restored.home.backgroundBrightness != 0.35 {
		t.Fatalf("restored brightness = %v", restored.home.backgroundBrightness)
	}

	prefs.HomeBackgroundBrightness = floatPtr(5)
	restored.applyNativePreferences(prefs)
	if restored.home.backgroundBrightness != 2 {
		t.Fatalf("brightness clamp = %v, want 2", restored.home.backgroundBrightness)
	}
}

func TestHomeVeilAlphaMapping(t *testing.T) {
	a := testApp()
	cases := []struct {
		brightness float64
		want       float32
	}{
		{0, 1},
		{0.5, 0.99},
		{1, nativeBackgroundVeilAlpha},
		{1.5, nativeBackgroundVeilAlpha / 2},
		{2, 0},
	}
	for _, tc := range cases {
		a.home.backgroundBrightness = tc.brightness
		got := a.homeVeilAlpha()
		if math.Abs(float64(got-tc.want)) > 0.001 {
			t.Fatalf("brightness %v veil = %v, want %v", tc.brightness, got, tc.want)
		}
	}
	// The persisted value is clamped to the supported range.
	a.home.backgroundBrightness = 5
	if got := a.homeVeilAlpha(); got != 0 {
		t.Fatalf("clamped high brightness veil = %v, want 0", got)
	}
	a.home.backgroundBrightness = -1
	if got := a.homeVeilAlpha(); got != 1 {
		t.Fatalf("clamped low brightness veil = %v, want 1", got)
	}
}

func TestHomeBackgroundBrightnessThinsVeil(t *testing.T) {
	white := solidImage(t, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	a := testApp()
	a.themeMode = "dark"
	a.themeSet = false
	a.home.backgroundImage = white
	a.home.backgroundScope = "app"
	a.home.backgroundOpacity = 1
	a.home.backgroundBrightness = 1.5
	a.currentSession = "s1"
	a.messages = []*chatMessage{{ID: "u1", Kind: messageUser, Text: "brightness probe", Done: true}}
	a.messageIndex = map[string]*chatMessage{"u1": a.messages[0]}
	tt := ui.NewTester(a.view, 1180, 760)
	// 150% brightness halves the 0.66 dark-theme veil over a white image.
	assertPixelNear(t, tt.Image(), 600, 300, [3]uint8{179, 180, 181}, 8)
}

func floatPtr(v float64) *float64 { return &v }

// TestHomePromptCardTextIsLeftAligned pins the card content to the card's
// left padding. ButtonBase centers its children, so the inner tag/label column
// used to sit in the middle of a 206px card; the prompt cards now override only
// that inner justification.
func TestHomePromptCardTextIsLeftAligned(t *testing.T) {
	a := testApp()
	a.dark = true
	a.themeSet = true
	tt := ui.NewTester(a.view, 1180, 900)

	tag, ok := tt.Find("记录")
	if !ok {
		t.Fatalf("prompt tag missing: %q", tt.Texts())
	}
	card, ok := tt.Find("会议纪要")
	if !ok {
		t.Fatalf("prompt label missing: %q", tt.Texts())
	}
	t.Logf("tag=%+v card=%+v", tag, card)
	if card.W < 200 {
		t.Fatalf("card lookup did not return the card: %+v", card)
	}
	if inset := tag.X - card.X; inset > 18 {
		t.Fatalf("prompt tag inset = %.1f, want it left-aligned in the card (%+v in %+v)", inset, tag, card)
	}
}
