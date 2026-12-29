package agentruntime

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	ast "github.com/startvibecoding/mothx-ast"

	"github.com/oschina/mothx/internal/agent"
)

// shellAnalysis is immutable once built. It is carried by one call, never cached by command text.
type shellAnalysis struct {
	source   string
	view     agent.ShellView
	evidence shellEvidence
	segments []shellSegment
	risk     CommandRisk
	riskID   string
}

func (a *shellAnalysis) Display() agent.ShellView {
	view := a.view
	view.Rows = slices.Clone(view.Rows)
	return view
}

func analyzeInvocation(source, dialect string) agent.ShellAnalysis {
	return analyzeShell(source, dialect)
}

// ShellDisplay provides the same projection for older transcript entries.
func ShellDisplay(source, dialect string) agent.ShellView {
	return analyzeShell(source, dialect).Display()
}

func analyzeShell(source, dialect string) *shellAnalysis {
	result := &shellAnalysis{source: source, view: agent.ShellView{Dialect: dialect}, risk: CommandRiskUnknown}
	evidence := &result.evidence
	evidence.Dialect = dialect
	tree, err := ast.Parse(ast.Shell(dialect), source)
	if err != nil {
		var d *ast.ParseError
		evidence.Diagnostic = "parse_error"
		if errors.As(err, &d) {
			evidence.Diagnostic = string(d.Code)
			evidence.Feature = d.Feature
			evidence.Start = d.Offset
			evidence.End = d.End
		}
		return result
	}
	ids := make(map[ast.Node]string)
	tree.WalkOperations(func(op ast.Operation) error {
		ids[op.Node] = op.ID
		if len(evidence.Actions) == 16 {
			evidence.Truncated = true
			return nil
		}
		action := shellAction{ID: op.ID, ParentID: op.ParentID, Scope: op.Scope, Kind: op.Kind, Start: op.Span.Offset, End: op.Span.End, Dynamic: op.Dynamic}
		if cmd, ok := op.Node.(*ast.Command); ok {
			action.DynamicCommand = cmd.Words[0].Dynamic
		}
		evidence.Actions = append(evidence.Actions, action)
		return nil
	})
	for i := range tree.Pipelines {
		pipeline := &tree.Pipelines[i]
		id := ids[pipeline]
		if id == "" {
			id = commandID(&pipeline.Commands[0], ids)
		}
		result.view.Rows = append(result.view.Rows, agent.ShellRow{ID: id, Start: pipeline.Offset, End: pipeline.End})
	}
	var segments []shellSegment
	var piped = make(map[*ast.Command]bool)
	restricted := tree.Shell == ast.Fish || tree.Shell == ast.PowerShell || tree.Shell == ast.Ksh
	unresolved := false
	// Walk every potential operation even after the review display reaches its limit.
	tree.WalkScoped(func(node ast.Node, scope []string) error {
		switch n := node.(type) {
		case *ast.Control:
			if restricted {
				unresolved = true
			}
		case *ast.Pipeline:
			for i := 1; i < len(n.Commands); i++ {
				piped[&n.Commands[i]] = true
			}
		case *ast.Command:
			if len(n.Words) == 0 && len(n.Assignments) == 0 && len(n.Redirects) == 0 && n.Arithmetic == nil {
				return nil
			}
			seg := shellSegment{id: commandID(n, ids), raw: source[n.Offset:n.End], piped: piped[n], background: slices.Contains(scope, "background"), assigned: len(n.Assignments) > 0}
			seg.review = n.Invocation != "" || n.Arithmetic != nil || n.Control != nil || n.Subshell != nil
			for _, label := range scope {
				if label != "&&" && label != "||" {
					seg.scoped = true
				}
				switch label {
				case "substitution", "subshell", "arithmetic", "function.body":
					seg.review = true
				}
			}
			for _, w := range n.Words {
				seg.words = append(seg.words, projectWord(tree.Shell, w))
			}
			for i := range n.Redirects {
				redirect := &n.Redirects[i]
				op := strings.TrimLeft(redirect.Operator, "0123456789")
				switch op {
				case ">", ">>", ">|", "<", "&>", "&>>", ">&", "<&":
				default:
					seg.review = true
				}
				target := projectWord(tree.Shell, redirect.Target)
				switch op {
				case ">", ">>", ">|", "&>", "&>>", "<>":
					evidence.addImpact(shellImpact{OperationID: ids[redirect], Kind: "filesystem.write",
						Start: redirect.Target.Offset, End: redirect.Target.End, Dynamic: target.dynamic, Background: seg.background})
				}
				seg.redirects = append(seg.redirects, shellRedirect{word: target, output: op != "<" && op != "<&"})
			}
			policyWords := seg.words
			if tree.Shell == ast.PowerShell && len(seg.words) > 0 {
				// PowerShell resolves command names case-insensitively. Preserve argument case.
				seg.normalized = slices.Clone(seg.words)
				seg.normalized[0].text = strings.ToLower(seg.words[0].text)
				seg.known = !seg.words[0].dynamic
				policyWords = seg.normalized
			} else {
				seg.normalized, seg.known = normalizeShellCommand(seg.words)
			}
			if restricted {
				if seg.review || seg.scoped || seg.assigned || seg.background || seg.piped || len(seg.redirects) > 0 || !routineDialectCommand(tree.Shell, policyWords) {
					seg.review = true
					unresolved = true
				}
			}
			seg.effect = commandEffect(seg.normalized)
			impact := commandImpact(seg)
			if impact != "" {
				evidence.addImpact(shellImpact{OperationID: seg.id, Kind: impact, Dynamic: hasDynamicWord(seg.words), Background: seg.background, Start: n.Offset, End: n.End})
			}
			segments = append(segments, seg)
		}
		return nil
	})
	if len(segments) == 1 {
		seg := segments[0]
		evidence.literalOperands = !restricted && !seg.scoped && !seg.assigned && !seg.review && !hasDynamicWord(seg.words) && len(seg.redirects) == 0
	}
	result.segments = segments

	result.risk = CommandRiskMedium
	if len(segments) > 0 {
		result.risk, result.riskID = shellRisk(segments)
	}
	if unresolved && result.risk != CommandRiskHigh {
		result.risk = CommandRiskUnknown
	}
	return result
}

// Only simple, known commands have equivalent policy across these dialects.
// Keep paths, aliases with different effects, and interpreter syntax in review.
func routineDialectCommand(dialect ast.Shell, words []shellWord) bool {
	if len(words) == 0 || hasDynamicWord(words) {
		return false
	}
	name := words[0].text

	switch name {
	case "git", "go", "cargo", "npm", "pnpm", "yarn", "make", "rg":
		required, known := commandApproval(words)
		return known && !required
	case "pwd", "ls", "echo", "cat":
		return dialect != ast.PowerShell || simplePowerShellRead(words[1:])
	case "get-location", "get-childitem", "get-content", "get-item", "test-path", "write-output":
		return dialect == ast.PowerShell && simplePowerShellRead(words[1:])
	}
	return false
}

func simplePowerShellRead(args []shellWord) bool {
	for _, arg := range args {
		if strings.ContainsAny(arg.text, ":*?[]") || strings.HasPrefix(arg.text, `\`) || strings.HasPrefix(arg.text, "//") {
			return false
		}
		if strings.HasPrefix(arg.text, "-") {
			switch strings.ToLower(arg.text) {
			case "-path", "-literalpath", "-force", "-name", "-file", "-directory", "-raw", "-totalcount", "-recurse", "-hidden", "-tail":
			default:
				return false
			}
		}
	}
	return true
}

func commandID(cmd *ast.Command, ids map[ast.Node]string) string {
	if id := ids[cmd]; id != "" {
		return id
	}
	if cmd.Control != nil {
		return ids[cmd.Control]
	}
	if cmd.Subshell != nil {
		return ids[cmd.Subshell]
	}
	if cmd.Arithmetic != nil {
		return ids[cmd.Arithmetic]
	}
	if len(cmd.Redirects) > 0 {
		return ids[&cmd.Redirects[0]]
	}
	if len(cmd.Assignments) > 0 {
		return ids[&cmd.Assignments[0]]
	}
	return ""
}

func (a *shellAnalysis) parseBlock() *agent.ExecutionBlock {
	d := a.evidence
	if d.Diagnostic == "" {
		return nil
	}
	reason, recovery := "unsupported_syntax", "simplify_syntax"
	switch ast.ErrorCode(d.Diagnostic) {
	case ast.ErrSyntax:
		reason, recovery = "syntax_error", "check_syntax"
	case ast.ErrDepth, ast.ErrLimit:
		reason, recovery = "analysis_limit", "reduce_input"
	case ast.ErrNUL, ast.ErrEncoding:
		reason, recovery = "invalid_input", "correct_encoding"
	case ast.ErrShell:
		reason, recovery = "unknown_dialect", "check_interpreter"
	}
	return &agent.ExecutionBlock{Reason: reason, Recovery: recovery, Start: d.Start, End: d.End, Feature: d.Feature}
}

func (a *shellAnalysis) diagnosticMessage() string {
	d := a.evidence
	return fmt.Sprintf("Shell analysis stopped before execution (%s, %s, bytes %d..%d). Check the syntax and continue independent work.", d.Dialect, d.Diagnostic, d.Start, d.End)
}

func projectWord(dialect ast.Shell, word ast.Word) shellWord {
	if value, ok := word.StaticValue(dialect); ok {
		return shellWord{text: value}
	}
	return shellWord{text: word.Raw, dynamic: true}
}

type shellImpact struct {
	OperationID string `json:"operationId"`
	Kind        string `json:"kind"`
	Start       int    `json:"start"`
	End         int    `json:"end"`
	Dynamic     bool   `json:"dynamic,omitempty"`
	Background  bool   `json:"background,omitempty"`
}

func (e *shellEvidence) addImpact(impact shellImpact) {
	if len(e.Impacts) >= 16 {
		e.Truncated = true
		return
	}
	e.Impacts = append(e.Impacts, impact)
}

// Effects describe potential behavior. The operation range links to exact
// operands in the bounded reviewer input without copying target strings.
func commandImpact(seg shellSegment) string {
	if seg.effect != "" {
		return seg.effect
	}
	if !seg.known || len(seg.normalized) == 0 || seg.normalized[0].dynamic {
		return "unresolved"
	}
	switch commandBase(seg.normalized[0].text) {
	case "get-childitem", "get-content", "get-item", "test-path", "cat", "ls", "stat", "head", "tail", "rg", "grep":
		return "filesystem.read"
	case "set-content", "add-content", "out-file", "mkdir", "touch", "cp", "mv", "tee":
		return "filesystem.write"
	case "remove-item", "rm", "rmdir", "unlink", "shred":
		return "filesystem.delete"
	case "ssh":
		return "remote.execute"
	case "scp", "rsync", "sftp":
		return "network.transfer"
	case "git":
		if gitInspection(wordTexts(seg.normalized)) {
			return "git.read"
		}
		return "git.operation"
	case "curl":
		for _, word := range seg.normalized[1:] {
			if word.text == "--" {
				break
			}
			flag, _, _ := strings.Cut(word.text, "=")
			switch flag {
			case "-T", "--upload-file", "-F", "--form", "--data-binary", "--data", "-d", "--json":
				return "network.upload"
			}
		}
		return "network.request"
	case "systemctl", "sysctl", "mount", "umount":
		return "system.modify"
	}
	return ""
}

type shellEvidence struct {
	Impacts         []shellImpact `json:"impacts,omitempty"`
	literalOperands bool
	Feature         string        `json:"feature,omitempty"`
	Start           int           `json:"start,omitempty"`
	End             int           `json:"end,omitempty"`
	Dialect         string        `json:"dialect"`
	Actions         []shellAction `json:"actions,omitempty"`
	Diagnostic      string        `json:"diagnostic,omitempty"`
	Truncated       bool          `json:"truncated,omitempty"`
}

type shellAction struct {
	ID             string   `json:"id"`
	ParentID       string   `json:"parentId,omitempty"`
	DynamicCommand bool     `json:"dynamicCommand,omitempty"`
	Scope          []string `json:"scope,omitempty"`
	Kind           string   `json:"kind"`
	Start          int      `json:"start"`
	End            int      `json:"end"`
	Dynamic        bool     `json:"dynamic,omitempty"`
}

// commandEffect identifies operations requiring separate, explicit consent.
func commandEffect(words []shellWord) string {
	if len(words) < 2 || words[0].dynamic {
		return ""
	}
	base := commandBase(words[0].text)
	if base == "git" {
		for len(words) > 1 {
			switch words[1].text {
			case "-C":
				if len(words) < 4 {
					return ""
				}
				words = words[2:]
				continue
			case "--no-pager", "--no-optional-locks":
				words = words[1:]
				continue
			}
			break
		}
	}
	if len(words) < 2 || words[1].dynamic {
		return ""
	}
	effect := base + " " + words[1].text
	switch effect {
	case "git push", "git add", "git commit", "git rebase", "npm publish", "pnpm publish", "yarn publish", "cargo publish":
		fields := wordTexts(words)
		if segmentContains(fields, 2, "--dry-run") {
			return ""
		}
		if effect == "git push" && (segmentHasFlag(fields, 2, 'f', "--force") || segmentHasFlag(fields, 2, 0, "--force-with-lease")) {
			return "git force push"
		}
		return effect
	}
	return ""
}
