package icons

import (
	_ "embed"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The brand mark is the same moth used by the MothX desktop app and docs.
//
//go:embed assets/mothx.png
var mothxLogoPNG []byte

// LogoPNG returns the transparent MothX brand mark, which the system can tint
// as a template image for the menu bar or notification area.
func LogoPNG() []byte {
	return mothxLogoPNG
}

var mothxLogo = func() *ui.Bitmap {
	b, err := ui.DecodeBitmap(mothxLogoPNG)
	if err != nil {
		return nil
	}
	return b
}()

func svg(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	IconLogo         = svg(`<path d="M12 3.5c-1.9 1.2-3.1 3.3-3.1 5.6 0 1.2.4 2.3 1 3.2-1.9.3-3.4 1.6-4.1 3.4-.9 2.4.4 5 2.9 5.7 2 .6 4.1-.4 4.6-2.4"/><path d="M12 3.5c1.9 1.2 3.1 3.3 3.1 5.6 0 1.2-.4 2.3-1 3.2 1.9.3 3.4 1.6 4.1 3.4.9 2.4-.4 5-2.9 5.7-2 .6-4.1-.4-4.6-2.4"/><circle cx="12" cy="16.5" r="1.1" fill="currentColor" stroke="none"/>`)
	IconPlus         = svg(`<path d="M12 5v14M5 12h14"/>`)
	IconSearch       = svg(`<circle cx="11" cy="11" r="7"/><path d="m20 20-3.6-3.6"/>`)
	IconFolder       = svg(`<path d="M3.5 7.5a2 2 0 0 1 2-2h3l2 2h8a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z"/>`)
	IconChevronRight = svg(`<path d="m9 6 6 6-6 6"/>`)
	IconChevronDown  = svg(`<path d="m6 9 6 6 6-6"/>`)
	IconChat         = svg(`<path d="M20 12a8 8 0 0 1-11.6 7.1L4 20l1-4.2A8 8 0 1 1 20 12z"/>`)
	IconSun          = svg(`<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>`)
	IconMoon         = svg(`<path d="M20 14.2A8 8 0 0 1 9.8 4a8 8 0 1 0 10.2 10.2z"/>`)
	IconPanelLeft    = svg(`<rect x="3.5" y="4.5" width="17" height="15" rx="2.5"/><path d="M9 4.5v15"/>`)
	IconPanelRight   = svg(`<rect x="3.5" y="4.5" width="17" height="15" rx="2.5"/><path d="M15 4.5v15"/>`)
	IconArrowUp      = svg(`<path d="M12 19V5M6 11l6-6 6 6"/>`)
	IconStop         = svg(`<rect x="7" y="7" width="10" height="10" rx="2" fill="currentColor" stroke="none"/>`)
	IconPaperclip    = svg(`<path d="m20 11-8.5 8.5a5 5 0 0 1-7-7L13 4a3.4 3.4 0 0 1 4.8 4.8l-8.5 8.5a1.8 1.8 0 0 1-2.5-2.5l8-8"/>`)
	IconX            = svg(`<path d="M6 6l12 12M18 6 6 18"/>`)
	IconMinimize     = svg(`<path d="M5 12h14"/>`)
	IconMaximize     = svg(`<rect x="6" y="6" width="12" height="12" rx="1"/>`)
	IconRestore      = svg(`<rect x="6" y="8" width="10" height="10" rx="1"/><path d="M9 8V6.5A1.5 1.5 0 0 1 10.5 5h7A1.5 1.5 0 0 1 19 6.5v7a1.5 1.5 0 0 1-1.5 1.5H16"/>`)
	IconWrench       = svg(`<path d="M14.5 6.5a4 4 0 0 0-5.2 5.2L4 17l3 3 5.3-5.3a4 4 0 0 0 5.2-5.2l-2.4 2.4-2.9-.6-.6-2.9z"/>`)
	IconTerminal     = svg(`<path d="m5 7 5 5-5 5M13 17h6"/>`)
	IconFile         = svg(`<path d="M14 3.5H7a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8.5z"/><path d="M14 3.5v5h5"/>`)
	IconImage        = svg(`<rect x="3.5" y="4.5" width="17" height="15" rx="2.5"/><circle cx="9" cy="10" r="1.6"/><path d="m4.5 17 4.8-4.8a2 2 0 0 1 2.8 0l2 2 1.9-1.9a2 2 0 0 1 2.8 0l2.7 2.7"/>`)
	IconCheck        = svg(`<path d="m5 12.5 4.5 4.5L19 7.5"/>`)
	IconAlert        = svg(`<path d="M12 4 3 20h18z"/><path d="M12 10v4M12 17.5v.1"/>`)
	IconSpark        = svg(`<path d="M12 3.5 13.8 9l5.5 1.8-5.5 1.8L12 18l-1.8-5.4L4.7 10.8 10.2 9z"/>`)
	IconZap          = svg(`<path d="M13 2 3 14h7l-1 8 10-12h-7z"/>`)
	IconHome         = svg(`<path d="m3 10 9-7.5L21 10"/><path d="M5 9.5V21h14V9.5"/>`)
	IconSlash        = svg(`<path d="M17 4 7 20"/>`)
	IconGlobe        = svg(`<circle cx="12" cy="12" r="8"/><path d="M4 12h16M12 4c2.2 2.2 3.3 5 3.3 8S14.2 17.8 12 20c-2.2-2.2-3.3-5-3.3-8S9.8 6.2 12 4z"/>`)
	IconSliders      = svg(`<path d="M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3"/><path d="M1 14h6M9 8h6M17 16h6"/>`)
	IconSettings     = svg(`<path d="M10.97 5.48 11.14 2.64h1.72l.17 2.84 2.85 1.18 2.13-1.88 1.21 1.21-1.88 2.13 1.18 2.85 2.84.17v1.72l-2.84.17-1.18 2.85 1.88 2.13-1.21 1.21-2.13-1.88-2.85 1.18-.17 2.84h-1.72l-.17-2.84-2.85-1.18-2.13 1.88-1.21-1.21 1.88-2.13-1.18-2.85-2.84-.17v-1.72l2.84-.17 1.18-2.85-1.88-2.13 1.21-1.21 2.13 1.88 2.85-1.18z"/><circle cx="12" cy="12" r="3"/>`)
	IconArrowLeft    = svg(`<path d="M19 12H5M12 19l-7-7 7-7"/>`)
	IconCpu          = svg(`<rect x="7" y="7" width="10" height="10" rx="2"/><path d="M2 10h2M2 14h2M20 10h2M20 14h2M10 2v2M14 2v2M10 20v2M14 20v2"/><rect x="9" y="9" width="6" height="6" rx="1"/>`)
	IconBook         = svg(`<path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20"/><path d="M4 4.5A2.5 2.5 0 0 1 6.5 7H20v13H6.5A2.5 2.5 0 0 1 4 17.5v-13z"/>`)
	IconShop         = svg(`<path d="M3 3h18v4H3zM3 7l2 11h14l2-11"/><path d="M9 14a2 2 0 0 0 4 0"/>`)
	IconUsers        = svg(`<circle cx="9" cy="7.8" r="3.4"/><path d="M2.9 19.8a6.1 6.1 0 0 1 12.2 0"/><circle cx="17.5" cy="7" r="2.7"/><path d="M15.4 12.4a5.9 5.9 0 0 1 5.8 5.9"/>`)
	IconClock        = svg(`<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 3"/>`)
	IconServer       = svg(`<rect x="4" y="3" width="16" height="6" rx="2"/><rect x="4" y="15" width="16" height="6" rx="2"/><circle cx="8" cy="6" r="1"/><circle cx="8" cy="18" r="1"/>`)
	IconRefresh      = svg(`<path d="M21 12a9 9 0 1 1-2.64-6.36"/><path d="M21 3v9h-9"/>`)
	IconList         = svg(`<path d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01"/>`)
	IconBranch       = svg(`<circle cx="6" cy="6" r="2"/><circle cx="6" cy="18" r="2"/><circle cx="18" cy="6" r="2"/><path d="M6 8v8M18 8v1a3 3 0 0 1-3 3H9"/>`)
	IconDoc          = svg(`<path d="M14 3.5H7a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8.5z"/><path d="M14 3.5v5h5"/>`)
	IconMore         = svg(`<circle cx="5" cy="12" r="1.4" fill="currentColor" stroke="none"/><circle cx="12" cy="12" r="1.4" fill="currentColor" stroke="none"/><circle cx="19" cy="12" r="1.4" fill="currentColor" stroke="none"/>`)
	IconPin          = svg(`<path d="M9 3.5h6l-1 5 3 3v2H7v-2l3-3z"/><path d="M12 13.5v7"/>`)
)

// mothxLogoView shows the official MothX mark, with the drawn icon as a
// fallback for a platform where decoding the embedded bitmap fails.
func LogoView(size float32) {
	if mothxLogo != nil {
		ui.Image(mothxLogo).Fit(ui.Contain).Style(s.Width(size), s.Height(size))
		return
	}
	ui.Icon(IconLogo).Style(s.FontSize(size), s.TextColor(s.Palette.Accent))
}
