package agentruntime

import (
	"path/filepath"
	"strings"

	ast "github.com/startvibecoding/mothx-ast"
)

// Check each stage against the full AST. A later stage or a separate command
// can still require review, including beyond the review payload limit.
func routineDialectStep(tree *ast.Script, cmd *ast.Command, scope []string, words []shellWord, seg *shellSegment) bool {
	if len(words) == 0 || hasDynamicWord(words) {
		return false
	}
	name, args := words[0].text, words[1:]
	if len(seg.redirects) > 0 {
		return !seg.scoped && !seg.piped && len(seg.redirects) == 1 &&
			routineOutput(tree.Shell, words, cmd.Redirects[0].Operator, seg.redirects[0].word)
	}
	if len(scope) == 1 && scope[0] == "pipeline" && tree.Shell != ast.PowerShell {
		if seg.piped {
			return name == "grep" && grepStreamFilter(args)
		}
		return name == "cat" && routineReadPaths(tree.Shell, args)
	}
	return !seg.scoped && !seg.piped && routineDirectoryListing(tree, cmd, name, args)
}

// Lexical checks only. The execution host's sandbox enforces actual path
// access, including links, protected files and the configured workspace.
func routineRelativePath(dialect ast.Shell, value string) bool {
	if dialect == ast.PowerShell {
		value = strings.ReplaceAll(value, `\`, "/")
	}
	value = strings.TrimPrefix(value, "./")
	if !filepath.IsLocal(value) || strings.ContainsAny(value, "\\:*?[]<>|\r\n") || strings.HasPrefix(value, "~") {
		return false
	}
	for part := range strings.SplitSeq(value, "/") {
		if part == "" || part[0] == '.' || strings.TrimSpace(part) != part || strings.HasSuffix(part, ".") {
			return false
		}
	}
	return true
}

func routineOutput(dialect ast.Shell, words []shellWord, operator string, target shellWord) bool {
	switch operator {
	case ">", ">>", "1>", "1>>", "2>", "2>>":
	default:
		return false
	}
	if target.dynamic || !routineRelativePath(dialect, target.text) || !routineDialectCommand(dialect, words) {
		return false
	}
	switch words[0].text {
	case "go":
		if len(words) < 2 {
			return false
		}
		switch words[1].text {
		case "test", "build", "vet", "list", "version":
			return true
		}
	case "echo", "pwd", "write-output", "get-location":
		return true
	}
	return false
}

func routineReadPaths(dialect ast.Shell, args []shellWord) bool {
	if len(args) > 0 && args[0].text == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		return false
	}
	for _, arg := range args {
		if strings.HasPrefix(arg.text, "-") || !routineRelativePath(dialect, arg.text) {
			return false
		}
	}
	return true
}

// Only stdin supplies content. File operands and options that consume
// another value need their own assessment.
func grepStreamFilter(args []shellWord) bool {
	for i, arg := range args {
		if arg.text == "--" {
			return i+2 == len(args)
		}
		if !strings.HasPrefix(arg.text, "-") || arg.text == "-" {
			return i+1 == len(args)
		}
		if strings.Trim(arg.text[1:], "EFGicnqsvwx") != "" {
			return false
		}
	}
	return false
}

// Limit the changed working directory to a single listing after a successful
// change. No other command can inherit it in this invocation.
func routineDirectoryListing(tree *ast.Script, cmd *ast.Command, name string, args []shellWord) bool {
	if len(tree.Pipelines) != 2 {
		return false
	}
	first, next := &tree.Pipelines[0], &tree.Pipelines[1]
	if len(first.Commands) != 1 || &first.Commands[0] != cmd || next.Connector != "&&" || len(next.Commands) != 1 || next.Background {
		return false
	}
	list := &next.Commands[0]
	if len(list.Words) == 0 || list.Invocation != "" || len(list.Redirects) != 0 || len(list.Assignments) != 0 {
		return false
	}
	if tree.Shell == ast.PowerShell {
		if name != "set-location" || !strings.EqualFold(list.Words[0].Raw, "get-childitem") {
			return false
		}
		if len(args) == 2 && (strings.EqualFold(args[0].text, "-path") || strings.EqualFold(args[0].text, "-literalpath")) {
			args = args[1:]
		}
		for _, word := range list.Words[1:] {
			switch strings.ToLower(word.Raw) {
			case "-name", "-file", "-directory", "-force", "-hidden":
			default:
				return false
			}
		}
	} else {
		if name != "cd" || list.Words[0].Raw != "ls" {
			return false
		}
		if len(args) == 2 && args[0].text == "--" {
			args = args[1:]
		}
		for _, word := range list.Words[1:] {
			if !strings.HasPrefix(word.Raw, "-") || strings.Trim(word.Raw[1:], "ahlAFdRrt1") != "" {
				return false
			}
		}
	}
	if len(args) != 1 {
		return false
	}
	dir := strings.TrimSuffix(args[0].text, "/")
	if tree.Shell == ast.PowerShell {
		dir = strings.TrimSuffix(dir, `\`)
	}
	return !strings.HasPrefix(dir, "-") && dir != "+" && routineRelativePath(tree.Shell, dir)
}
