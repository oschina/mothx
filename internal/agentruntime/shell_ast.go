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
	source         string
	view           agent.ShellView
	evidence       shellEvidence
	segments       []shellSegment
	risk           CommandRisk
	riskID         string
	needsIsolation bool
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
	index := result.indexOperations(tree)
	var segments []shellSegment
	restricted := tree.Shell == ast.Fish || tree.Shell == ast.PowerShell || tree.Shell == ast.Ksh
	unresolved := false
	var unresolvedID string
	// Walk every potential operation even after the review display reaches its limit.
	tree.WalkScoped(func(node ast.Node, scope []string) error {
		switch n := node.(type) {
		case *ast.Control:
			if restricted {
				unresolved = true
			}
		case *ast.Script:
			index.recordScript(n, n != tree)
		case *ast.Command:
			element := index.powershell[n]
			if element == psPredicate {
				return nil
			}
			if len(n.Words) == 0 && len(n.Assignments) == 0 && len(n.Redirects) == 0 && n.Arithmetic == nil {
				return nil
			}
			step := index.steps[n]
			step.Segment = len(segments) + 1
			step.Background = slices.Contains(scope, "background")
			seg := shellSegment{
				id: step.OperationID, raw: source[n.Offset:n.End], step: step,
				piped: step.Stage > 1, inputID: step.InputID, background: step.Background,
				assigned: len(n.Assignments) > 0,
			}
			seg.review = n.Invocation != "" || n.Arithmetic != nil || n.Control != nil || n.Subshell != nil
			for _, label := range scope {
				if label != "&&" && label != "||" {
					seg.scoped = true
				}
				switch label {
				case "substitution", "subshell", "arithmetic", "function.body", "script_block":
					seg.review = true
				}
			}
			for _, w := range n.Words {
				seg.words = append(seg.words, projectWord(tree.Shell, w))
			}
			if action := index.visible[seg.id]; action != nil {
				action.Segment = len(segments) + 1
				if action.Kind == "command" {
					action.Operator = n.Invocation
					action.DynamicCommand = seg.words[0].dynamic
					action.Dynamic = action.Dynamic || hasDynamicWord(seg.words)
				}
			}
			for i := range n.Redirects {
				redirect := &n.Redirects[i]
				op := strings.TrimLeft(redirect.Operator, "0123456789")
				switch op {
				case ">", ">>", ">|", "<", "&>", "&>>", ">&", "<&":
				case "<<", "<<-":
					if redirect.HereDoc == nil || redirect.HereDoc.Dynamic || redirect.Target.Dynamic || (redirect.Operator != op && redirect.Operator != "0"+op) {
						seg.review = true
					}
				default:
					seg.review = true
				}
				target := projectWord(tree.Shell, redirect.Target)
				if action := index.visible[index.ids[redirect]]; action != nil {
					action.Operator = op
					action.Dynamic = action.Dynamic || target.dynamic
				}
				evidence.redirectImpacts(index.ids[redirect], redirect.Operator, op, target, seg.background)
				if strings.HasPrefix(strings.TrimLeft(redirect.Operator, "0"), "<") {
					seg.inputID = ""
					seg.step.InputID = ""
				}
				redir := shellRedirect{word: target, output: op != "<" && op != "<&" && redirect.HereDoc == nil}
				if redirect.HereDoc != nil {
					redir.hereDoc = &redirect.HereDoc.Raw
					result.needsIsolation = true
				}
				seg.redirects = append(seg.redirects, redir)
			}
			policyWords := seg.words
			if element == psExpression {
				seg.review = true
			} else if tree.Shell == ast.PowerShell && len(seg.words) > 0 {
				// PowerShell resolves command names case-insensitively. Preserve argument case.
				seg.normalized = slices.Clone(seg.words)
				seg.normalized[0].text = strings.ToLower(seg.words[0].text)
				seg.known = !seg.words[0].dynamic
				policyWords = seg.normalized
			} else {
				seg.normalized, seg.known = seg.normalizeShellCommand()
			}
			if restricted && element != psRead {
				routine := !seg.scoped && !seg.piped && len(seg.redirects) == 0 && routineDialectCommand(tree.Shell, policyWords)
				if !routine && routineDialectStep(tree, n, scope, policyWords, &seg) {
					routine = true
					result.needsIsolation = true
				}
				if seg.review || seg.assigned || seg.background || !routine {
					seg.review = true
					unresolved = true
					if unresolvedID == "" {
						unresolvedID = seg.id
					}
				}
			}
			for _, redirect := range seg.redirects {
				if redirect.hereDoc != nil && !seg.routineScript() {
					seg.review = true
					break
				}
			}
			seg.effect = commandEffect(seg.normalized)
			evidence.commandImpacts(seg, n)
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
		result.risk, result.riskID = CommandRiskUnknown, unresolvedID
	}
	return result
}

// A transient index joins the two AST walks. Only visible is bounded by the
// reviewer payload. Policy checks and display rows use the complete tree.
type shellOperationIndex struct {
	ids        map[ast.Node]string
	visible    map[string]*shellAction
	steps      map[*ast.Command]agent.ShellStep
	powershell map[*ast.Command]powerShellElement
}

func (a *shellAnalysis) indexOperations(tree *ast.Script) shellOperationIndex {
	index := shellOperationIndex{
		ids: make(map[ast.Node]string), steps: make(map[*ast.Command]agent.ShellStep),
		powershell: make(map[*ast.Command]powerShellElement),
	}
	blocks := make(map[ast.Span]*ast.Nested)
	tree.WalkOperations(func(op ast.Operation) error {
		index.ids[op.Node] = op.ID
		switch node := op.Node.(type) {
		case *ast.Nested:
			if op.Kind == "script_block" {
				blocks[op.Span] = node
			}
		case *ast.Command:
			if op.Kind == "expression" {
				index.powershell[node] = psExpression
			}
		}
		if len(a.evidence.Actions) == maxShellEvidence {
			a.evidence.Truncated = true
			return nil
		}
		a.evidence.Actions = append(a.evidence.Actions, shellAction{
			ID: op.ID, ParentID: op.ParentID, Scope: op.Scope, Kind: op.Kind,
			Start: op.Span.Offset, End: op.Span.End, Dynamic: op.Dynamic,
		})
		return nil
	})
	index.visible = make(map[string]*shellAction, len(a.evidence.Actions))
	for i := range a.evidence.Actions {
		action := &a.evidence.Actions[i]
		index.visible[action.ID] = action
	}
	for i := range tree.Pipelines {
		pipeline := &tree.Pipelines[i]
		if tree.Shell == ast.PowerShell {
			markPowerShellReads(pipeline.Commands, blocks, index.powershell)
		}
		a.view.Rows = append(a.view.Rows, agent.ShellRow{ID: index.pipelineID(pipeline), Start: pipeline.Offset, End: pipeline.End})
	}
	return index
}

func (index shellOperationIndex) pipelineID(pipeline *ast.Pipeline) string {
	if len(pipeline.Commands) == 1 {
		return commandID(&pipeline.Commands[0], index.ids)
	}
	return index.ids[pipeline]
}

// Each script has its own list of pipelines. A conditional depends on the
// previous pipeline's status, while stdin comes from the previous stage.
func (index shellOperationIndex) recordScript(script *ast.Script, nested bool) {
	var previous, cwdFrom, envFrom string
	for i := range script.Pipelines {
		pipeline := &script.Pipelines[i]
		id := index.pipelineID(pipeline)
		if action := index.visible[id]; action != nil {
			action.Connector = pipeline.Connector
		}
		for j := range pipeline.Commands {
			cmd := &pipeline.Commands[j]
			step := agent.ShellStep{
				OperationID: commandID(cmd, index.ids), Start: cmd.Offset, End: cmd.End,
				Connector: pipeline.Connector, CwdFrom: cwdFrom, EnvFrom: envFrom, Nested: nested,
			}
			if pipeline.Connector == "&&" || pipeline.Connector == "||" {
				step.ConditionOn = previous
			}
			if len(pipeline.Commands) > 1 {
				step.PipelineID, step.Stage = id, j+1
				if j > 0 {
					step.InputID = commandID(&pipeline.Commands[j-1], index.ids)
				}
				if action := index.visible[step.OperationID]; action != nil {
					action.Stage = step.Stage
				}
			} else if !pipeline.Background {
				// These are possible state dependencies, not resolved values.
				if len(cmd.Words) == 0 {
					if len(cmd.Assignments) > 0 {
						envFrom = step.OperationID
					}
				} else {
					name := strings.ToLower(projectWord(script.Shell, cmd.Words[0]).text)
					switch name {
					case "cd", "chdir", "pushd", "popd", "set-location", "push-location", "pop-location", "sl":
						cwdFrom = step.OperationID
					case "export", "unset", "set", "setenv", "unsetenv", "set-variable", "remove-variable", "set-item", "remove-item", "source", ".":
						envFrom = step.OperationID
					default:
						if script.Shell == ast.PowerShell && strings.HasPrefix(name, "$env:") {
							envFrom = step.OperationID
						}
					}
				}
			}
			index.steps[cmd] = step
		}
		previous = id
	}
}

// DescribeBlock keeps the affected operation visible even when it is beyond
// the bounded review evidence. Never infer a blocker for a call-wide failure.
func (a *shellAnalysis) DescribeBlock(block *agent.ExecutionBlock) *agent.ExecutionBlock {
	if len(a.segments) == 0 || block.Executed {
		return block
	}
	out := *block
	plan := &agent.ShellRecovery{Total: len(a.segments), Truncated: len(a.segments) > maxShellEvidence}
	if block.OperationID != "" {
		for _, seg := range a.segments {
			if seg.id == block.OperationID {
				plan.Segment = seg.step.Segment
				out.Start, out.End = seg.step.Start, seg.step.End
				break
			}
		}
	}
	first := max(0, min(plan.Segment-1-maxShellEvidence/2, plan.Total-maxShellEvidence))
	for _, seg := range a.segments[first:min(first+maxShellEvidence, plan.Total)] {
		plan.Steps = append(plan.Steps, seg.step)
	}
	out.Plan = plan
	return &out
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
	value, ok := word.StaticValue(dialect)
	if !ok {
		value = word.Raw
	}
	return shellWord{text: value, start: word.Offset, end: word.End, dynamic: !ok}
}

const maxShellEvidence = 16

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
	Segment        int      `json:"segment,omitempty"`
	Stage          int      `json:"stage,omitempty"`
	Connector      string   `json:"connector,omitempty"`
	Operator       string   `json:"operator,omitempty"`
	DynamicCommand bool     `json:"dynamicCommand,omitempty"`
	Scope          []string `json:"scope,omitempty"`
	Kind           string   `json:"kind"`
	Start          int      `json:"start"`
	End            int      `json:"end"`
	Dynamic        bool     `json:"dynamic,omitempty"`
}

func gitSubcommand(args []shellWord) []shellWord {
	for len(args) > 0 {
		switch args[0].text {
		case "-C":
			args = skipWrapperValue(args, 2)
		case "--no-pager", "--no-optional-locks":
			args = args[1:]
		default:
			return args
		}
	}
	return nil
}

// commandEffect identifies operations requiring separate, explicit consent.
func commandEffect(words []shellWord) string {
	if len(words) < 2 || words[0].dynamic {
		return ""
	}
	base := commandBase(words[0].text)
	args := words[1:]
	if base == "git" {
		args = gitSubcommand(args)
	}
	if len(args) == 0 || args[0].dynamic {
		return ""
	}
	effect := base + " " + args[0].text
	switch effect {
	case "git push", "git add", "git commit", "git rebase", "npm publish", "pnpm publish", "yarn publish", "cargo publish":
		fields := wordTexts(args)
		if segmentContains(fields, 1, "--dry-run") {
			return ""
		}
		if effect == "git push" && (segmentHasFlag(fields, 1, 'f', "--force") || segmentHasFlag(fields, 1, 0, "--force-with-lease")) {
			return "git force push"
		}
		return effect
	}
	return ""
}
