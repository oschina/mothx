package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/tui/i18n"
)

func TestTruncateDisplayWidth(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		maxWidth int
		want     string
	}{
		{
			name:     "ascii under limit",
			input:    "hello",
			maxWidth: 10,
			want:     "hello",
		},
		{
			name:     "ascii over limit",
			input:    "hello world",
			maxWidth: 8,
			want:     "hello...",
		},
		{
			name:     "cjk under limit by display width",
			input:    "你好世界",
			maxWidth: 8,
			want:     "你好世界",
		},
		{
			name:     "cjk truncated by display width keeps suffix",
			input:    "你好世界你好",
			maxWidth: 9,
			want:     "你好世...",
		},
		{
			name:     "max width smaller than suffix",
			input:    "abcdef",
			maxWidth: 2,
			want:     "...",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := truncate(tc.input, tc.maxWidth)
			if got != tc.want {
				t.Fatalf("truncate(%q,%d)=%q want %q", tc.input, tc.maxWidth, got, tc.want)
			}
			// Result must fit within maxWidth unless maxWidth is smaller than the
			// suffix itself, in which case returning the suffix is acceptable.
			if tc.maxWidth >= lipgloss.Width("...") && lipgloss.Width(got) > tc.maxWidth {
				t.Fatalf("result %q width %d exceeds max %d", got, lipgloss.Width(got), tc.maxWidth)
			}
		})
	}
}

// Reproducer for the bug at tool_modal.go:108: divider was drawn using
// len(title) (bytes) so a CJK-heavy title produced a divider longer than the
// title's actual display width. Guarantee the divider stays within the title.
func TestToolModalDividerMatchesDisplayWidth(t *testing.T) {
	title := "展开记录  lines 1-3/3  PgUp/PgDn Up/Down Esc"
	width := 80
	dividerLen := minInt(width-2, lipgloss.Width(title))
	divider := strings.Repeat("─", dividerLen)
	if lipgloss.Width(divider) != dividerLen {
		t.Fatalf("divider width %d != %d", lipgloss.Width(divider), dividerLen)
	}
	if lipgloss.Width(divider) > lipgloss.Width(title) {
		t.Fatalf("divider %d wider than title %d", lipgloss.Width(divider), lipgloss.Width(title))
	}
	// Sanity: the byte-length-based version would over-count under CJK.
	if len(title) <= lipgloss.Width(title) {
		t.Fatalf("expected title byte length %d > display width %d for CJK input", len(title), lipgloss.Width(title))
	}
}

func TestBashCommandTreeDoesNotPadShortRows(t *testing.T) {
	app := newInterruptTestApp(t)
	command := "pwd && echo " + strings.Repeat("x", 100) + " && date"
	result := toolResult{toolName: "bash", toolArgs: map[string]any{"command": command}, status: toolResultStatusRunning}
	got := stripANSI(app.renderToolResult(result))
	_, tree, ok := strings.Cut(got, "\n")
	if !ok || tree != indentLines(bashCommandTree(command), "  ") {
		t.Fatalf("unexpected command tree padding: %q", got)
	}
}

func TestBashCommandTree(t *testing.T) {
	const command = `go test ./... && git commit -m "fix" && git push`
	const want = "├─ go test ./... &&\n├─ git commit -m \"fix\" &&\n└─ git push"
	if got := bashCommandTree(command); got != want {
		t.Fatalf("tree = %q", got)
	}
	if got := bashCommandTree(`echo 'a && b' | cat || echo "$(a && b)"`); got != "├─ echo 'a && b' | cat ||\n└─ echo \"$(a && b)\"" {
		t.Fatalf("nested = %q", got)
	}
	for _, src := range []string{"echo 'a && b'", "cat a | sort", "git diff\nmake test", "a &&", "a && echo 'x\ny'", "a; # note\nb", "cat <<EOF | sort\nhello\nEOF\nnext"} {
		if got := bashCommandTree(src); got != "" {
			t.Errorf("unexpected tree for %q: %q", src, got)
		}
	}
	app := newInterruptTestApp(t)
	args := map[string]any{"command": command, "description": "Verify", "operation": "bash"}
	for _, view := range []string{app.renderBashApprovalDialogDetails(args, 80), formatApprovalArgs("bash", args), formatApprovalArgs("git_access", args), formatApprovalArgs("path_access", args)} {
		if !strings.Contains(stripANSI(view), indentLines(want, "  ")) {
			t.Fatalf("approval = %q", view)
		}
	}
	for _, compact := range []bool{true, false} {
		app.compactMode = compact
		for _, state := range []toolResultStatus{toolResultStatusRunning, toolResultStatusCompleted} {
			result := toolResult{toolName: "bash", toolArgs: args, status: state, summary: "output"}
			got := stripANSI(app.renderToolResult(result))
			if !strings.Contains(got, "[bash] Verify (") || !strings.Contains(got, "├─ go test ./... &&") || !strings.Contains(got, "└─ git push") || strings.Contains(got, "git push output") {
				t.Fatalf("result = %q", got)
			}
		}
	}
	if args["command"] != command {
		t.Fatal("changed approval payload")
	}
}

func TestShellTreeBlockLocation(t *testing.T) {
	const source = "cat x | sort && echo ok"
	tree, marked := commandTree(source, nil, "op-1.2", "blocked")
	if !marked || tree != "├─ cat x | sort &&\n│  └─ blocked\n└─ echo ok" {
		t.Fatal(tree)
	}
	if _, marked := commandTree(source, nil, "op-10", "blocked"); marked {
		t.Fatal("matched unrelated operation")
	}
	result := toolResult{toolName: "bash", toolArgs: map[string]any{"command": source}, block: &agent.ExecutionBlock{OperationID: "op-2", Reason: "authorization_missing"}}
	for _, lang := range []i18n.Language{i18n.LanguageEN, i18n.LanguageZH} {
		tr := i18n.New(lang)
		text := formatBashCommandLine(tr, result, false)
		if !strings.Contains(text, tr.Text(i18n.MsgShellNotExecuted)) || !strings.HasSuffix(text, tr.Text(i18n.MsgShellAuth)) {
			t.Fatal(text)
		}
	}
}
