package agentruntime

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/provider"
)

func TestShellASTProjection(t *testing.T) {
	segments := analyzeShell("F=1 cat 'a b' <input 2>> 'error file' | grep 中文 && echo $HOME & wait", "bash").segments
	if len(segments) != 4 || !segments[0].assigned || !reflect.DeepEqual(wordTexts(segments[0].words), []string{"cat", "a b"}) || len(segments[0].redirects) != 2 || segments[0].redirects[0].output || segments[0].redirects[1].word.text != "error file" || !segments[1].piped || !segments[2].words[1].dynamic {
		t.Fatalf("%+v", segments)
	}
	for i, seg := range segments {
		if seg.background != (i < 3) {
			t.Fatal(segments)
		}
	}
	for _, src := range []string{"echo '$(date)'", "echo 'rm -rf /'", "echo a\\ b # note"} {
		segments := analyzeShell(src, "bash").segments
		if len(segments) != 1 || hasDynamicWord(segments[0].words) {
			t.Fatal(src)
		}
	}
	for _, src := range []string{"go test &&", "echo \x00", "echo \xff", strings.Repeat("x", 1<<20+1)} {
		if analyzeShell(src, "bash").parseBlock() == nil {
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
			if !reflect.DeepEqual(tool.protected, []protectedEffect{{"effect-op-2", "op-2", 2, "git commit"}, {"effect-op-3", "op-3", 3, "git push"}}) {
				t.Fatal(tool.protected)
			}
			params := map[string]any{"risk": "medium", "authorization": "high", "restriction": "none", "summary": "assessed"}
			if tc.scores != nil {
				values := []any{}
				for i := len(tc.scores) - 1; i >= 0; i-- {
					values = append(values, map[string]any{"id": tool.protected[i].ID, "authorization": tc.scores[i]})
				}
				params["effects"] = values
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

func TestShellASTFailureAndScope(t *testing.T) {
	const source = "go test &&"
	a := analyzeShell(source, "bash")
	d := a.Approval(inspectionSandbox{protected: true}, nil)
	if a.risk != CommandRiskUnknown || d.ExecutionBlock == nil || d.ExecutionBlock.Reason != "syntax_error" || d.ExecutionBlock.Executed || d.BlockReason == "" {
		t.Fatal(d)
	}
	for _, sourceType := range []RuntimeSource{SourceCLI, SourceCron, SourceWeChat, SourceFeishu, SourceUnknown} {
		p := ExecutionPolicy{Source: sourceType}
		decision := p.EvaluateToolCall("bash", map[string]any{"command": source})
		if !decision.Block || decision.ExecutionBlock == nil || *decision.ExecutionBlock != *d.ExecutionBlock {
			t.Fatal(sourceType, decision)
		}
	}
	for _, dialect := range []string{"fish", "powershell", "ksh", "unsupported"} {
		a := analyzeShell("echo $value", dialect)
		if a.risk != CommandRiskUnknown || !shellGuard(a).Block || !a.Approval(nil, nil).Required {
			t.Fatal(dialect)
		}
	}
}

func TestShellDialectRoutineApproval(t *testing.T) {
	backend := inspectionSandbox{protected: true}
	for _, dialect := range []string{"bash", "sh", "ash", "zsh", "fish", "powershell", "ksh"} {
		for _, src := range []string{"echo ok", "pwd", "ls", "git status", "go test ./..."} {
			a := analyzeShell(src, dialect)
			if d := a.Approval(backend, nil); d.Required || !d.Decided || shellGuard(a).Block {
				t.Errorf("%s %q: risk=%s decision=%+v", dialect, src, a.risk, d)
			}
		}
		for _, src := range []string{"git push", "npm publish", "go test -exec wrapper ./...", "echo ok > $OUT"} {
			if d := analyzeShell(src, dialect).Approval(backend, nil); !d.Required {
				t.Errorf("%s %q skipped review", dialect, src)
			}
		}
		if !analyzeShell("go test ./...", dialect).Approval(backend, []string{"go "}).Required {
			t.Errorf("%s ignored blacklist", dialect)
		}
	}
	if !analyzeShell("echo ok", "unsupported").Approval(backend, nil).Required {
		t.Fatal("unknown interpreter skipped review")
	}
}

// Track routine calls that still need review separately from deliberately
// protected actions. Remove a dialect from a row as its support improves.
func TestShellDialectWorkflowMatrix(t *testing.T) {
	backend := inspectionSandbox{protected: true}
	workflows := []struct {
		command, powerShell, pending string
	}{
		{"cat README.md", "Get-Content README.md", ""},
		{"git status && git diff", "", ""},
		{"go build ./...", "", ""},
		{"go test ./... -run 'TestExample'", "", ""},
		{"cat 'project notes.txt'", "Get-Content -LiteralPath 'project notes.txt'", ""},
		{"cat '中文文档.md'", "Get-Content '中文文档.md'", ""},
		{"cat README.md | grep install", "Get-Content README.md | Select-String install", "fish ksh powershell"},
		{"go test ./... > test.log", "", "fish ksh powershell"},
		{"cd src && ls", "Set-Location src && Get-ChildItem", "fish ksh powershell"},
	}
	for _, dialect := range []string{"bash", "sh", "ash", "zsh", "fish", "ksh", "powershell"} {
		t.Run(dialect, func(t *testing.T) {
			var reviews, blocks int
			for _, row := range workflows {
				command := row.command
				if dialect == "powershell" && row.powerShell != "" {
					command = row.powerShell
				}
				analysis := analyzeShell(command, dialect)
				decision := analysis.Approval(backend, nil)
				pending := slices.Contains(strings.Fields(row.pending), dialect)
				if !decision.Decided || decision.BlockReason != "" || decision.GitAccess || decision.Required != pending {
					t.Errorf("%q: unexpected approval %+v, want review=%t", command, decision, pending)
				}
				if decision.Required {
					reviews++
				}
				call := agent.BeforeToolCallContext{Shell: analysis, ToolCall: provider.ToolCallBlock{Name: "bash"}, Args: map[string]any{"command": command}}
				for _, source := range []RuntimeSource{SourceCLI, SourceCron, SourceWeChat, SourceFeishu, SourceUnknown} {
					guard := beforeToolCallForPolicy(ExecutionPolicy{Source: source}, nil)
					result := guard(call)
					blocked := result != nil && result.Block
					if source == SourceCLI && blocked {
						blocks++
					}
					if blocked != pending || blocked && (result.ExecutionBlock == nil || result.ExecutionBlock.Executed || result.ExecutionBlock.Reason != "unsupported_syntax") {
						t.Errorf("%s %q: guard=%+v, want unsupported syntax=%t", source, command, result, pending)
					}
				}
			}
			t.Logf("routine=%d review=%d CLI blocked=%d", len(workflows), reviews, blocks)
		})
	}
}

func TestShellASTReviewCoordinates(t *testing.T) {
	const source = "cat file | sort > report && npm publish"
	a := analyzeShell(source, "bash")
	view := a.Display()
	if len(view.Rows) != 2 || view.Rows[1].ID != "op-2" {
		t.Fatal(view)
	}
	var write bool
	for _, impact := range a.evidence.Impacts {
		if impact.Kind == "filesystem.write" {
			write = source[impact.Start:impact.End] == "report" && strings.HasPrefix(impact.OperationID, "op-1.")
		}
	}
	if !write {
		t.Fatal(a.evidence.Impacts)
	}
	tool := newReviewTool(agent.ApprovalReviewRequest{Tool: "bash", Operation: source, Shell: a})
	_, err := tool.Execute(t.Context(), map[string]any{"risk": "medium", "authorization": "low", "restriction": "none", "summary": "unrequested"})
	if err != nil || tool.result.Verdict != "deny" || tool.result.Audit.OperationID != view.Rows[1].ID || tool.result.Audit.EffectID != "effect-op-2" {
		t.Fatal(tool.result, err)
	}
}

func TestShellASTRejectsMismatchedIDs(t *testing.T) {
	for _, id := range []string{"effect-op-1", "effect-op-3", ""} {
		tool := newReviewTool(agent.ApprovalReviewRequest{Tool: "bash", Operation: "git commit -m fix && git push"})
		_, err := tool.Execute(t.Context(), map[string]any{"risk": "medium", "authorization": "high", "restriction": "none", "summary": "assessed", "effects": []any{
			map[string]any{"id": "effect-op-1", "authorization": "high"}, map[string]any{"id": id, "authorization": "high"},
		}})
		if err == nil || tool.result.Verdict != "" {
			t.Fatal(id, tool.result)
		}
	}
}

func TestPowerShellApproval(t *testing.T) {
	backend := inspectionSandbox{protected: true}
	for _, src := range []string{"Get-Location", "Get-ChildItem -Force", "GIT status", `Get-Content -LiteralPath '.\read me.txt'`, "TEST-PATH README.md", "Write-Output 'hello'"} {
		a := analyzeShell(src, "powershell")
		if a.Approval(backend, nil).Required || shellGuard(a).Block {
			t.Errorf("routine command reviewed: %q", src)
		}
	}
	for _, src := range []string{"& $cmd @args", ". ./setup.ps1", "& 'git' push", "Get-Content $path", "Get-Content Env:PATH", "Get-ChildItem | Remove-Item", "Invoke-Expression 'echo ok'", "go --% test", "Set-Content file x", "Remove-Item file"} {
		a := analyzeShell(src, "powershell")
		if !a.Approval(backend, nil).Required || !shellGuard(a).Block {
			t.Errorf("expected review: %q", src)
		}
	}
	if !analyzeShell("GET-CHILDITEM -Force", "powershell").Approval(backend, []string{"Get-ChildItem "}).Required {
		t.Error("case-insensitive blacklist")
	}
	if a := analyzeShell("& 'git' push", "powershell"); len(a.segments) != 1 || a.segments[0].effect != "git push" {
		t.Fatal(a)
	}
}
