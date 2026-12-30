package desktop

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestFontDisplayZoom(t *testing.T) {
	for _, tc := range []struct {
		w, h  int
		scale float64
		want  float32
	}{
		{1920, 1080, 1, 1}, {3840, 1600, 1, 1}, {3840, 2160, 1, 1.5}, {2160, 3840, 1, 1.5},
		{3072, 1728, 1.25, 1.2}, {2560, 1440, 1.5, 1}, {1920, 1080, 2, 1},
	} {
		d := measureDisplay(mygo.Display{Bounds: mygo.Rectangle{Width: tc.w, Height: tc.h}, ScaleFactor: tc.scale})
		f := fontPreferences{}.normalized()
		if got := f.zoom(d); got != tc.want {
			t.Errorf("%+v: got %v, want %v", tc, got, tc.want)
		}
		f.DisableAuto4K = true
		if f.zoom(d) != 1 {
			t.Errorf("disabled zoom on %+v", d)
		}
	}
}

func TestFontPreferencesIndependentChat(t *testing.T) {
	a := testApp()
	a.applyNativePreferences(nativePreferences{})
	if a.fonts.zoom(displayMetrics{}) != 1 || a.fonts.chatSize() != 13 || a.fonts.DisableAuto4K {
		t.Fatalf("legacy defaults: %+v", a.fonts)
	}
	a.prefsPath = filepath.Join(t.TempDir(), nativePreferencesFile)
	a.fonts = fontPreferences{InterfaceFont: "serif", InterfaceSize: 16, ChatFont: "sans-serif", ChatSize: 20, DisableAuto4K: true}
	if err := a.saveNativePreferences(); err != nil {
		t.Fatal(err)
	}
	prefs, ok := loadNativePreferences(a.prefsPath)
	b := testApp()
	b.applyNativePreferences(prefs)
	if !ok || b.fonts != a.fonts {
		t.Fatalf("reloaded %+v", b.fonts)
	}
	var family string
	var zoom float32
	newTestWindow(t, func() { p := b.applyTheme(); family = p.T.Font; zoom = ui.Current().Zoom() }, 1180, 760)
	if family != "serif" || b.md.Theme.Font != "sans-serif" || math.Abs(float64(zoom*b.md.Theme.FontSize-20)) > 0.001 {
		t.Fatalf("interface %q zoom %v chat %q %v", family, zoom, b.md.Theme.Font, b.md.Theme.FontSize)
	}
}

func TestFontSettingsControls(t *testing.T) {
	a := testApp()
	a.display = displayMetrics{3840, 2160, 1}
	a.fontNames = []string{"", "serif", "sans-serif"}
	a.prefsPath = filepath.Join(t.TempDir(), nativePreferencesFile)
	tt := newTestWindow(t, func() { a.fontSettings(a.applyTheme()) }, 1180, 760)
	for _, label := range []string{"4K 自动缩放", "系统默认字体", "serif", "13", "16"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %s: %v, %v", label, err, tt.Texts())
		}
		tt.Frame()
	}
	prefs, ok := loadNativePreferences(a.prefsPath)
	if !ok || !prefs.Fonts.DisableAuto4K || prefs.Fonts.InterfaceFont != "serif" || prefs.Fonts.InterfaceSize != 16 || prefs.Fonts.ChatSize != 13 {
		t.Fatalf("saved %+v", prefs.Fonts)
	}
}
