package tui

import (
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/tui/i18n"
)

func TestFooterChineseDirectory(t *testing.T) {
	for path, want := range map[string]string{
		strings.Repeat("中", 15):        strings.Repeat("中", 15),
		strings.Repeat("中", 16) + "/a": "..." + strings.Repeat("中", 12) + "/a",
	} {
		app := App{cwd: path, width: 120, translator: i18n.New(i18n.LanguageEN)}
		if footer := stripANSI(app.renderBuiltinFooter()); !strings.Contains(footer, want) {
			t.Errorf("footer for %q = %q, want %q", path, footer, want)
		}
	}
}
