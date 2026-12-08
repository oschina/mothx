package desktop

import (
	"encoding/json"
	"fmt"
	"github.com/oschina/mothx/native/internal/kit"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// diagnosticLog is the Native main-process diagnostic ring. It is distinct
// from ACP stderr: it records shell launch/connection/request lifecycle facts
// that Electron's diagnostic-logs view also exposes on Desktop. It is local
// presentation state and never becomes Runtime/session truth.

const maxDiagnosticEntries = 200

// nativeStartupError is the structured failure the ACP child prints on stderr
// with the MOTHX_ACP_ERROR marker. Desktop parses the same marker so the user
// sees the Runtime's message and fix instead of a generic process exit.
type nativeStartupError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

func parseNativeStartupErrorLine(line string) (nativeStartupError, bool) {
	const marker = "MOTHX_ACP_ERROR "
	index := strings.Index(line, marker)
	if index < 0 {
		return nativeStartupError{}, false
	}
	var parsed nativeStartupError
	if err := json.Unmarshal([]byte(strings.TrimSpace(line[index+len(marker):])), &parsed); err != nil {
		return nativeStartupError{}, false
	}
	if strings.TrimSpace(parsed.Message) == "" {
		return nativeStartupError{}, false
	}
	if parsed.Code == "" {
		parsed.Code = "acp_startup"
	}
	return parsed, true
}

type diagnosticEntry struct {
	At    time.Time
	Level string
	Text  string
}

var nativeDiagnostics = struct {
	mu      sync.Mutex
	entries []diagnosticEntry
}{}

func addDiagnostic(level, text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	nativeDiagnostics.mu.Lock()
	defer nativeDiagnostics.mu.Unlock()
	nativeDiagnostics.entries = append(nativeDiagnostics.entries, diagnosticEntry{At: time.Now(), Level: level, Text: text})
	if len(nativeDiagnostics.entries) > maxDiagnosticEntries {
		nativeDiagnostics.entries = nativeDiagnostics.entries[len(nativeDiagnostics.entries)-maxDiagnosticEntries:]
	}
}

func clearDiagnostics() {
	nativeDiagnostics.mu.Lock()
	nativeDiagnostics.entries = nil
	nativeDiagnostics.mu.Unlock()
}

func diagnosticSnapshot() []diagnosticEntry {
	nativeDiagnostics.mu.Lock()
	defer nativeDiagnostics.mu.Unlock()
	out := make([]diagnosticEntry, len(nativeDiagnostics.entries))
	copy(out, nativeDiagnostics.entries)
	return out
}

func filterDiagnostics(entries []diagnosticEntry, filter string) []diagnosticEntry {
	filter = strings.ToLower(strings.TrimSpace(filter))
	if filter == "" {
		return entries
	}
	out := make([]diagnosticEntry, 0, len(entries))
	for _, entry := range entries {
		if strings.Contains(strings.ToLower(entry.Text), filter) || strings.Contains(strings.ToLower(entry.Level), filter) {
			out = append(out, entry)
		}
	}
	return out
}

func diagnosticLine(entry diagnosticEntry) string {
	return fmt.Sprintf("%s [%s] %s", entry.At.Format("15:04:05"), entry.Level, entry.Text)
}

func (a *nativeApp) diagnosticLogView(p palette) {
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			kit.StringInput(&a.diagnosticsFilter).
				Placeholder(T("过滤诊断日志")).Key("diagnostics-filter").Style(s.FontSize(11), s.Height(30), s.Padding(0, 8), s.Background(p.T.Background), s.Radius(8), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Grow(1))
			ui.Button(T("清空")).Key("diagnostics-clear").OnClick(func() {
				clearDiagnostics()

				a.repaint()
			})
			ui.Button(T("刷新")).Key("diagnostics-refresh").OnClick(func() {
				addDiagnostic("info", "diagnostics refreshed from the Runtime settings view")

				a.repaint()
			})
		})
		entries := filterDiagnostics(diagnosticSnapshot(), a.diagnosticsFilter)
		if len(entries) == 0 {
			ui.Text(T("没有诊断日志。")).Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted))
			return
		}
		if len(entries) > 60 {
			entries = entries[len(entries)-60:]
		}
		ui.ScrollView().Style(s.Height(180), s.Padding(8, 10), s.Radius(8), s.Background(p.T.Background), s.BorderWidth(1), s.BorderColor(p.T.Border)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				for _, entry := range entries {
					ui.Text(diagnosticLine(entry)).Style(s.Font("monospace"), s.FontSize(9), s.TextColor(p.T.TextMuted)).Selectable()
				}
			})
		})
	})
}
