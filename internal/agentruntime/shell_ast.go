package agentruntime

import (
	"errors"
	"strings"

	ast "github.com/startvibecoding/mothx-ast"
)

// parseShellSegments is shared by the command guard, approval and inspection.
// The legacy projection remains for syntax outside the flat command subset.
func parseShellSegments(source string) ([]shellSegment, bool) {
	return shellSegmentsFor(source, "bash")
}

func shellSegmentsFor(source, dialect string) ([]shellSegment, bool) {
	switch ast.Shell(dialect) {
	case ast.Bash, ast.Sh, ast.Ash, ast.Zsh:
		tree, err := ast.Parse(ast.Shell(dialect), source)
		if err == nil {
			if segments, ok := flatShellSegments(source, tree); ok {
				return segments, true
			}
		} else {
			var diagnostic *ast.ParseError
			if errors.As(err, &diagnostic) {
				switch diagnostic.Code {
				case ast.ErrLimit, ast.ErrDepth, ast.ErrNUL, ast.ErrEncoding:
					return nil, false
				}
			}
		}
	}
	return legacyShellSegments(source)
}

// Only project commands whose raw ranges and argument boundaries are exact.
// Preserve the original source for prefix matching and numbered review segments.
func flatShellSegments(source string, tree *ast.Script) ([]shellSegment, bool) {
	if strings.ContainsAny(source, "#\\\r") {
		return nil, false
	}
	var segments []shellSegment
	for _, pipeline := range tree.Pipelines {
		for index, cmd := range pipeline.Commands {
			if len(cmd.Words) == 0 || len(cmd.Assignments) > 0 || len(cmd.Redirects) > 0 || cmd.Control != nil || cmd.Subshell != nil || cmd.Arithmetic != nil {
				return nil, false
			}
			segment := shellSegment{raw: source[cmd.Offset:cmd.End], piped: index > 0}
			for _, word := range cmd.Words {
				if word.Dynamic {
					return nil, false
				}
				value, ok := staticShellWord(tree.Shell, word)
				if !ok {
					return nil, false
				}
				segment.words = append(segment.words, shellWord{text: value})
			}
			segments = append(segments, segment)
		}
	}
	return segments, true
}

// v0.0.1 exposes raw words. Use the library's quote removal when available
// and keep the existing decoder for quoted words until the module upgrade.
func staticShellWord(shell ast.Shell, word ast.Word) (string, bool) {
	if literal, ok := any(word).(interface {
		StaticValue(ast.Shell) (string, bool)
	}); ok {
		return literal.StaticValue(shell)
	}
	if !strings.ContainsAny(word.Raw, "'\"") {
		return word.Raw, true
	}
	parsed, end, ok := parseShellWord(word.Raw, 0)
	return parsed.text, ok && end == len(word.Raw) && !parsed.dynamic
}

type shellEvidence struct {
	Dialect    string        `json:"dialect"`
	Actions    []shellAction `json:"actions,omitempty"`
	Diagnostic string        `json:"diagnostic,omitempty"`
	Truncated  bool          `json:"truncated,omitempty"`
}

type shellAction struct {
	Kind    string `json:"kind"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
	Dynamic bool   `json:"dynamic,omitempty"`
}

// Keep user-controlled word values and parser error context out of metadata.
func reviewShellEvidence(source, dialect string) *shellEvidence {
	evidence := &shellEvidence{Dialect: dialect}
	tree, err := ast.Parse(ast.Shell(dialect), source)
	if err != nil {
		var diagnostic *ast.ParseError
		evidence.Diagnostic = "unknown"
		if errors.As(err, &diagnostic) {
			evidence.Diagnostic = string(diagnostic.Code)
		}
		return evidence
	}
	stop := errors.New("review action limit")
	_ = ast.Walk(tree, func(node ast.Node) error {
		span := node.Range()
		action := shellAction{Start: span.Offset, End: span.End}
		switch n := node.(type) {
		case *ast.Command:
			if len(n.Words) == 0 {
				return nil
			}
			action.Kind = "command"
			for _, word := range n.Words {
				action.Dynamic = action.Dynamic || word.Dynamic
			}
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
			if len(n.Commands) < 2 {
				return nil
			}
			action.Kind = "pipeline"
		default:
			return nil
		}
		if len(evidence.Actions) == 16 {
			evidence.Truncated = true
			return stop
		}
		evidence.Actions = append(evidence.Actions, action)
		return nil
	})
	return evidence
}
