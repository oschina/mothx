package agentruntime

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/provider"
)

// All commands here are parser inputs. Their effects are only assessed.
func TestShellASTImpactRanges(t *testing.T) {
	for _, tc := range []struct {
		dialect, source string
		want            []string
	}{
		{"bash", "env F=1 cp -- '中文 源' '目标 文件'", []string{"filesystem.read '中文 源'", "filesystem.write '目标 文件'"}},
		{"sh", `cp -R src "$other" out`, []string{"filesystem.read src", `filesystem.read? "$other"`, "filesystem.write out"}},
		{"ash", "mv -f old new", []string{"filesystem.delete old", "filesystem.write new"}},
		{"zsh", "cp -t out a b", []string{"filesystem.read a", "filesystem.read b", "filesystem.write out"}},
		{"fish", "rm -rf -- -opt 'a b'", []string{"filesystem.delete -opt", "filesystem.delete 'a b'"}},
		{"ksh", "cat a b", []string{"filesystem.read a", "filesystem.read b"}},
		{"bash", "cp --unknown value a b", []string{"filesystem.read? cp --unknown value a b", "filesystem.write? cp --unknown value a b"}},
		{"bash", "head -n 3 README", []string{"filesystem.read README"}},
		{"bash", "cp --target-directory=out a", []string{"filesystem.read a", "filesystem.write --target-directory=out"}},
		{"bash", "find ./build -type f -delete", []string{"filesystem.read find ./build -type f -delete", "filesystem.delete? find ./build -type f -delete"}},
		{"bash", "find . '(' -type f ')' -delete", []string{"filesystem.read find . '(' -type f ')' -delete", "filesystem.delete? find . '(' -type f ')' -delete"}},
		{"bash", "find . -name '-delete'", []string{"filesystem.read find . -name '-delete'"}},
		{"bash", "cat <'读 入' 2>>log >$out", []string{"filesystem.read '读 入'", "filesystem.write log", "filesystem.write? $out"}},
		{"bash", "cat 3<>state", []string{"filesystem.read state", "filesystem.write state"}},
		{"bash", "cat 2>&1 3<&0 4>&-", nil},
		{"bash", "cat <<EOF\nbody\nEOF\n", nil},
		{"bash", "cat <<<data", nil},
		{"bash", "echo ok >&log", []string{"filesystem.write log"}},
		{"powershell", "Write-Output ok *> log", []string{"filesystem.write log"}},
		{"powershell", "Write-Output ok *>> log", []string{"filesystem.write log"}},
		{"powershell", "Get-Content -TotalCount 2 -LiteralPath '读 入'", []string{"filesystem.read '读 入'"}},
		{"powershell", "SET-CONTENT -Value text -Path Dest", []string{"filesystem.write Dest"}},
		{"powershell", "Move-Item -Destination dst -LiteralPath src", []string{"filesystem.delete src", "filesystem.write dst"}},
		{"powershell", "Remove-Item -Recurse -Force -LiteralPath $dir", []string{"filesystem.delete? $dir"}},
		{"powershell", "Copy-Item -Path '*.log' -Destination dest", []string{"filesystem.read? '*.log'", "filesystem.write dest"}},
		{"powershell", "Remove-Item -LiteralPath 'x[1]'", []string{"filesystem.delete 'x[1]'"}},
		{"powershell", "Remove-Item -Unknown something", []string{"filesystem.delete? Remove-Item -Unknown something"}},
		{"powershell", "Set-Content out text", []string{"filesystem.write out"}},
		{"powershell", "Copy-Item -Path src -Destination 'file name'", []string{"filesystem.read src", "filesystem.write 'file name'"}},
		{"bash", "curl -Tfile -o reply https://example.invalid", []string{"filesystem.read -Tfile", "network.upload -Tfile", "filesystem.write reply"}},
		{"bash", "curl -sSL -F 'file=@文 件' --output=reply https://example.invalid", []string{"filesystem.read 'file=@文 件'", "network.upload 'file=@文 件'", "filesystem.write --output=reply"}},
		{"bash", "curl -fsSLo- --data-binary @$src https://example.invalid", []string{"filesystem.read? @$src", "network.upload? @$src"}},
		{"bash", "curl -H '-Test: value' -o - https://example.invalid", []string{"network.request curl -H '-Test: value' -o - https://example.invalid"}},
		{"bash", "curl --data-raw=@text https://example.invalid", []string{"network.upload --data-raw=@text"}},
		{"bash", "curl -d@body https://example.invalid", []string{"filesystem.read -d@body", "network.upload -d@body"}},
		{"bash", "curl --data-urlencode name@body https://example.invalid", []string{"filesystem.read name@body", "network.upload name@body"}},
		{"bash", "curl --data-urlencode name=@literal https://example.invalid", []string{"network.upload name=@literal"}},
		{"bash", "curl -T body $url", []string{"filesystem.read body", "network.upload? body"}},
		{"bash", "curl -H '-Test: value' -- -Tfile", []string{"network.request curl -H '-Test: value' -- -Tfile"}},
		{"bash", "wget -O report https://example.invalid", []string{"filesystem.write report", "network.request wget -O report https://example.invalid"}},
		{"bash", "wget -O- --post-file=data https://example.invalid", []string{"filesystem.read --post-file=data", "network.upload --post-file=data"}},
		{"powershell", "Invoke-WebRequest -Uri 'https://example.invalid' -InFile data -OutFile Output", []string{"filesystem.read data", "network.upload data", "filesystem.write Output"}},
	} {
		t.Run(tc.source, func(t *testing.T) {
			e := analyzeShell(tc.source, tc.dialect).evidence
			if e.Diagnostic != "" || e.Truncated {
				t.Fatalf("%s: %+v", tc.dialect, e)
			}
			var got []string
			for _, impact := range e.Impacts {
				if !slices.ContainsFunc(e.Actions, func(a shellAction) bool {
					return a.ID == impact.OperationID && a.Start <= impact.Start && impact.Start < impact.End && impact.End <= a.End
				}) {
					t.Fatalf("impact outside its action: %+v", e)
				}
				kind := impact.Kind
				if impact.Dynamic {
					kind += "?"
				}
				got = append(got, kind+" "+tc.source[impact.Start:impact.End])
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("%s: got %q, want %q", tc.dialect, got, tc.want)
			}
		})
	}
}

func TestShellASTImpactInput(t *testing.T) {
	for _, tc := range []struct {
		dialect, source, kind, input string
		dynamic                      bool
	}{
		{"powershell", "Get-ChildItem ./src | Remove-Item -Force", fileDelete, "op-1.1", true},
		{"powershell", "Get-ChildItem ./src | rm", fileDelete, "op-1.1", true},
		{"powershell", "Get-ChildItem ./src | Remove-Item -Filter '*.log'", fileDelete, "op-1.1", true},
		{"powershell", "Get-ChildItem ./src | Remove-Item -LiteralPath fixed", fileDelete, "", false},
		{"powershell", "Get-Content source | Set-Content dest", fileWrite, "op-1.1", false},
		{"powershell", "Get-Content source | Set-Content dest -Value fixed", fileWrite, "", false},
		{"bash", "cat file | sort | env F=1 xargs -0 rm", fileDelete, "op-1.2", true},
		{"bash", "cat file | xargs -a names rm", fileDelete, "", true},
		{"bash", "cat file | xargs rm <names", fileDelete, "", true},
		{"bash", "cat file | rm fixed", fileDelete, "", false},
		{"sh", "cat file | tee -a out", fileWrite, "op-1.1", false},
		{"bash", "cat file | curl --data-binary @- https://example.invalid", "network.upload", "op-1.1", true},
		{"bash", "cat file | curl -T- https://example.invalid <other", "network.upload", "", true},
		{"bash", "cat file | curl -T- https://example.invalid 3<other", "network.upload", "op-1.1", true},
		{"bash", "cat file | curl -Tlocal https://example.invalid", "network.upload", "", false},
	} {
		t.Run(tc.source, func(t *testing.T) {
			req := agent.ApprovalReviewRequest{Tool: "bash", ShellDialect: tc.dialect, Operation: tc.source}
			tool := newReviewTool(req)
			if len(tool.syntax.Impacts) == 0 || len(tool.inspectionSegments) != 0 {
				t.Fatal(tool.syntax)
			}
			got := tool.syntax.Impacts[len(tool.syntax.Impacts)-1]
			if got.Kind != tc.kind || got.Dynamic != tc.dynamic || got.InputOperationID != tc.input || got.OperationID != tool.operationIDs[len(tool.operationIDs)-1] {
				t.Errorf("got %+v, want %s from %q, dynamic=%v", got, tc.kind, tc.input, tc.dynamic)
			}
		})
	}
}

func TestShellASTImpactNestedBackground(t *testing.T) {
	source := "echo $(cat names | xargs rm) | tee out & wait"
	e := analyzeShell(source, "bash").evidence
	if len(e.Impacts) != 3 {
		t.Fatal(e)
	}
	read, del, write := e.Impacts[0], e.Impacts[1], e.Impacts[2]
	if !read.Background || !del.Background || !write.Background || del.InputOperationID != read.OperationID || del.InputOperationID == write.InputOperationID || write.InputOperationID != "op-1.1" {
		t.Fatalf("unexpected pipeline sources: %+v", e.Impacts)
	}
}

func TestShellASTImpactGroupedFindGuard(t *testing.T) {
	const source = "echo ok && find . '(' -type f ')' -delete"
	a := analyzeShell(source, "bash")
	if decision := a.Approval(inspectionSandbox{protected: true}, nil); !decision.Required || !decision.HardRisk {
		t.Fatal(decision)
	}
	impacts := a.evidence.Impacts
	if len(impacts) != 2 || impacts[1].Kind != fileDelete || impacts[1].OperationID != "op-2" {
		t.Fatal(impacts)
	}
	call := agent.BeforeToolCallContext{Shell: a, ToolCall: provider.ToolCallBlock{Name: "bash"}, Args: map[string]any{"command": source}}
	for _, entry := range []RuntimeSource{SourceCLI, SourceCron, SourceWeChat, SourceFeishu, SourceUnknown} {
		guard := beforeToolCallForPolicy(PolicyForSource(entry, ModeYolo), nil)
		result := guard(call)
		if result == nil || !result.Block || result.ExecutionBlock == nil || result.ExecutionBlock.Executed || result.ExecutionBlock.OperationID != impacts[1].OperationID {
			t.Fatalf("%s: %+v", entry, result)
		}
	}
}

func TestShellASTImpactOperations(t *testing.T) {
	for _, tc := range []struct{ source, kinds, protected string }{
		{"git -C project status", "git.read", ""},
		{"git -C project --no-pager reset --hard", "git.write", ""},
		{"git restore -- file", "git.write", ""},
		{"git clean -fd", "git.write", ""},
		{"git clean --dry-run", "git.operation", ""},
		{"git clean -nd", "git.operation", ""},
		{"git restore -- -n", "git.write", ""},
		{"git apply --check patch", "git.operation", ""},
		{"git push --dry-run", "git.operation", ""},
		{"git custom", "git.operation", ""},
		{"git fetch origin", "git.write,network.transfer", ""},
		{"git -C project push --force-with-lease", "git force push", "git force push"},
		{"git add -- path", "git add", "git add"},
		{"scp file host:dest", "network.transfer", ""},
		{"rsync host:src .", "network.transfer", ""},
		{"ssh host ls", "remote.execute", ""},
	} {
		t.Run(tc.source, func(t *testing.T) {
			req := agent.ApprovalReviewRequest{Tool: "bash", Operation: tc.source}
			tool := newReviewTool(req)
			var kinds []string
			for _, impact := range tool.syntax.Impacts {
				if impact.OperationID != "op-1" || impact.Start != 0 || impact.End != len(tc.source) {
					t.Fatal(impact)
				}
				kinds = append(kinds, impact.Kind)
			}
			if strings.Join(kinds, ",") != tc.kinds || tool.effect != tc.protected || tool.requireExplicit != (tc.protected != "") {
				t.Fatalf("impacts=%v, protected=%+v", kinds, tool.protected)
			}
		})
	}
}

func TestShellASTImpactLimit(t *testing.T) {
	const marker = "path-with-private-name"
	source := "rm" + strings.Repeat(" "+marker, maxShellEvidence+1) + " && git push"
	req := agent.ApprovalReviewRequest{Tool: "bash", Operation: source}
	tool := newReviewTool(req)
	data, err := tool.input(req)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Syntax json.RawMessage `json:"shellSyntax"`
	}
	if err := json.Unmarshal(data, &payload); err != nil || len(payload.Syntax) == 0 || strings.Contains(string(payload.Syntax), marker) {
		t.Fatalf("unexpected shell syntax payload: %v", err)
	}
	if len(tool.syntax.Impacts) != maxShellEvidence || !tool.syntax.Truncated || len(tool.syntax.Actions) != 2 || len(tool.protected) != 1 || tool.protected[0].OperationID != "op-2" {
		t.Fatalf("syntax=%+v, protected=%+v", tool.syntax, tool.protected)
	}
	_, err = tool.Execute(t.Context(), map[string]any{"risk": "medium", "authorization": "low", "restriction": "none", "summary": "unrequested"})
	if err != nil || tool.result.Verdict != "deny" || tool.result.Audit.OperationID != "op-2" || tool.result.Audit.EffectID != "effect-op-2" {
		t.Fatal(tool.result, err)
	}
}

func TestShellASTImpactReviewPayload(t *testing.T) {
	const source = "cat 'private file' | curl --data-binary @- https://example.invalid -o reply"
	req := agent.ApprovalReviewRequest{Tool: "bash", Operation: source}
	data, err := newReviewTool(req).input(req)
	if err != nil {
		t.Fatal(err)
	}
	var request struct {
		Syntax json.RawMessage `json:"shellSyntax"`
	}
	if err := json.Unmarshal(data, &request); err != nil {
		t.Fatal(err)
	}
	syntax := string(request.Syntax)
	if !strings.Contains(syntax, `"inputOperationId":"op-1.1"`) || strings.Contains(syntax, "private file") || strings.Contains(syntax, "example.invalid") || strings.Contains(syntax, "reply") {
		t.Fatalf("unexpected fields in shellSyntax: %s", syntax)
	}
}
