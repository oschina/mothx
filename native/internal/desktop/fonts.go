package desktop

import (
	"fmt"
	"math"
	"strconv"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	baseFontSize     = 13
	minFontSize      = 11
	maxInterfaceSize = 17
	maxChatSize      = 28
)

type fontPreferences struct {
	InterfaceFont string `json:"interfaceFont,omitempty"`
	InterfaceSize int    `json:"interfaceSize"`
	ChatFont      string `json:"chatFont,omitempty"`
	ChatSize      int    `json:"chatSize"`
	DisableAuto4K bool   `json:"disableAuto4K,omitempty"`
}

func (f fontPreferences) normalized() fontPreferences {
	if f.InterfaceSize < minFontSize || f.InterfaceSize > maxInterfaceSize {
		f.InterfaceSize = baseFontSize
	}
	if f.ChatSize < minFontSize || f.ChatSize > maxChatSize {
		f.ChatSize = baseFontSize
	}
	return f
}

func (f fontPreferences) chatFamily() string {
	if f.ChatFont == "" {
		return "system-ui"
	}
	return f.ChatFont
}

// The shell uses fixed DIP sizes throughout. Zoom controls with their labels,
// then undo just that factor for chat, keeping the display adjustment.
func (f fontPreferences) chatSize() float32 {
	return float32(f.ChatSize*baseFontSize) / float32(f.InterfaceSize)
}

func (f fontPreferences) zoom(d displayMetrics) float32 {
	return float32(f.InterfaceSize) / baseFontSize * f.displayZoom(d)
}

type displayMetrics struct {
	width, height int
	scale         float64
}

func measureDisplay(d mygo.Display) displayMetrics {
	// MyGo reports monitor bounds in logical units, including on Windows.
	scale := d.ScaleFactor
	if scale <= 0 {
		scale = 1
	}
	return displayMetrics{int(math.Round(float64(d.Bounds.Width) * scale)), int(math.Round(float64(d.Bounds.Height) * scale)), scale}
}

func (f fontPreferences) displayZoom(d displayMetrics) float32 {
	if f.DisableAuto4K || d.scale <= 0 || max(d.width, d.height) < 3840 || min(d.width, d.height) < 2160 {
		return 1
	}
	return float32(max(1, 1.5/d.scale))
}

func (a *nativeApp) watchDisplay() {
	update := func() {
		d := measureDisplay(mygo.Screen.DisplayMatching(a.win.Bounds()))
		if d != a.display {
			a.display = d
			a.repaint()
		}
	}
	update()
	a.win.OnMove(update)
	a.win.OnResize(update)
	off := mygo.Screen.OnDisplaysChanged(update)
	a.win.OnClosed(off)
}

func (a *nativeApp) fontSettings(p palette) {
	if a.fontNames == nil {
		a.fontNames = []string{""}
		for _, family := range ui.FontFamilies() {
			a.fontNames = append(a.fontNames, family.Name)
		}
	}
	f := &a.fonts
	ui.Column().Style(s.Radius(12), s.Background(p.T.Surface), s.BorderWidth(1), s.BorderColor(p.T.Border)).Children(func() {
		groupRows(p, func() {
			settingRow(p, iconSettings, "整体界面", "", func() { a.fontPicker("interface", &f.InterfaceFont, &f.InterfaceSize, maxInterfaceSize) })
		}, func() {
			settingRow(p, iconChat, "聊天正文", "", func() { a.fontPicker("chat", &f.ChatFont, &f.ChatSize, maxChatSize) })
		}, func() {
			desc := T("4K 屏幕上将系统缩放补足至 150%")
			if d := a.display; d.width > 0 && d.height > 0 {
				desc += fmt.Sprintf(" · %d × %d · %s %.0f%%", d.width, d.height, T("额外缩放"), 100*f.displayZoom(d))
			}
			settingRow(p, iconSun, "4K 自动缩放", desc, func() {
				enabled := ui.NewSignal(!f.DisableAuto4K)
				ui.Switch(enabled, "").Key("appearance-auto-4k").Label(T("4K 自动缩放")).OnChange(func() {
					f.DisableAuto4K = !enabled.Peek()
					a.saveFonts()
				})
			})
		})
	})
}

func (a *nativeApp) fontPicker(key string, family *string, size *int, limit int) {
	ui.Row().Style(s.Gap(6)).Children(func() {
		font := ui.NewSignal(*family)
		ui.SelectNamed(font, a.fontNames, func(name string) string {
			if name == "" {
				return T("系统默认字体")
			}
			return name
		}).Key("appearance-" + key + "-font").Style(s.Width(164)).OnChange(func() {
			*family = font.Peek()
			a.saveFonts()
		})
		sizes := make([]string, 0, limit-minFontSize+1)
		for n := minFontSize; n <= limit; n++ {
			sizes = append(sizes, strconv.Itoa(n))
		}
		selected := ui.NewSignal(strconv.Itoa(*size))
		ui.Select(selected, sizes).Key("appearance-" + key + "-size").Style(s.Width(64)).OnChange(func() {
			*size, _ = strconv.Atoi(selected.Peek())
			a.saveFonts()
		})
	})
}

func (a *nativeApp) saveFonts() {
	_ = a.saveNativePreferences()
	a.repaint()
}
