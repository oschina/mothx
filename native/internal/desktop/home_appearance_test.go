package desktop

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"path/filepath"
	"strconv"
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

func TestBackgroundBrightnessAmount(t *testing.T) {
	cases := []struct {
		brightness float64
		amount     float32
		tinted     bool
	}{
		{0, 0, true},
		{0.5, 0.5, true},
		{1, 1, false},
		{1.5, 1.5, true},
		{2, 2, true},
		{5, 2, true},
		{-1, 0, true},
	}
	for _, tc := range cases {
		amount, tinted := backgroundBrightnessAmount(tc.brightness)
		if math.Abs(float64(amount-tc.amount)) > 0.001 || tinted != tc.tinted {
			t.Fatalf("brightness %v = (%v, %v), want (%v, %v)", tc.brightness, amount, tinted, tc.amount, tc.tinted)
		}
	}
}

// backgroundProbe renders a solid background over a single empty shell so
// opacity, alpha mixing and brightness are observable at a point no content
// reaches.
func backgroundProbe(t *testing.T, theme, scope, page string, opacity, brightness, blur float64, c color.RGBA) *image.RGBA {
	t.Helper()
	a := testApp()
	a.themeMode = theme
	a.themeSet = false
	a.page = page
	a.home.backgroundImage = reviewImage(t, 8, 8, c)
	a.home.backgroundScope = scope
	a.home.backgroundOpacity = opacity
	a.home.backgroundBrightness = brightness
	a.home.backgroundBlur = blur
	tt := ui.NewTester(a.view, 1180, 760)
	img := tt.Image()
	tt.Close()
	return img
}

const backgroundProbeX, backgroundProbeY = 1120, 300

func TestBackgroundFullOpacityShowsOriginalImage(t *testing.T) {
	source := color.RGBA{R: 40, G: 180, B: 90, A: 255}
	for _, theme := range []string{"dark", "light"} {
		for _, scope := range []string{"app", "home"} {
			for _, page := range []string{"", "home"} {
				name := theme + "/" + scope + "/" + page
				t.Run(name, func(t *testing.T) {
					img := backgroundProbe(t, theme, scope, page, 1, 1, 0, source)
					// 100% opacity, 100% brightness: the image keeps its own colors
					// instead of sitting under the old 0.66 theme scrim.
					assertPixelNear(t, img, backgroundProbeX, backgroundProbeY, [3]uint8{40, 180, 90}, 2)
				})
			}
		}
	}
}

func TestBackgroundOpacityMixesWithThemeBase(t *testing.T) {
	source := color.RGBA{R: 200, G: 100, B: 50, A: 255}
	for _, tc := range []struct {
		name    string
		theme   string
		opacity float64
		want    [3]uint8
	}{
		// Dark theme background #191a1f at 50% over the image.
		{"dark half", "dark", 0.5, [3]uint8{113, 63, 41}},
		// Light theme background #ffffff at 50%.
		{"light half", "light", 0.5, [3]uint8{228, 178, 153}},
		// Zero opacity is the plain theme background, never the bare window.
		{"dark zero", "dark", 0, [3]uint8{25, 26, 31}},
		{"light zero", "light", 0, [3]uint8{255, 255, 255}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := backgroundProbe(t, tc.theme, "app", "", tc.opacity, 1, 0, source)
			assertPixelNear(t, img, backgroundProbeX, backgroundProbeY, tc.want, 3)
		})
	}
}

func TestBackgroundBrightnessScalesBothSides(t *testing.T) {
	source := color.RGBA{R: 120, G: 80, B: 40, A: 255}
	for _, tc := range []struct {
		brightness float64
		want       [3]uint8
	}{
		{0, [3]uint8{0, 0, 0}},
		{0.5, [3]uint8{60, 40, 20}},
		{1, [3]uint8{120, 80, 40}},
		{1.5, [3]uint8{180, 120, 60}},
		{2, [3]uint8{240, 160, 80}},
	} {
		t.Run(strconv.FormatFloat(tc.brightness, 'g', -1, 64), func(t *testing.T) {
			img := backgroundProbe(t, "dark", "app", "", 1, tc.brightness, 0, source)
			assertPixelNear(t, img, backgroundProbeX, backgroundProbeY, tc.want, 3)
		})
	}
}

func TestBackgroundBrightnessAndBlurApplyTogether(t *testing.T) {
	// A native-size picture halves at x=590 so Blur has to mix the two colors
	// itself; an upscaled block picture already blends at the seam.
	source := image.NewRGBA(image.Rect(0, 0, 1180, 760))
	draw.Draw(source, image.Rect(0, 0, 590, 760), image.NewUniform(color.RGBA{R: 120, G: 80, B: 40, A: 255}), image.Point{}, draw.Src)
	draw.Draw(source, image.Rect(590, 0, 1180, 760), image.NewUniform(color.RGBA{R: 40, G: 80, B: 120, A: 255}), image.Point{}, draw.Src)
	a := testApp()
	a.themeMode = "dark"
	a.themeSet = false
	a.home.backgroundImage = ui.NewBitmap(source)
	a.home.backgroundScope = "app"
	a.home.backgroundFit = "fill"
	a.home.backgroundOpacity = 1
	a.home.backgroundBrightness = 2
	a.home.backgroundBlur = 10
	tt := ui.NewTester(a.view, 1180, 760)
	img := tt.Image()
	tt.Close()
	// The two halves become (240,160,80) and (80,160,240) at 200% brightness.
	// Across the seam the blur mixes them: the green stays 160 while red and
	// blue reach each other instead of keeping one half's colors. A solid
	// picture could not tell whether Blur applied at all, and no Blur would
	// leave one side's own colors at the seam.
	assertPixelNear(t, img, 590, 120, [3]uint8{160, 160, 160}, 40)
}

func TestHomeBackgroundBrightnessKeepsComposerSurfaceReadable(t *testing.T) {
	white := reviewImage(t, 8, 8, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	a := testApp()
	a.themeMode = "dark"
	a.themeSet = false
	a.home.backgroundImage = white
	a.home.backgroundScope = "home"
	a.home.backgroundOpacity = 1
	a.home.backgroundBrightness = 1.5
	tt := ui.NewTester(a.view, 1180, 760)
	t.Cleanup(tt.Close)
	// 150% brightness keeps a white background white; the composer keeps its
	// own translucent surface above the image instead of a full-surface veil.
	assertPixelNear(t, tt.Image(), 600, 752, [3]uint8{255, 255, 255}, 3)
	hint, ok := tt.Find(T("Enter 发送 · Shift + Enter 换行"))
	if !ok {
		t.Fatalf("composer hint missing: %q", tt.Texts())
	}
	button, ok := tt.AccessByRole(ui.RoleButton, T("发送"))
	if !ok {
		t.Fatalf("send button missing: %q", tt.Texts())
	}
	assertPixelNear(t, tt.Image(), int(hint.X)+5, int(button.Bounds.Y+button.Bounds.H/2), [3]uint8{72, 73, 78}, 8)
}

func floatPtr(v float64) *float64 { return &v }

// darkPixels counts pixels in r that are much darker than the bright test
// picture, so a glyph outline shows up even when the text fill matches the
// picture.
func darkPixels(img *image.RGBA, r ui.Rect, max uint8) int {
	bounds := img.Bounds()
	x0, y0 := int(r.X), int(r.Y)
	x1, y1 := int(r.X+r.W), int(r.Y+r.H)
	if x0 < bounds.Min.X {
		x0 = bounds.Min.X
	}
	if y0 < bounds.Min.Y {
		y0 = bounds.Min.Y
	}
	if x1 > bounds.Max.X {
		x1 = bounds.Max.X
	}
	if y1 > bounds.Max.Y {
		y1 = bounds.Max.Y
	}
	count := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := img.RGBAAt(x, y)
			if c.R < max && c.G < max && c.B < max {
				count++
			}
		}
	}
	return count
}

func brightBackgroundApp(t *testing.T, scope string) *nativeApp {
	t.Helper()
	a := testApp()
	a.themeMode = "dark"
	a.themeSet = false
	a.home.backgroundImage = reviewImage(t, 8, 8, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	a.home.backgroundScope = scope
	a.home.backgroundOpacity = 1
	return a
}

// TestHomeTitleStaysReadableOverBrightBackground pins the glyph outline: at
// 100% opacity a bright picture used to swallow the light dark-theme title
// completely. The outline in the theme base color keeps it visible without a
// full-surface veil.
func TestHomeTitleStaysReadableOverBrightBackground(t *testing.T) {
	locale := CurrentLocale()
	t.Cleanup(func() { SetLocale(locale) })
	a := brightBackgroundApp(t, "app")
	// Use Latin glyphs for both pixel samples on runners without CJK fonts.
	SetLocale("en")
	tt := ui.NewTester(a.view, 1180, 760)
	t.Cleanup(tt.Close)
	subtitle, ok := tt.Find(T(" : Make OSCHINA Tokens Harness eXecution"))
	if !ok {
		t.Fatalf("home subtitle missing: %q", tt.Texts())
	}
	preset, ok := tt.Find(T(homePresetByID(a.home.preset).sub(CurrentLocale())))
	if !ok {
		t.Fatalf("home preset subtitle missing: %q", tt.Texts())
	}
	img := tt.Image()
	// The subtitle is muted on the dark theme, so the sample must stay below
	// its own color to count only the darker glyph outline. The preset subtitle
	// is bright, so its sample can be looser and still exclude the fill.
	if dark := darkPixels(img, subtitle, 120); dark < 10 {
		t.Fatalf("home subtitle has %d outline pixels over the bright picture, want a visible outline (rect %+v)", dark, subtitle)
	}
	if dark := darkPixels(img, preset, 160); dark < 10 {
		t.Fatalf("home preset subtitle has %d outline pixels over the bright picture, want a visible outline (rect %+v)", dark, preset)
	}
}

// TestChatMarkdownStaysReadableOverBrightBackground pins the same outline on
// reply text: the assistant Markdown sits directly on the app-wide picture, so
// a picture colored like the text must not erase it.
func TestChatMarkdownStaysReadableOverBrightBackground(t *testing.T) {
	a := brightBackgroundApp(t, "app")
	a.currentSession = "s1"
	a.messages = []*chatMessage{{ID: "m1", Kind: messageAssistant, Text: "reply on the picture", Done: true}}
	a.messageIndex = map[string]*chatMessage{"m1": a.messages[0]}
	tt := ui.NewTester(a.view, 1180, 760)
	t.Cleanup(tt.Close)
	reply, ok := tt.Find("reply on the picture")
	if !ok {
		t.Fatalf("assistant reply missing: %q", tt.Texts())
	}
	img := tt.Image()
	if dark := darkPixels(img, reply, 200); dark < 10 {
		t.Fatalf("assistant reply has %d outline pixels over the bright picture, want a visible outline (rect %+v)", dark, reply)
	}
}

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
