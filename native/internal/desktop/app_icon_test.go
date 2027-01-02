package desktop

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeAppIconIsSquarePNG(t *testing.T) {
	icon := nativeAppIcon()
	if len(icon) == 0 {
		t.Fatal("native app icon is empty")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(icon))
	if err != nil {
		t.Fatalf("decode native app icon: %v", err)
	}
	if cfg.Width != cfg.Height || cfg.Width < 256 {
		t.Fatalf("native app icon = %dx%d, want a square at least 256 px", cfg.Width, cfg.Height)
	}
}

func TestNativeAppIconIsColouredMarkOnWhiteTile(t *testing.T) {
	data := nativeAppIcon()
	if len(data) == 0 {
		t.Fatal("native app icon is empty")
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode native app icon: %v", err)
	}
	bounds := img.Bounds()
	if _, _, _, a := img.At(bounds.Min.X, bounds.Min.Y).RGBA(); a != 0 {
		t.Fatal("native app icon corners must stay transparent")
	}
	// The tile above the mark is opaque white, not a dark plate.
	centre := bounds.Min.X + bounds.Dx()/2
	top := bounds.Min.Y + bounds.Dy()/8
	r, g, b, a := img.At(centre, top).RGBA()
	if a != 0xffff || r != 0xffff || g != 0xffff || b != 0xffff {
		t.Fatalf("app icon tile pixel (%d,%d) = (%d,%d,%d,%d), want opaque white", centre, top, r, g, b, a)
	}
	opaque, white, coloured := 0, 0, 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			if a == 0 {
				continue
			}
			opaque++
			if r > 0xf000 && g > 0xf000 && b > 0xf000 {
				white++
			}
			// The brand mark is teal: the green and blue channels sit above
			// red. A monochrome template would leave all three equal.
			if g > r && b > r {
				coloured++
			}
		}
	}
	if opaque == 0 {
		t.Fatal("native app icon has no opaque pixels")
	}
	if opaque == bounds.Dx()*bounds.Dy() {
		t.Fatal("native app icon has no transparent pixels")
	}
	if white*2 < opaque {
		t.Fatalf("native app icon tile is not white: %d of %d opaque pixels are white", white, opaque)
	}
	if coloured == 0 {
		t.Fatal("native app icon lost the MothX teal colour")
	}
}

func TestRegisterLinuxTaskbarIconWritesEntryAndRefreshesExec(t *testing.T) {
	dataHome := t.TempDir()
	systemData := t.TempDir()
	icon := nativeAppIcon()

	entryPath := registerLinuxTaskbarIcon(icon, "/opt/mothx/mothx-native", dataHome, []string{systemData})
	wantEntry := filepath.Join(dataHome, "applications", "mothx-native.desktop")
	if entryPath != wantEntry {
		t.Fatalf("desktop entry = %q, want %q", entryPath, wantEntry)
	}
	entry, err := os.ReadFile(entryPath)
	if err != nil {
		t.Fatalf("read desktop entry: %v", err)
	}
	text := string(entry)
	iconPath := filepath.Join(dataHome, "mothx-native", "icon.png")
	for _, want := range []string{
		"[Desktop Entry]\n",
		"Type=Application\n",
		"Name=MothX Native\n",
		"Exec=/opt/mothx/mothx-native\n",
		"Icon=" + iconPath + "\n",
		"StartupWMClass=mothx-native\n",
		"NoDisplay=true\n",
		generatedLinuxDesktopEntryValue + "\n",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("desktop entry missing %q:\n%s", want, text)
		}
	}
	writtenIcon, err := os.ReadFile(iconPath)
	if err != nil {
		t.Fatalf("read taskbar icon: %v", err)
	}
	if !bytes.Equal(writtenIcon, icon) {
		t.Fatal("taskbar icon does not match the embedded MothX app icon")
	}

	refreshed := registerLinuxTaskbarIcon(icon, "/opt/mothx/new dir/mothx-native", dataHome, []string{systemData})
	if refreshed != wantEntry {
		t.Fatalf("refreshed desktop entry = %q, want %q", refreshed, wantEntry)
	}
	entry, err = os.ReadFile(entryPath)
	if err != nil {
		t.Fatalf("re-read desktop entry: %v", err)
	}
	if !strings.Contains(string(entry), `Exec="/opt/mothx/new dir/mothx-native"`+"\n") {
		t.Fatalf("desktop entry did not refresh its quoted Exec path:\n%s", entry)
	}
	if strings.Count(string(entry), "Exec=") != 1 {
		t.Fatalf("desktop entry has duplicate Exec keys:\n%s", entry)
	}
}

func TestRegisterLinuxTaskbarIconSkipsInstalledEntry(t *testing.T) {
	dataHome := t.TempDir()
	systemData := t.TempDir()
	appDir := filepath.Join(systemData, "applications")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatalf("create applications dir: %v", err)
	}
	installed := "[Desktop Entry]\nType=Application\nName=MothX Native\nExec=/usr/bin/mothx-native\nIcon=mothx-native\nStartupWMClass=mothx-native\n"
	if err := os.WriteFile(filepath.Join(appDir, "mothx-native.desktop"), []byte(installed), 0o644); err != nil {
		t.Fatalf("write installed entry: %v", err)
	}
	if path := registerLinuxTaskbarIcon(nativeAppIcon(), "/opt/mothx/mothx-native", dataHome, []string{systemData}); path != "" {
		t.Fatalf("registered duplicate desktop entry %q", path)
	}
	if _, err := os.Stat(filepath.Join(dataHome, "applications", "mothx-native.desktop")); !os.IsNotExist(err) {
		t.Fatalf("wrote a desktop entry over an installed one: %v", err)
	}

	otherHome := t.TempDir()
	otherData := t.TempDir()
	otherApps := filepath.Join(otherData, "applications")
	if err := os.MkdirAll(otherApps, 0o755); err != nil {
		t.Fatalf("create other applications dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(otherApps, "mothx-custom.desktop"), []byte(installed), 0o644); err != nil {
		t.Fatalf("write StartupWMClass entry: %v", err)
	}
	if path := registerLinuxTaskbarIcon(nativeAppIcon(), "/opt/mothx/mothx-native", otherHome, []string{otherData}); path != "" {
		t.Fatalf("registered an entry despite StartupWMClass match: %q", path)
	}
}

func TestDesktopExecPathQuotesReservedCharacters(t *testing.T) {
	cases := map[string]string{
		"/opt/mothx/mothx-native":        "/opt/mothx/mothx-native",
		"/opt/My Apps/mothx-native":      `"/opt/My Apps/mothx-native"`,
		`/opt/a"b/c`:                     `"/opt/a\"b/c"`,
		"/opt/100%/mothx-native":         "/opt/100%%/mothx-native",
		"/opt/My Apps/100%/mothx-native": `"/opt/My Apps/100%%/mothx-native"`,
	}
	for input, want := range cases {
		if got := desktopExecPath(input); got != want {
			t.Fatalf("desktopExecPath(%q) = %q, want %q", input, got, want)
		}
	}
}
