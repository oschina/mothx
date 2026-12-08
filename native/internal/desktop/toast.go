package desktop

import (
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Toast is the Native shell's transient non-blocking feedback layer. Toasts
// never replace canonical run/session state: operations still write their
// durable outcome through ACP, and a toast only makes the result discoverable
// after the initiating action has left the composer.

const (
	maxToasts        = 3
	toastDisplayTime = 3200 * time.Millisecond
)

type toastItem struct {
	ID    int64
	Text  string
	Error bool
}

func (a *nativeApp) showToast(text string) {
	a.showToastKind(text, false)
}

func (a *nativeApp) showErrorToast(text string) {
	a.showToastKind(text, true)
}

func (a *nativeApp) showToastKind(text string, isError bool) {
	if text == "" {
		return
	}
	id := atomic.AddInt64(&a.toastSeq, 1)
	a.toasts = append(a.toasts, toastItem{ID: id, Text: text, Error: isError})
	if len(a.toasts) > maxToasts {
		a.toasts = a.toasts[len(a.toasts)-maxToasts:]
	}
	time.AfterFunc(toastDisplayTime, func() {
		a.dispatch(func() { a.dismissToast(id) })
	})
}

func (a *nativeApp) dismissToast(id int64) {
	if len(a.toasts) == 0 {
		return
	}
	out := a.toasts[:0]
	for _, toast := range a.toasts {
		if toast.ID != id {
			out = append(out, toast)
		}
	}
	a.toasts = out
}

func (a *nativeApp) toastView(p palette) {
	if len(a.toasts) == 0 {
		return
	}
	ui.Column().Style(s.Position(s.Absolute), s.Right(22), s.Bottom(22), s.Width(340), s.Gap(7), s.ZIndex(300)).
		HitTest(func(x, y float32, r ui.Rect) bool { return false }).Children(func() {
		for _, toast := range a.toasts {
			toast := toast
			bg := p.T.Surface
			border := p.T.Border
			textColor := p.T.Text
			if toast.Error {
				bg = p.ErrorBg
				border = s.RGBA(255, 107, 107, 0.35)
				textColor = p.T.Danger
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(9, 11), s.Radius(9), s.Background(bg), s.BorderWidth(1), s.BorderColor(border)).Children(func() {
				if toast.Error {
					ui.Icon(iconAlert).Style(s.FontSize(13), s.TextColor(p.T.Danger))
				} else {
					ui.Icon(iconCheck).Style(s.FontSize(13), s.TextColor(p.T.Success))
				}
				ui.Text(T(toast.Text)).Style(s.FontSize(11), s.TextColor(textColor), s.LineHeight(1.35), s.Grow(1))
				ui.ButtonBase().Style(s.Width(20), s.Height(20), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
					ui.Icon(iconX).Style(s.FontSize(10), s.TextColor(p.T.TextMuted))
				}).OnClick(func() {
					a.dismissToast(toast.ID)

					a.repaint()
				})
			})
		}
	})
}
