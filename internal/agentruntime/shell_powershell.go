package agentruntime

import (
	"strings"

	ast "github.com/startvibecoding/mothx-ast"
)

// Only the top-level pipeline can establish a known input type. A filter
// predicate is data for its owning cmdlet, never an executable command name.
type powerShellElement uint8

const (
	psExpression powerShellElement = iota + 1
	psRead
	psPredicate
)

// Mark the verified read prefix. The ordinary command walk still visits
// every stage and nested operation, including any unrecognized suffix.
func markPowerShellReads(commands []ast.Command, blocks map[ast.Span]*ast.Nested, elements map[*ast.Command]powerShellElement) {
	if len(commands) < 2 {
		return
	}
	var source string
	for i := range commands {
		cmd := &commands[i]
		if len(cmd.Words) == 0 || cmd.Invocation != "" || len(cmd.Redirects) != 0 || elements[cmd] == psExpression {
			return
		}
		name := strings.ToLower(cmd.Words[0].Raw)
		args := cmd.Words[1:]
		switch {
		case i == 0:
			switch name {
			case "get-content", "get-childitem", "get-item":
			default:
				return
			}
			var projected []shellWord
			for _, arg := range args {
				projected = append(projected, projectWord(ast.PowerShell, arg))
			}
			if hasDynamicWord(projected) || !simplePowerShellRead(projected) {
				return
			}
			source = name
		case name == "select-string" && source == "get-content":
			if !powerShellStringFilter(args) {
				return
			}
			source = "select-string"
		case name == "where-object" && (source == "get-childitem" || source == "get-item"):
			if len(args) == 2 && strings.EqualFold(args[0].Raw, "-FilterScript") {
				args = args[1:]
			}
			if len(args) != 1 {
				return
			}
			filter := powerShellPredicate(blocks[args[0].Range()])
			if filter == nil || elements[filter] != psExpression {
				return
			}
			elements[filter] = psPredicate
		case name == "select-object" && (source == "get-childitem" || source == "get-item"):
			if len(args) == 2 && strings.EqualFold(args[0].Raw, "-Property") {
				args = args[1:]
			}
			if len(args) != 1 || !powerShellFileProperty(args[0].Raw) {
				return
			}
			source = "select-object"
		default:
			return
		}
		elements[cmd] = psRead
	}
}

func powerShellFileProperty(name string) bool {
	switch strings.ToLower(name) {
	case "name", "fullname", "extension", "length", "lastwritetime":
		return true
	}
	return false
}

func powerShellPredicate(block *ast.Nested) *ast.Command {
	if block == nil || len(block.Body.Pipelines) != 1 {
		return nil
	}
	line := &block.Body.Pipelines[0]
	if len(line.Commands) != 1 || line.Background {
		return nil
	}
	cmd := &line.Commands[0]
	w := cmd.Words
	if len(w) != 3 || cmd.Invocation != "" || len(cmd.Redirects) != 0 || len(w[0].Parameters) != 1 || w[0].Parameters[0].Name != "_" {
		return nil
	}
	property, direct := strings.CutPrefix(w[0].Raw, "$_.")
	if !direct || !powerShellFileProperty(property) || !strings.EqualFold(w[1].Raw, "-eq") && !strings.EqualFold(w[1].Raw, "-ne") {
		return nil
	}
	if _, literal := w[2].StaticValue(ast.PowerShell); !literal || !strings.HasPrefix(w[2].Raw, "'") && !strings.HasPrefix(w[2].Raw, "\"") {
		return nil
	}
	return cmd
}

// Only the input stream supplies content. Reject additional paths, dynamic
// patterns, unknown options and script blocks.
func powerShellStringFilter(args []ast.Word) bool {
	pattern := false
	for i := 0; i < len(args); i++ {
		switch strings.ToLower(args[i].Raw) {
		case "-simplematch", "-casesensitive", "-quiet":
			continue
		case "-pattern":
			i++
			if i == len(args) {
				return false
			}
		}
		value, ok := args[i].StaticValue(ast.PowerShell)
		if !ok || pattern || strings.HasPrefix(value, "-") {
			return false
		}
		pattern = true
	}
	return pattern
}
