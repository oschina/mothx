package tui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tools"
	"github.com/oschina/mothx/internal/tui/i18n"
	"github.com/rivo/uniseg"
)

func TestFooterDisplaysRunSandboxFailureAfterModeSwitch(t *testing.T) {
	app := &App{mode: "yolo", width: 180, sandboxInfo: "No sandbox", run: &tuiRun{mode: "agent"}}
	runtime := &agentruntime.SessionRuntime{Source: agentruntime.SourceTUI}
	registry := tools.NewRegistry(t.TempDir(), nil)
	registry.RegisterDefaults()
	settings := config.DefaultSettings()
	settings.Sandbox.TmpSize = "invalid"
	model := &provider.Model{ID: "test"}
	active, err := runtime.BuildTransientAgent(registry, agentruntime.AgentBuildOptions{
		Mode: "agent", Settings: settings, Model: model, Provider: provider.NewMockProvider("test", []*provider.Model{model}, nil),
	})
	if err != nil {
		t.Fatal(err)
	}
	app.run.agent = active
	footer := stripANSI(app.renderBuiltinFooter())
	if !strings.Contains(footer, "AGENT") || !strings.Contains(footer, app.translator.Text(i18n.MsgSandboxUnavailable)) || strings.Contains(footer, "No sandbox") {
		t.Fatalf("footer lost active run policy: %q", footer)
	}
}

func newFooterSession(t *testing.T) *session.Manager {
	t.Helper()
	sess := session.New("/tmp/footer-project", filepath.Join(t.TempDir(), "sessions"))
	if err := sess.Init(); err != nil {
		t.Fatalf("init session: %v", err)
	}
	t.Cleanup(func() { _ = session.CloseDatabases() })
	return sess
}

func TestFooterSessionLabel(t *testing.T) {
	sess := newFooterSession(t)
	app := &App{session: sess}

	// An untitled session still has a stable, compact identity in the footer.
	id := []rune(sess.GetHeader().ID)
	if len(id) > footerSessionIDWidth {
		id = id[:footerSessionIDWidth]
	}
	if got, want := app.footerSessionLabel(), string(id); got != want {
		t.Fatalf("untitled session label = %q, want short ID %q", got, want)
	}

	if _, err := sess.AppendSessionTitle("  Release\nchecklist\x1b[31m  ", "manual"); err != nil {
		t.Fatalf("append session title: %v", err)
	}
	if got, want := app.footerSessionLabel(), "Release checklist [31m"; got != want {
		t.Fatalf("session label = %q, want %q", got, want)
	}

	longTitle := strings.Repeat("会话", 40)
	if _, err := sess.AppendSessionTitle(longTitle, "manual"); err != nil {
		t.Fatalf("append long session title: %v", err)
	}
	got := app.footerSessionLabel()
	if width := uniseg.StringWidth(got); width > maxFooterSessionWidth {
		t.Fatalf("long session label width = %d, want <= %d: %q", width, maxFooterSessionWidth, got)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("long session label = %q, want a truncation marker", got)
	}
}

func TestFooterIncludesSessionTitle(t *testing.T) {
	sess := newFooterSession(t)
	if _, err := sess.AppendSessionTitle("Footer session", "manual"); err != nil {
		t.Fatalf("append session title: %v", err)
	}
	app := App{
		session:    sess,
		width:      160,
		mode:       "yolo",
		model:      &provider.Model{Name: "test-model"},
		translator: i18n.New(i18n.LanguageEN),
	}

	footer := stripANSI(app.renderBuiltinFooter())
	segments := []string{"YOLO", "test-model", "/tmp/footer-project", "Footer session"}
	last := -1
	for _, segment := range segments {
		idx := strings.Index(footer, segment)
		if idx < 0 {
			t.Fatalf("footer = %q, want segment %q", footer, segment)
		}
		if idx <= last {
			t.Fatalf("footer segments out of order: %q", footer)
		}
		last = idx
	}
}

func TestFooterFirstRowUsesFullWidthRegardlessOfSecondRowStatus(t *testing.T) {
	sess := newFooterSession(t)
	const title = "生成的会话标题"
	if _, err := sess.AppendSessionTitle(title, "auto"); err != nil {
		t.Fatalf("append generated session title: %v", err)
	}
	app := App{
		session:     sess,
		width:       64,
		mode:        "yolo",
		model:       &provider.Model{Name: "test-model"},
		sandboxInfo: strings.Repeat("sandbox", 4),
		translator:  i18n.New(i18n.LanguageEN),
	}

	footer := stripANSI(app.renderBuiltinFooter())
	for _, segment := range []string{"YOLO", "test-model", "/tmp/footer-project", title} {
		if !strings.Contains(footer, segment) {
			t.Fatalf("footer = %q, want untruncated first-row segment %q", footer, segment)
		}
	}
}

func TestFooterTruncatesTitleBeforePath(t *testing.T) {
	sess := newFooterSession(t)
	const title = "生成的会话标题"
	if _, err := sess.AppendSessionTitle(title, "auto"); err != nil {
		t.Fatalf("append generated session title: %v", err)
	}
	app := App{
		session:    sess,
		width:      50,
		mode:       "yolo",
		model:      &provider.Model{Name: "test-model"},
		translator: i18n.New(i18n.LanguageEN),
	}

	footer := stripANSI(app.renderBuiltinFooter())
	if !strings.Contains(footer, "/tmp/footer-project") {
		t.Fatalf("footer = %q, want the complete path preserved before truncating the title", footer)
	}
	if strings.Contains(footer, title) {
		t.Fatalf("footer = %q, want the title truncated when the complete row does not fit", footer)
	}
	if !strings.Contains(footer, "生") {
		t.Fatalf("footer = %q, want a useful title prefix", footer)
	}
}

func TestFitFooterLeftSegmentsTruncatesTitleBeforePath(t *testing.T) {
	const title = "生成的会话标题"
	got := fitFooterLeftSegments(30, "🚀 YOLO", "model", "path", title)
	if len(got) != 4 {
		t.Fatalf("fitted segments = %#v, want mode, model, path, and title", got)
	}
	if got[0] != "🚀 YOLO" || got[1] != "model" || got[2] != "path" {
		t.Fatalf("fitted segments = %#v, want mode/model/path preserved", got)
	}
	if got[3] == title || !strings.HasPrefix(got[3], "生") {
		t.Fatalf("fitted title = %q, want a truncated useful prefix", got[3])
	}

	// Once there is no room for even a one-cell title, it is omitted before
	// the path starts losing cells.
	got = fitFooterLeftSegments(20, "🚀 YOLO", "model", "long/path", title)
	if len(got) != 3 || got[0] != "🚀 YOLO" || got[1] != "model" {
		t.Fatalf("fitted segments = %#v, want mode/model preserved without a title", got)
	}
	if got[2] == "long/path" {
		t.Fatalf("fitted path = %q, want path truncated only after the title is gone", got[2])
	}
}

func TestFooterLongSessionDoesNotOverflow(t *testing.T) {
	sess := newFooterSession(t)
	if _, err := sess.AppendSessionTitle(strings.Repeat("很长的会话标题", 20), "manual"); err != nil {
		t.Fatalf("append long session title: %v", err)
	}
	app := App{
		session:    sess,
		width:      40,
		mode:       "yolo",
		model:      &provider.Model{Name: "test-model"},
		translator: i18n.New(i18n.LanguageEN),
	}

	for i, line := range strings.Split(stripANSI(app.renderBuiltinFooter()), "\n") {
		if width := uniseg.StringWidth(line); width > app.width {
			t.Fatalf("footer line %d width = %d, want <= %d: %q", i, width, app.width, line)
		}
	}
}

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
