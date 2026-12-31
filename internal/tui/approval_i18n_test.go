package tui

import (
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/tui/i18n"
)

func TestApprovalReviewStatusTextLocalizesDecisionAndReason(t *testing.T) {
	cases := []struct {
		code     string
		approved bool
		en       string
		zh       string
	}{
		{"within_intent", true, "AI approved: the action matches your request", "AI 已通过：操作符合你的请求"},
		{"outside_intent", false, "AI denied: the action goes beyond your request", "AI 已拒绝：操作超出你的请求"},
		{"unsafe_effect", false, "AI denied: the action may cause harm", "AI 已拒绝：操作可能造成损害"},
		{"unclear_scope", false, "AI denied: the scope is unclear", "AI 已拒绝：操作范围不明确"},
		{"insufficient_context", false, "AI denied: not enough information to confirm approval", "AI 已拒绝：信息不足，无法确认授权"},
		{"review_failed", false, "AI review failed. Action skipped. Press F2 during the next review to take over.", "AI 代审未能完成，本次操作未执行。下次可按 F2 接管审批"},
		{"review_timeout", false, "AI review timed out. Action skipped.", "AI 代审超时，本次操作未执行"},
		{"review_unavailable", false, "AI review unavailable. Action skipped.", "AI 代审不可用，本次操作未执行"},
		{"manual_takeover", false, "handed over to manual review", "已转为人工接管"},
		{"raw_command rm -rf /", false, "AI denied: reason unavailable", "AI 已拒绝：原因不可用"},
	}
	en := i18n.New(i18n.LanguageEN)
	zh := i18n.New(i18n.LanguageZH)
	for _, tc := range cases {
		if got := approvalReviewStatusText(en, tc.approved, tc.code); got != tc.en {
			t.Errorf("English %s = %q, want %q", tc.code, got, tc.en)
		}
		if got := approvalReviewStatusText(zh, tc.approved, tc.code); got != tc.zh {
			t.Errorf("Chinese %s = %q, want %q", tc.code, got, tc.zh)
		}
		for _, got := range []string{approvalReviewStatusText(en, tc.approved, tc.code), approvalReviewStatusText(zh, tc.approved, tc.code)} {
			if strings.Contains(got, tc.code) {
				t.Fatalf("review status echoed the raw reason code: %q", got)
			}
		}
	}
}

func TestReadinessApprovalProjection(test *testing.T) {
	for _, sample := range []struct {
		translator i18n.Translator
		want       string
	}{{i18n.New(i18n.LanguageEN), "status only"}, {i18n.New(i18n.LanguageZH), "仅检查一次"}} {
		app := &App{translator: sample.translator}
		app.currentApproval = pendingApproval{toolName: "service_readiness", args: map[string]any{"target": "builder", "service": "docker", "policyDigest": "private"}}
		details := app.renderApprovalDialogDetails(80)
		if len(app.approvalOptions()) != 2 || !strings.Contains(details, sample.want) || !strings.Contains(details, "builder") || !strings.Contains(details, "docker") || strings.Contains(details, "private") {
			test.Fatalf("unexpected approval: %q", details)
		}
	}
}

func TestJobInputApprovalProjection(t *testing.T) {
	app := &App{translator: i18n.New(i18n.LanguageZH)}
	app.currentApproval = pendingApproval{toolName: "bash", args: map[string]any{"command": "pwd", "sshTarget": "build@lab", "sshScope": "SSH build@lab | /srv/app"}}
	if len(app.approvalOptions()) != 2 || !strings.Contains(app.renderApprovalDialogDetails(80), "SSH build@lab | /srv/app") {
		t.Fatal("SSH approval must show the target and be one-time only")
	}
	app.currentApproval = pendingApproval{toolName: "bash", args: map[string]any{"command": "cat", "stdin": true}}
	if len(app.approvalOptions()) != 2 || !strings.Contains(app.renderApprovalDialogDetails(80), "stdin: true") {
		t.Fatal("input pipe must be visible and one-time only")
	}
	app.currentApproval = pendingApproval{toolName: "bash", args: map[string]any{"command": "cat", "stdin": true, "pty": true}}
	if len(app.approvalOptions()) != 2 || !strings.Contains(app.renderApprovalDialogDetails(80), "PTY") {
		t.Fatal("PTY must be visible and one-time only")
	}
	app.currentApproval = pendingApproval{toolName: "write_stdin", args: map[string]any{"command": "cat", "inputIndex": 1, "text": "hello\n", "eof": true}}
	details := app.renderApprovalDialogDetails(80)
	if len(app.approvalOptions()) != 2 || !strings.Contains(details, `"hello\n"`) || !strings.Contains(details, "eof: true") {
		t.Fatalf("literal input and EOF not visible: %q", details)
	}
}

func TestApprovalArgumentLabelsFollowTranslator(t *testing.T) {
	args := map[string]any{
		"command": "go test ./internal/tui/...",
		"timeout": 120,
		"async":   true,
	}
	english := formatApprovalArgsWithTranslator(i18n.New(i18n.LanguageEN), "bash", args)
	chinese := formatApprovalArgsWithTranslator(i18n.New(i18n.LanguageZH), "bash", args)
	if !strings.Contains(english, "command:") || !strings.Contains(english, "timeout: 120") || !strings.Contains(english, "async: true") {
		t.Fatalf("English approval details missing labels: %q", english)
	}
	if !strings.Contains(chinese, "命令：") || !strings.Contains(chinese, "超时：120") || !strings.Contains(chinese, "异步：true") {
		t.Fatalf("Chinese approval details missing translated labels: %q", chinese)
	}
	for _, raw := range []string{english, chinese} {
		if !strings.Contains(raw, "go test ./internal/tui/...") {
			t.Fatalf("approval command was not preserved: %q", raw)
		}
	}
}

func TestEditApprovalArgumentLabelsFollowTranslator(t *testing.T) {
	args := map[string]any{
		"path": "main.go",
		"edits": []any{
			map[string]any{"oldText": "package old", "newText": "package new"},
		},
	}
	english := formatEditApprovalArgsWithTranslator(i18n.New(i18n.LanguageEN), args)
	chinese := formatEditApprovalArgsWithTranslator(i18n.New(i18n.LanguageZH), args)
	if !strings.HasPrefix(english, "path: main.go\n") || !strings.Contains(english, "--- main.go") {
		t.Fatalf("English edit details = %q", english)
	}
	if !strings.HasPrefix(chinese, "路径：main.go\n") || !strings.Contains(chinese, "--- main.go") {
		t.Fatalf("Chinese edit details = %q", chinese)
	}
}
