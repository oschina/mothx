package desktop

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/egoist/mygo"
)

func TestNativeTrayIconIsColouredMarkOnWhiteTile(t *testing.T) {
	data := nativeTrayIcon()
	if len(data) == 0 {
		t.Fatal("native tray icon is empty")
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode native tray icon: %v", err)
	}
	bounds := img.Bounds()
	if bounds.Dx() != 128 || bounds.Dy() != 128 {
		t.Fatalf("native tray icon = %dx%d, want 128x128", bounds.Dx(), bounds.Dy())
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Fatal("native tray icon corners must stay transparent")
	}
	// The tile above the mark is opaque white.
	r, g, b, a := img.At(64, 18).RGBA()
	if a != 0xffff || r != 0xffff || g != 0xffff || b != 0xffff {
		t.Fatalf("tray tile pixel (64,18) = (%d,%d,%d,%d), want opaque white", r, g, b, a)
	}
	opaque := 0
	coloured := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			if a == 0 {
				continue
			}
			opaque++
			// The brand mark is teal: the green and blue channels sit above
			// red. A monochrome template would leave all three equal.
			if g > r && b > r {
				coloured++
			}
		}
	}
	if opaque == 0 {
		t.Fatal("native tray icon has no opaque pixels")
	}
	if opaque == bounds.Dx()*bounds.Dy() {
		t.Fatal("native tray icon has no transparent pixels")
	}
	if coloured == 0 {
		t.Fatal("native tray icon lost the MothX teal colour")
	}
}

func TestTrayMenuShowsWindowAndQuits(t *testing.T) {
	app := testApp()
	SetLocale("en")
	t.Cleanup(func() { SetLocale("zh") })
	items := app.trayMenu().Items()
	if len(items) != 3 {
		t.Fatalf("tray menu items = %d, want 3", len(items))
	}
	if items[0].Label != "Show Window" {
		t.Fatalf("tray menu label = %q, want %q", items[0].Label, "Show Window")
	}
	if items[1].Type != mygo.MenuItemSeparator {
		t.Fatalf("tray menu second item type = %q, want separator", items[1].Type)
	}
	if items[2].Role != mygo.RoleQuit {
		t.Fatalf("tray menu last item role = %q, want quit", items[2].Role)
	}
}
