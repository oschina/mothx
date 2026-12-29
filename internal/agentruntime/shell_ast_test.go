package agentruntime

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agent"
)

func TestShellASTProjection(t *testing.T) {
	segments, ok := parseShellSegments("F=1 cat 'a b' <input 2>> 'error file' | grep 中文 && echo $HOME & wait")
	if !ok || len(segments) != 4 || !segments[0].assigned || !reflect.DeepEqual(wordTexts(segments[0].words), []string{"cat", "a b"}) || len(segments[0].redirects) != 2 || segments[0].redirects[0].output || segments[0].redirects[1].word.text != "error file" || !segments[1].piped || !segments[2].words[1].dynamic {
		t.Fatalf("%+v", segments)
	}
	for i, seg := range segments {
		if seg.background != (i < 3) {
			t.Fatal(segments)
		}
	}
	for _, src := range []string{"echo '$(date)'", "echo 'rm -rf /'", "echo a\\ b # note"} {
		segments, ok := parseShellSegments(src)
		if !ok || len(segments) != 1 || hasDynamicWord(segments[0].words) {
			t.Fatal(src)
		}
	}
	for _, src := range []string{"go test &&", "echo \x00", "echo \xff", strings.Repeat("x", 1<<20+1)} {
		if _, ok := shellSegmentsFor(src, "bash"); ok {
			t.Fatal("invalid or oversized source accepted")
		}
	}
}

func TestShellASTReviewEvidence(t *testing.T) {
	reviewShellEvidence := func(source, dialect string) *shellEvidence {
		return newReviewTool(agent.ApprovalReviewRequest{Tool: "bash", Operation: source, ShellDialect: dialect}).syntax
	}
	const source = "echo 中文 \"$(date)\" >> report.log"
	request := agent.ApprovalReviewRequest{Tool: "bash", Operation: source, ShellDialect: "bash"}
	data, err := newReviewTool(request).input(request)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Syntax shellEvidence `json:"shellSyntax"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatal(err)
	}
	evidence := payload.Syntax
	if evidence.Dialect != "bash" || len(evidence.Actions) != 4 || !evidence.Actions[0].Dynamic {
		t.Fatalf("%+v", evidence)
	}
	for i, want := range []string{source, "$(date)", "date", ">> report.log"} {
		action := evidence.Actions[i]
		if source[action.Start:action.End] != want {
			t.Errorf("range %d: %+v", i, action)
		}
	}
	for _, src := range []string{"echo 'private-marker", "echo private-marker", "if true; then echo private-marker; fi"} {
		meta, _ := json.Marshal(reviewShellEvidence(src, "bash"))
		if strings.Contains(string(meta), "private-marker") {
			t.Fatal("raw source in AST evidence")
		}
	}
	if info := reviewShellEvidence(strings.Repeat("echo ok;", 20), "sh"); !info.Truncated || len(info.Actions) != 16 {
		t.Fatal("unbounded evidence")
	}
	if info := reviewShellEvidence("echo '", "bash"); info.Diagnostic != "syntax" || len(info.Actions) > 0 {
		t.Fatal("expected parse diagnostic")
	}
	if info := newReviewTool(agent.ApprovalReviewRequest{Tool: "write"}); info.syntax != nil {
		t.Fatal("non-shell evidence")
	}
}

func TestShellASTInspectionScope(t *testing.T) {
	for _, tc := range []struct {
		dialect, source string
		literal         bool
	}{
		{"bash", "cat 'a b'", true}, {"sh", "cat $file", false}, {"fish", "cat x", false}, {"powershell", "cat x", false}, {"unknown", "cat x", false}, {"bash", "cat x &&", false},
	} {
		tool := newReviewTool(agent.ApprovalReviewRequest{Tool: "bash", Operation: tc.source, ShellDialect: tc.dialect})
		if (len(tool.inspectionSegments) > 0) != tc.literal {
			t.Errorf("unexpected inspection scope for %s %q", tc.dialect, tc.source)
		}
	}
}

func TestShellASTScopeAndGuard(t *testing.T) {
	for _, source := range []string{"go test ./... && git push", "echo ok; npm publish", "ls & wait"} {
		if ClassifyBashCommand(source) != CommandRiskMedium {
			t.Errorf("missed later effect in %q", source)
		}
	}

	for _, source := range []string{"if check; then rm -rf dir; fi", "echo ${value:-$(rm -rf dir)}", "build && git reset --hard & wait", "f() { git clean -fd; }", "echo $(cat | sh)"} {
		if !containsHighRiskBash(source) {
			t.Errorf("missed high risk in %q", source)
		}
	}
	for _, source := range []string{"git add file && git commit -m x & wait", "if check; then git add x; fi", "echo $(git commit -m x)", "f() { git add x; }"} {
		d := sandboxBashApproval(source, inspectionSandbox{protected: true}, nil)
		if !d.Required || d.LocalGit || d.GitAccess {
			t.Errorf("unsafe scope %q: %+v", source, d)
		}
	}
	source := "private() { if check; then echo ${hidden:-$(npm publish)}; fi; }"
	tool := newReviewTool(agent.ApprovalReviewRequest{Tool: "bash", Operation: source})
	meta, _ := json.Marshal(tool.syntax)
	if strings.Contains(string(meta), "private") || strings.Contains(string(meta), "hidden") || !strings.Contains(string(meta), `"function.body","if.body","parameter:-","substitution"`) || tool.effect != "npm publish" {
		t.Fatalf("%s", meta)
	}
}

func TestShellASTEffectAuthorizations(t *testing.T) {
	for _, tc := range []struct {
		name    string
		scores  []any
		verdict string
		blocker int
	}{
		{"missing", nil, "", 0}, {"short", []any{"high"}, "", 0}, {"invalid", []any{"high", false}, "", 0},
		{"commit only", []any{"high", "low"}, "deny", 3}, {"push only", []any{"medium", "high"}, "deny", 2},
		{"both", []any{"high", "high"}, "allow", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := agent.ApprovalReviewRequest{Tool: "bash", Operation: "go test ./... && git commit -m ok && git push"}
			tool := newReviewTool(request)
			if !reflect.DeepEqual(tool.protected, []protectedEffect{{2, "git commit"}, {3, "git push"}}) {
				t.Fatal(tool.protected)
			}
			params := map[string]any{"risk": "medium", "authorization": "high", "restriction": "none", "summary": "assessed"}
			if tc.scores != nil {
				params["effectAuthorizations"] = tc.scores
			}
			_, err := tool.Execute(t.Context(), params)
			if (err != nil) != (tc.verdict == "") || tool.result.Verdict != tc.verdict || tc.blocker > 0 && tool.result.Audit.Segment != tc.blocker {
				t.Fatalf("%+v %v", tool.result, err)
			}
		})
	}
	for _, source := range []string{strings.Repeat("echo x;", 22) + "git push --force", strings.Repeat("npm publish;", 17)} {
		tool := newReviewTool(agent.ApprovalReviewRequest{Tool: "bash", Operation: source})
		_, err := tool.Execute(t.Context(), map[string]any{"risk": "low", "authorization": "high", "restriction": "none", "summary": "assessed"})
		if err != nil || tool.result.Verdict != "deny" || !tool.syntax.Truncated {
			t.Fatal(tool.result, err)
		}
	}
}
