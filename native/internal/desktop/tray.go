package desktop

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"math"
	"runtime"
	"sync"

	"github.com/egoist/mygo"
	xdraw "golang.org/x/image/draw"

	"github.com/oschina/mothx/native/internal/icons"
)

// nativeTrayID names the tray icon across launches so panels remember where
// the user placed it and whether it is shown.
const nativeTrayID = "mothx-native"

// nativeTrayIcon is the coloured MothX brand mark on a white rounded tile.
// Status bars are light or dark and draw no plate of their own, so a tile
// keeps the mark legible and recognisable everywhere, like a small app icon.
var nativeTrayIcon = sync.OnceValue(func() []byte {
	src, err := png.Decode(bytes.NewReader(icons.LogoPNG()))
	if err != nil {
		return nil
	}
	const (
		side   = 128
		radius = 30
		margin = 16
	)
	icon := image.NewNRGBA(image.Rect(0, 0, side, side))
	plate := roundedRectMask(side, radius)
	white := color.NRGBA{0xff, 0xff, 0xff, 0xff}
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			a := plate[y*side+x]
			// Premultiplied white with the mask's coverage as alpha.
			icon.SetNRGBA(x, y, color.NRGBA{white.R, white.G, white.B, a})
		}
	}
	bounds := src.Bounds()
	mark := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(mark, mark.Bounds(), src, bounds.Min, draw.Src)
	box := side - 2*margin
	scaled := image.NewNRGBA(image.Rect(0, 0, box, box))
	xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), mark, mark.Bounds(), xdraw.Over, nil)
	offset := margin
	draw.Draw(icon, image.Rect(offset, offset, offset+box, offset+box), scaled, image.Point{}, draw.Over)
	var out bytes.Buffer
	if err := png.Encode(&out, icon); err != nil {
		return nil
	}
	return out.Bytes()
})

// roundedRectMask returns one coverage byte per pixel for a square with
// antialiased rounded corners.
func roundedRectMask(side, radius int) []byte {
	mask := make([]byte, side*side)
	f := float64(side)
	r := float64(radius)
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			cx, cy := float64(x)+0.5, float64(y)+0.5
			// Distance outside the rounded rectangle, positive outside.
			dx := math.Max(math.Max(r-cx, cx-(f-r)), 0)
			dy := math.Max(math.Max(r-cy, cy-(f-r)), 0)
			d := math.Hypot(dx, dy)
			coverage := r - d + 0.5
			if coverage <= 0 {
				continue
			}
			if coverage > 1 {
				coverage = 1
			}
			mask[y*side+x] = byte(coverage*255 + 0.5)
		}
	}
	return mask
}

// setupTray adds the MothX icon to the menu bar (macOS) or the notification
// area in the status bar (Linux, Windows). Clicking it brings the main window
// forward; its menu offers the same action and quitting the app.
func (a *nativeApp) setupTray() {
	if a == nil {
		return
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      nativeTrayID,
		Icon:    nativeTrayIcon(),
		ToolTip: nativeAppName,
	})
	if err != nil {
		log.Printf("native tray: %v", err)
		return
	}
	a.tray = tray
	tray.OnClick(func() { a.showFromTray() })
	if runtime.GOOS == "darwin" {
		// A menu set for the whole lifetime would consume the primary click
		// on macOS; install it only for the right-click popup.
		tray.OnRightClick(func() {
			tray.SetMenu(a.trayMenu())
			defer tray.SetMenu(nil)
			tray.PopUpMenu()
		})
		return
	}
	tray.SetMenu(a.trayMenu())
}

func (a *nativeApp) trayMenu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: T("显示窗口"), Click: func(*mygo.MenuItem, *mygo.Window) { a.showFromTray() }},
		mygo.Separator(),
		{Role: mygo.RoleQuit},
	})
}

// refreshTrayMenu rebuilds the persistent menu after a locale change. macOS
// builds its menu when the popup opens, so it needs no refresh.
func (a *nativeApp) refreshTrayMenu() {
	if a == nil || a.tray == nil || runtime.GOOS == "darwin" {
		return
	}
	a.tray.SetMenu(a.trayMenu())
}

// showFromTray restores the main window if it is minimized or hidden and
// brings it to the front.
func (a *nativeApp) showFromTray() {
	if a == nil || a.closing.Load() {
		return
	}
	win := a.win
	if win == nil || win.IsDestroyed() {
		return
	}
	win.Show()
	if win.IsMinimized() {
		win.Restore()
	}
	win.Focus()
	mygo.App.Focus()
}

func (a *nativeApp) closeTray() {
	if a == nil || a.tray == nil {
		return
	}
	a.tray.Destroy()
	a.tray = nil
}
