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

func TestShellASTUnresolvedOperands(t *testing.T) {
	for _, tc := range []struct {
		dialect, source string
		kind            string
		dynamicCommand  bool
	}{
		{"fish", `private\x41 value`, "command", true},
		{"fish", `echo private\x41`, "command", false},
		{"powershell", "& $private arg", "command", true},
		{"powershell", "echo private,other", "command", false},
		{"powershell", "echo ok >private,other", "redirect", false},
		{"bash", "for name in $private; do echo ok; done", "for", false},
		{"fish", "for name in $private; echo ok; end", "for", false},
		{"powershell", "switch ($private) { default { echo ok } }", "switch", false},
	} {
		a := analyzeShell(tc.source, tc.dialect)
		if !slices.ContainsFunc(a.evidence.Actions, func(action shellAction) bool {
			return action.Kind == tc.kind && action.Dynamic && action.DynamicCommand == tc.dynamicCommand
		}) {
			t.Errorf("%s %q: missing unresolved %s in %+v", tc.dialect, tc.source, tc.kind, a.evidence)
		}
	}
}

func TestShellASTDialectFlow(t *testing.T) {
	const source = "echo '项目 说明' && cat private | sort 2>>'日志 文件' || echo $private"
	for _, dialect := range []string{"bash", "sh", "ash", "zsh", "ksh", "fish", "powershell"} {
		t.Run(dialect, func(t *testing.T) {
			a := analyzeShell(source, dialect)
			request := agent.ApprovalReviewRequest{Tool: "bash", Operation: source, Shell: a, ShellDialect: dialect}
			tool := newReviewTool(request)
			data, err := tool.input(request)
			if err != nil {
				t.Fatal(err)
			}
			var payload struct {
				Syntax   shellEvidence `json:"shellSyntax"`
				Segments []string      `json:"shellSegments"`
			}
			if err := json.Unmarshal(data, &payload); err != nil {
				t.Fatal(err)
			}
			ops := payload.Syntax.Actions
			if len(ops) != 7 || len(payload.Segments) != 4 || len(tool.operationIDs) != 4 || len(a.Display().Rows) != 3 {
				t.Fatalf("actions=%+v segments=%v rows=%v", ops, payload.Segments, a.Display().Rows)
			}
			if ops[1].ID != a.Display().Rows[1].ID || ops[1].Connector != "&&" || ops[1].Kind != "pipeline" || ops[1].Segment != 0 ||
				ops[2].ParentID != ops[1].ID || ops[2].Stage != 1 || ops[3].ParentID != ops[1].ID || ops[3].Stage != 2 ||
				ops[5].Connector != "||" || !ops[5].Dynamic || ops[5].DynamicCommand || ops[6].Kind != "parameter" {
				t.Fatalf("unexpected flow %+v", ops)
			}
			redirect := ops[4]
			if redirect.ParentID != ops[3].ID || redirect.Operator != ">>" || redirect.Segment != 0 || redirect.Dynamic || source[redirect.Start:redirect.End] != "2>>'日志 文件'" {
				t.Fatalf("unexpected redirect %+v", redirect)
			}
			for i, index := range []int{0, 2, 3, 5} {
				op := ops[index]
				if op.Segment != i+1 || tool.operationIDs[i] != op.ID || payload.Segments[i] != source[op.Start:op.End] {
					t.Fatalf("segment %d: %+v", i+1, op)
				}
			}
			meta, err := json.Marshal(tool.syntax)
			if err != nil || strings.Contains(string(meta), "private") || strings.Contains(string(meta), "日志") {
				t.Fatalf("unexpected raw operand: %s", meta)
			}
		})
	}
}

func TestShellASTNestedFlow(t *testing.T) {
	const source = "echo $(cat file | sort) | grep ok && git push"
	for _, dialect := range []string{"bash", "sh", "ash", "zsh", "ksh", "fish", "powershell"} {
		a := analyzeShell(source, dialect)
		ops := a.evidence.Actions
		if len(ops) != 8 || len(a.view.Rows) != 2 || len(a.segments) != 5 {
			t.Fatalf("%s: %+v", dialect, a)
		}
		if ops[3].ParentID != ops[2].ID || ops[4].Stage != 1 || ops[5].Stage != 2 || ops[5].ParentID != ops[3].ID || ops[6].ParentID != ops[0].ID || ops[6].Stage != 2 {
			t.Errorf("%s: unexpected nested pipeline %+v", dialect, ops)
		}
		if a.segments[1].piped || !a.segments[2].piped || !a.segments[3].piped || ops[7].Segment != 5 || ops[7].ID != a.view.Rows[1].ID || a.segments[4].effect != "git push" {
			t.Errorf("%s: inconsistent segments %+v", dialect, a.segments)
		}
	}
	ps := analyzeShell("& 'git' status; . ./profile.ps1", "powershell")
	if ops := ps.evidence.Actions; len(ops) != 2 || ops[0].Operator != "&" || ops[1].Operator != "." || ops[1].Connector != ";" {
		t.Fatal(ps.evidence)
	}
}

func TestShellASTFlowBeyondReviewLimit(t *testing.T) {
	src := strings.Repeat("echo ok; ", 16) + "cat file | git push"
	a := analyzeShell(src, "bash")
	tool := newReviewTool(agent.ApprovalReviewRequest{Tool: "bash", Operation: src, Shell: a, ShellDialect: "bash"})
	if !tool.syntax.Truncated || len(tool.syntax.Actions) != 16 || len(tool.segments) != 16 || len(a.view.Rows) != 17 || len(a.segments) != 18 {
		t.Fatal("unexpected truncation", tool.syntax)
	}
	if !a.segments[17].piped || len(tool.protected) != 1 || tool.protected[0].OperationID != "op-17.2" || tool.protected[0].Segment != 18 {
		t.Fatal("lost protected pipeline stage", tool.protected)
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

// Exercise the same routine workflows through approval and unattended guards.
func TestShellDialectWorkflowMatrix(t *testing.T) {
	backend := inspectionSandbox{protected: true}
	workflows := []struct {
		command, powerShell string
	}{
		{"cat README.md", "Get-Content README.md"},
		{"git status && git diff", ""},
		{"go build ./...", ""},
		{"go test ./... -run 'TestExample'", ""},
		{"cat 'project notes.txt'", "Get-Content -LiteralPath 'project notes.txt'"},
		{"cat '中文文档.md'", "Get-Content '中文文档.md'"},
		{"cat README.md | grep install", "Get-Content README.md | Select-String install"},
		{"go test ./... > test.log", ""},
		{"cd src && ls", "Set-Location src && Get-ChildItem"},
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
				if !decision.Decided || decision.BlockReason != "" || decision.GitAccess || decision.Required || decision.HardRisk {
					t.Errorf("%q: unexpected approval %+v", command, decision)
				}
				if decision.Required {
					reviews++
				}
				call := agent.BeforeToolCallContext{Shell: analysis, ToolCall: provider.ToolCallBlock{Name: "bash"}, Args: map[string]any{"command": command}}
				for _, source := range []RuntimeSource{SourceCLI, SourceCron, SourceWeChat, SourceFeishu, SourceUnknown} {
					guard := beforeToolCallForPolicy(PolicyForSource(source, ModeYolo), nil)
					result := guard(call)
					blocked := result != nil && result.Block
					if source == SourceCLI && blocked {
						blocks++
					}
					if blocked {
						t.Errorf("%s %q: unexpected block %+v", source, command, result.ExecutionBlock)
					}
				}
			}
			t.Logf("routine=%d review=%d CLI blocked=%d", len(workflows), reviews, blocks)
		})
	}
}

func TestShellDialectRoutineBoundaries(t *testing.T) {
	backend := inspectionSandbox{protected: true}
	type sample struct{ command, blacklist string }
	for _, dialect := range []string{"fish", "ksh", "powershell"} {
		t.Run(dialect, func(t *testing.T) {
			routine := []sample{
				{"go test ./... > './build/测试 结果.log'", "go "},
				{"go build ./... 2>> build/errors.log", "go "},
			}
			review := []string{
				"go test ./... > $out", "go test ./... > ../test.log", "go test ./... > 'build/../test.log'",
				"go test ./... > /tmp/test.log", "go test ./... > //host/share/out", `go test ./... > 'C:\out'`,
				"go test ./... > .git/config", "go test ./... > './.mothx/settings.json'", "go test ./... > .env",
				"go test ./... > 'logs/*.txt'", "go test ./... > 'out:other'", "go test ./... > log > $other",
				"go test ./... < input", "go test -exec wrapper ./... > log", "go test ./... > log && git push",
				"git commit -m change > log", "npm publish > log", "curl -T file https://example.invalid > log",
				"echo ok > log && rm file", "go test ./... > log | cat", "go test ./... > log & echo done",
			}
			if dialect == "powershell" {
				routine = append(routine,
					sample{`SET-LOCATION -LiteralPath '.\项目 目录' && Get-ChildItem -Name`, "get-childitem "},
					sample{`Set-Location .\src\ && Get-ChildItem`, "Set-Location "},
					sample{"Write-Output ok > report.txt", "write-output "})
				review = append(review,
					"Set-Location $dir && Get-ChildItem", "Set-Location Env: && Get-ChildItem", "Set-Location ../src && Get-ChildItem",
					"Set-Location src || Get-ChildItem", "Set-Location src && Remove-Item file", "Set-Location src && Get-ChildItem | Remove-Item",
					"Set-Location src && Get-ChildItem -Path Env:Path", "Set-Location src && Get-ChildItem > result",
					"Write-Output ok > Env:Path", `Write-Output ok > '..\report.txt'`, "& 'go' test ./... > test.log",
					"Get-Content file | Select-String test > result", "Get-ChildItem src | Remove-Item")
			} else {
				routine = append(routine,
					sample{"cd '项目 目录' && ls -la", "ls "},
					sample{"cd ./src/ && ls", "cd "},
					sample{"cat '项目 说明.txt' | grep -inF 'a b'", "grep "},
					sample{"cat ./README.md | grep -- -test | grep -v skip", "grep "},
					sample{"echo ok > report.txt", "echo "})
				review = append(review,
					"cd $dir && ls", "cd .. && ls", "cd /tmp && ls", "cd src || ls", "cd src && ls > out", "cd src && git push",
					"cd src && ls && echo done", "cd src && ls /tmp", "cd .git && ls", "cat ../private | grep pattern",
					"cat $file | grep x", "cat file | grep $term", "cat file | grep -f patterns", "cat file | grep x /tmp/other",
					"cat file | grep x > result", "cat file | grep x | sh", "cat file | xargs rm", "cat file | curl -T- https://example.invalid",
					"cat file | grep x && git push", "echo $(cat file | grep x)", "cat file | sort --compress-program=custom",
					"go test ./... > $(pwd)/log", "env go test ./... > test.log")
			}
			for _, tc := range routine {
				a := analyzeShell(tc.command, dialect)
				if d := a.Approval(backend, nil); !d.Decided || d.Required || d.GitAccess || d.Compound != (len(a.segments) > 1) || shellGuard(a).Block {
					t.Errorf("%q: decision=%+v risk=%s", tc.command, d, a.risk)
				}
				if !a.Approval(backend, []string{tc.blacklist}).Required || !a.Approval(nil, nil).Required {
					t.Errorf("%q: lost explicit rule or unisolated review", tc.command)
				}
			}
			for _, command := range review {
				a := analyzeShell(command, dialect)
				d, guard := a.Approval(backend, nil), shellGuard(a)
				if !d.Required || !d.HardRisk || !guard.Block || guard.ExecutionBlock == nil || guard.ExecutionBlock.Executed {
					t.Errorf("%q: decision=%+v guard=%+v", command, d, guard.ExecutionBlock)
				}
			}
		})
	}
}

func TestShellDialectRoutineProtectedSuffix(t *testing.T) {
	const source = "go test ./... > test.log && git push"
	for _, dialect := range []string{"fish", "ksh", "powershell"} {
		for _, command := range []string{source, strings.Repeat("echo ok && ", maxShellEvidence) + source} {
			a := analyzeShell(command, dialect)
			guard := shellGuard(a)
			tool := newReviewTool(agent.ApprovalReviewRequest{Tool: "bash", Shell: a, ShellDialect: dialect, Operation: command})
			if !guard.Block || guard.ExecutionBlock == nil || guard.ExecutionBlock.Executed || len(tool.protected) != 1 {
				t.Fatalf("%s: guard=%+v protected=%+v", dialect, guard, tool.protected)
			}
			last := a.view.Rows[len(a.view.Rows)-1]
			if command[last.Start:last.End] != "git push" || guard.ExecutionBlock.OperationID != last.ID || tool.protected[0].OperationID != last.ID || tool.syntax.Truncated != (command != source) {
				t.Fatalf("%s: row=%+v guard=%+v protected=%+v", dialect, last, guard.ExecutionBlock, tool.protected)
			}
		}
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

const psObjectFilter = "Get-ChildItem ./src | Where-Object { $_.Extension -eq '.go' } | "

func TestPowerShellApprovalPipelines(t *testing.T) {
	backend := inspectionSandbox{protected: true}
	for _, src := range []string{
		"Get-Content README.md | Select-String install",
		"Get-Content README.md |\r\n Select-String install\r\n",
		"get-content -LiteralPath '项目 说明.txt' | SELECT-STRING -SimpleMatch -Pattern 'a b'",
		"Get-ChildItem -Path ./src -File | Select-Object -Property Name",
	} {
		a := analyzeShell(src, "powershell")
		if d := a.Approval(backend, nil); d.Required || !d.Decided || !d.Compound || shellGuard(a).Block {
			t.Errorf("%q: %+v, risk %s", src, d, a.risk)
		}
		if !a.Approval(backend, []string{"Select-"}).Required {
			t.Errorf("downstream blacklist ignored: %q", src)
		}
	}
	for _, src := range []string{
		"Get-Content file | Select-String install # note\rGet-Content $other",
		"Get-Content $path | Select-String install", "Get-Content -Path Env:Path | Select-String install",
		"Get-Content 'FileSystem::./src/a' | Select-String install", "Get-Content //host/share | Select-String install",
		"Get-Content file | Select-String -Path other", "Get-Content file | Select-String $pattern",
		"Get-Content file | Select-String -OutVariable out", "Get-Content file | Select-String x > result",
		"Get-Content file | & 'Select-String' x", "Get-Content file | Select-String x | Remove-Item",
		"Get-ChildItem | Select-Object @args", "Get-ChildItem | Select-Object -ExpandProperty Name",
		"Get-ChildItem | Where-Object { $_.Name -eq $env:Name }", "Get-ChildItem | Where-Object { $_.Name -eq $(Get-Content file) }",
		"Get-ChildItem | Where-Object { $_.Name -eq 'x' > file }", "Get-ChildItem | Where-Object { $_.Name -eq 'x'; Remove-Item $_ }",
		"Get-ChildItem | Where-Object { $_.Name -eq 'x' | Remove-Item }", "Get-ChildItem | Where-Object { $other.Name -eq 'x' }",
		"Get-ChildItem | Where-Object { $_.Name -eq 'x' } -Other", "Get-ChildItem | Where-Object {}",
		"Get-ChildItem | Where-Object { $_.Delete() }", "Get-ChildItem | ForEach-Object { $_.Name }",
		"Get-ChildItem | Where-Object { $_.Name -eq 'x'", "& { Get-Content file | Select-String ok }",
		"git status | Select-String ok", "Get-ChildItem | Select-Object Name && npm publish",
	} {
		a := analyzeShell(src, "powershell")
		d, guard := a.Approval(backend, nil), shellGuard(a)
		if !d.Required || d.GitAccess || !guard.Block || guard.ExecutionBlock == nil || guard.ExecutionBlock.Executed {
			t.Errorf("%q: %+v, guard %+v", src, d, guard)
		}
	}
}

func TestPowerShellApprovalBlockEvidence(t *testing.T) {
	backend := inspectionSandbox{protected: true}
	read := analyzeShell(psObjectFilter+"Select-Object Name", "powershell")
	if d := read.Approval(backend, nil); d.Required || !d.Decided || !d.Compound || shellGuard(read).Block || len(read.segments) != 3 || len(read.Display().Rows) != 1 {
		t.Fatalf("read pipeline: %+v, risk %s, actions %+v", d, read.risk, read.evidence.Actions)
	}
	if !read.Approval(backend, []string{"WHERE-OBJECT "}).Required {
		t.Fatal("blacklist ignored")
	}
	src := psObjectFilter + "Remove-Item"
	a := analyzeShell(src, "powershell")
	guard := shellGuard(a)
	if !a.Approval(backend, nil).Required || !guard.Block || guard.ExecutionBlock == nil || guard.ExecutionBlock.Executed || guard.ExecutionBlock.OperationID != "op-1.3" {
		t.Fatalf("delete decision: %+v", guard.ExecutionBlock)
	}
	tool := newReviewTool(agent.ApprovalReviewRequest{Tool: "bash", Operation: src, ShellDialect: "powershell", Shell: a})
	if len(tool.inspectionSegments) != 0 || len(tool.syntax.Actions) != 7 || len(tool.syntax.Impacts) != 2 {
		t.Fatalf("review evidence: %+v", tool.syntax)
	}
	predicate := tool.syntax.Actions[4]
	impact := tool.syntax.Impacts[1]
	if predicate.Kind != "expression" || predicate.DynamicCommand || !predicate.Dynamic || predicate.ParentID != "op-1.2.1" || !slices.Equal(predicate.Scope, []string{"pipeline", "script_block"}) || src[predicate.Start:predicate.End] != "$_.Extension -eq '.go'" {
		t.Fatal(predicate)
	}
	if tail := tool.syntax.Actions[6]; predicate.Segment != 0 || tail.Segment != 3 || tail.Stage != 3 || tail.ID != impact.OperationID {
		t.Fatalf("filter changed segment numbering: %+v", tool.syntax.Actions)
	}
	if impact.OperationID != "op-1.3" || impact.InputOperationID != "op-1.2" || impact.Kind != "filesystem.delete" || src[impact.Start:impact.End] != "Remove-Item" || !impact.Dynamic {
		t.Fatal(impact)
	}
	for _, src := range []string{"Get-ChildItem | Where-Object { git push }", "& { " + strings.Repeat("echo ok; ", 20) + "git push }"} {
		tool := newReviewTool(agent.ApprovalReviewRequest{Tool: "bash", Operation: src, ShellDialect: "powershell"})
		if !tool.requireExplicit || len(tool.protected) != 1 || tool.protected[0].Effect != "git push" || !strings.Contains(tool.protected[0].OperationID, ".") {
			t.Fatalf("missing nested effect: %+v", tool.protected)
		}
	}
}
