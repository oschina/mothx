package agentruntime

import (
	"errors"
	"slices"
	"strings"

	ast "github.com/startvibecoding/mothx-ast"
)

// parseShellSegments is shared by the command guard, approval and inspection.
func parseShellSegments(source string) ([]shellSegment, bool) {
	return shellSegmentsFor(source, "bash")
}

func shellSegmentsFor(source, dialect string) ([]shellSegment, bool) {
	return analyzeShell(source, dialect, nil)
}

// Review navigation, inspection targets and evidence share one parse.
func analyzeShell(source, dialect string, evidence *shellEvidence) ([]shellSegment, bool) {
	tree, err := ast.Parse(ast.Shell(dialect), source)
	if evidence != nil {
		evidence.Dialect = dialect
	}
	if err != nil {
		var diagnostic *ast.ParseError
		code := ast.ErrorCode("unknown")
		if errors.As(err, &diagnostic) {
			code = diagnostic.Code
		}
		if evidence != nil {
			evidence.Diagnostic = string(code)
		}
		return nil, false
	}
	var segments []shellSegment
	var piped = make(map[*ast.Command]bool)
	posix := tree.Shell != ast.Fish && tree.Shell != ast.PowerShell
	// Walk every potential operation even after the review display reaches its limit.
	err = tree.WalkScoped(func(node ast.Node, scope []string) error {
		if evidence != nil {
			evidence.collect(node, scope)
		}
		switch n := node.(type) {
		case *ast.Pipeline:
			for i := 1; i < len(n.Commands); i++ {
				piped[&n.Commands[i]] = true
			}
		case *ast.Command:
			if len(n.Words) == 0 && len(n.Assignments) == 0 && len(n.Redirects) == 0 && n.Arithmetic == nil {
				return nil
			}
			seg := shellSegment{raw: source[n.Offset:n.End], piped: piped[n], background: slices.Contains(scope, "background"), assigned: len(n.Assignments) > 0}
			seg.review = !posix || n.Arithmetic != nil || n.Control != nil || n.Subshell != nil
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
			for _, redirect := range n.Redirects {
				op := strings.TrimLeft(redirect.Operator, "0123456789")
				switch op {
				case ">", ">>", ">|", "<", "&>", "&>>", ">&", "<&":
				default:
					seg.review = true
				}
				target := projectWord(tree.Shell, redirect.Target)
				seg.redirects = append(seg.redirects, shellRedirect{word: target, output: op != "<" && op != "<&"})
			}
			segments = append(segments, seg)
		}
		return nil
	})
	if evidence != nil && len(segments) == 1 {
		seg := segments[0]
		evidence.literalOperands = posix && !seg.scoped && !seg.assigned && !seg.review && !hasDynamicWord(seg.words) && len(seg.redirects) == 0
	}
	return segments, err == nil
}

func projectWord(dialect ast.Shell, word ast.Word) shellWord {
	if value, ok := word.StaticValue(dialect); ok {
		return shellWord{text: value}
	}
	return shellWord{text: word.Raw, dynamic: true}
}

type shellEvidence struct {
	literalOperands bool
	Dialect         string        `json:"dialect"`
	Actions         []shellAction `json:"actions,omitempty"`
	Diagnostic      string        `json:"diagnostic,omitempty"`
	Truncated       bool          `json:"truncated,omitempty"`
}

type shellAction struct {
	Scope   []string `json:"scope,omitempty"`
	Kind    string   `json:"kind"`
	Start   int      `json:"start"`
	End     int      `json:"end"`
	Dynamic bool     `json:"dynamic,omitempty"`
}

// Keep user-controlled word values and parser error context out of metadata.
func (evidence *shellEvidence) collect(node ast.Node, scope []string) {
	if evidence.Truncated {
		return
	}
	span := node.Range()
	action := shellAction{Scope: scope, Start: span.Offset, End: span.End}
	switch n := node.(type) {
	case *ast.Command:
		if len(n.Words) == 0 {
			return
		}
		action.Kind = "command"
		for _, word := range n.Words {
			action.Dynamic = action.Dynamic || word.Dynamic
		}
	case *ast.Parameter:
		action.Kind = "parameter"
		action.Dynamic = true
	case *ast.Control:
		action.Kind = n.Kind
	case *ast.Nested:
		action.Kind = "nested"
	case *ast.Assignment:
		action.Kind = "assignment"
		action.Dynamic = n.Value.Dynamic
	case *ast.Redirect:
		action.Kind = "redirect"
		action.Dynamic = n.Target.Dynamic || n.HereDoc != nil && n.HereDoc.Dynamic
	case *ast.Arithmetic:
		action.Kind = "arithmetic"
		action.Dynamic = true
	case *ast.Pipeline:
		if len(n.Commands) < 2 && !n.Background {
			return
		}
		action.Kind = "pipeline"
		if n.Background {
			action.Kind = "background"
		}
	default:
		return
	}
	if len(evidence.Actions) == 16 {
		evidence.Truncated = true
		return
	}
	evidence.Actions = append(evidence.Actions, action)
}
