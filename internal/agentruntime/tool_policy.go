package agentruntime

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/sandbox"
)

// CommandRisk is the unattended-execution risk assigned to a bash command.
type CommandRisk string

var literalShellToken = regexp.MustCompile(`^([ \t]+|&&|\|\||[;|\n]|'[^']*'|"[^"$\x60\\]*"|[^ \t\r\n;&|<>\x60$(){}\\'"#]+)`)

func literalCommands(command string, blacklist []string) [][]string {
	var commands [][]string
	segment := command
	var fields []string
	var word strings.Builder
	inWord := false
	for command != "" {
		token := literalShellToken.FindString(command)
		if token == "" {
			return nil
		}
		command = command[len(token):]
		switch token[0] {
		case ' ', '\t', '\n', ';', '|', '&':
			if inWord {
				fields = append(fields, word.String())
				word.Reset()
				inWord = false
			}
			if token[0] == '\t' || token[0] == ' ' {
				continue
			}
			if len(fields) == 0 {
				if token == "\n" {
					segment = command
					continue
				}
				return nil
			}
			raw := strings.TrimSpace(segment[:len(segment)-len(token)-len(command)])
			if blacklistedSegment(raw, fields, blacklist) {
				return nil
			}
			commands = append(commands, fields)
			segment = command
			fields = nil
		default:
			if token[0] == '\'' || token[0] == '"' {
				token = token[1 : len(token)-1]
			} else if strings.ContainsAny(token, "*?[") {
				return nil
			}
			word.WriteString(token)
			inWord = true
		}
	}
	if inWord {
		fields = append(fields, word.String())
	}
	if len(fields) == 0 || blacklistedSegment(strings.TrimSpace(segment), fields, blacklist) {
		return nil
	}
	return append(commands, fields)
}

func blacklistedSegment(raw string, fields, blacklist []string) bool {
	if len(blacklist) == 0 {
		return false
	}
	normalized := strings.Join(fields, " ")
	for _, prefix := range blacklist {
		if strings.HasPrefix(raw, prefix) || strings.HasPrefix(normalized, prefix) {
			return true
		}
	}
	return false
}

func sandboxBashApproval(command string, backend sandbox.Sandbox, blacklist []string) agent.BashDecision {
	ask := agent.BashDecision{Required: true, Decided: true}
	commands := literalCommands(command, blacklist)
	if len(commands) == 0 {
		return ask
	}
	isolated := backend != nil && backend.Level() != sandbox.LevelNone
	protection, reportsGitProtection := backend.(interface{ GitWriteProtected() bool })
	gitProtected := !reportsGitProtection || protection.GitWriteProtected()
	gitAccess := false
	required := false
	unknown := false
	for _, fields := range commands {
		if fields[0] == "git" {
			if gitInspection(fields) {
				if isolated && !reportsGitProtection {
					gitAccess = true
					continue
				}
				continue
			}
			required = true
			if isolated && (gitProtected && reportsGitProtection || !reportsGitProtection) {
				gitAccess = true
			}
			continue
		}
		segmentRequired, known := commandApproval(fields)
		if segmentRequired || containsHighRiskBash(strings.Join(fields, " ")) {
			required = true
		}
		if !known {
			if len(commands) > 1 || strings.ContainsAny(command, "\"'") {
				required = true
			} else {
				unknown = true
			}
		}
	}
	if !isolated {
		if required || containsHighRiskBash(command) {
			return ask
		}
		return agent.BashDecision{}
	}
	if gitAccess {
		return agent.BashDecision{Required: required, Decided: true, GitAccess: true}
	}
	if required {
		return ask
	}
	if unknown {
		return agent.BashDecision{}
	}
	return agent.BashDecision{Decided: true}
}

func commandApproval(fields []string) (required, known bool) {
	switch fields[0] {
	case "ls", "pwd", "cat", "head", "tail", "wc", "grep", "whoami", "cd", "echo", "printf",
		"which", "type", "uname", "stat", "du", "df", "tree", "dirname", "basename",
		"realpath", "readlink", "nl", "cut", "uniq", "tr", "true", "false", "gofmt", "pytest":
		return false, true
	case "command":
		return len(fields) < 3 || fields[1] != "-v" && fields[1] != "-V", true
	case "sort", "diff":
		for _, argument := range fields[1:] {
			if strings.HasPrefix(argument, "--") || strings.HasPrefix(argument, "-") && strings.ContainsAny(argument, "oP") {
				return true, true
			}
		}
		return false, true
	case "sed":
		if len(fields) < 3 || fields[1] != "-n" || !sedPrintRange.MatchString(fields[2]) {
			return true, true
		}
		for _, argument := range fields[3:] {
			if strings.HasPrefix(argument, "-") {
				return true, true
			}
		}
		return false, true
	case "find":
		for _, argument := range fields[1:] {
			switch argument {
			case "-delete", "-exec", "-execdir", "-ok", "-okdir", "-fprint", "-fprint0", "-fprintf", "-fls":
				return true, true
			}
		}
		return false, true
	case "rg":
		for _, argument := range fields[1:] {
			if strings.HasPrefix(argument, "--pre") || strings.HasPrefix(argument, "--hostname-bin") {
				return true, true
			}
		}
		return false, true
	case "go", "cargo", "npm", "yarn", "pnpm", "make":
		return !routineBuildCommand(fields), true
	case "git":
		return !gitInspection(fields), true
	}
	return false, false
}

var sedPrintRange = regexp.MustCompile(`^[0-9]+(,([0-9]+|\$))?p$`)

func gitInspection(fields []string) bool {
	for len(fields) > 1 {
		switch fields[1] {
		case "-C":
			if len(fields) < 4 {
				return false
			}
			fields = fields[2:]
		case "--no-pager", "--no-optional-locks":
			fields = fields[1:]
		case "branch":
			return len(fields) == 2 || len(fields) == 3 && fields[2] == "--show-current"
		case "status", "diff", "log", "show", "ls-files", "ls-tree", "rev-parse", "grep", "blame", "diff-tree":
			for _, argument := range fields[2:] {
				if strings.HasPrefix(argument, "--output") || strings.HasPrefix(argument, "--ext-diff") ||
					strings.HasPrefix(argument, "--textconv") || strings.HasPrefix(argument, "--open-files-in-pager") || strings.HasPrefix(argument, "-O") {
					return false
				}
			}
			return true
		default:
			return false
		}
	}
	return false
}

func routineBuildCommand(fields []string) bool {
	if len(fields) < 2 {
		return false
	}
	switch fields[0] {
	case "go":
		if fields[1] == "env" {
			for _, argument := range fields[2:] {
				if strings.HasPrefix(argument, "-") && argument != "-json" {
					return false
				}
			}
			return true
		}
		if !slices.Contains([]string{"test", "build", "vet", "list", "fmt", "version"}, fields[1]) {
			return false
		}
		for index := 2; index < len(fields); index++ {
			argument := fields[index]
			flag, _, assigned := strings.Cut(argument, "=")
			switch flag {
			case "-run", "-count", "-timeout", "-parallel", "-p", "-tags", "-bench", "-benchtime", "-skip", "-shuffle":
				if !assigned {
					index++
					if index >= len(fields) || strings.HasPrefix(fields[index], "-") {
						return false
					}
				}
				continue
			case ".", "-v", "-race", "-short", "-json", "-cover", "-failfast", "-trimpath":
				continue
			}
			if !strings.HasPrefix(argument, "./") || strings.Contains(argument, "/../") || strings.HasSuffix(argument, "/..") {
				return false
			}
		}
		return true
	case "npm", "yarn", "pnpm":
		if fields[1] == "run" {
			fields = fields[1:]
		}
		if len(fields) == 2 && fields[1] == "typecheck" {
			return true
		}
	case "cargo":
		if slices.Equal(fields[1:], []string{"fmt", "--check"}) || slices.Equal(fields[1:], []string{"clippy"}) {
			return true
		}
	case "make":
	default:
		return false
	}
	if len(fields) != 2 {
		return false
	}
	switch fields[1] {
	case "build", "test", "check", "lint":
		return true
	}
	return false
}

const (
	CommandRiskLow    CommandRisk = "low"
	CommandRiskMedium CommandRisk = "medium"
	CommandRiskHigh   CommandRisk = "high"
)

// ToolCallPolicyDecision is the source policy result for one tool call.
type ToolCallPolicyDecision struct {
	Block  bool
	Reason string
}

// RequiresHardCommandGuard reports whether high-risk bash commands must be
// blocked for this source. Interactive sources keep approval semantics, while
// channel-forced and unattended sources (cron, CLI, unknown/derived) cannot ask
// a human and therefore apply the hard guard.
func (p ExecutionPolicy) RequiresHardCommandGuard() bool {
	switch p.Source {
	case SourceWeChat, SourceFeishu, SourceCron, SourceCLI, SourceUnknown:
		return true
	default:
		return false
	}
}

// EvaluateToolCall applies non-overridable source policy before approval. A
// forced mode controls agent behavior only; it never disables this guard.
func (p ExecutionPolicy) EvaluateToolCall(toolName string, args map[string]any) ToolCallPolicyDecision {
	if !p.RequiresHardCommandGuard() || toolName != "bash" {
		return ToolCallPolicyDecision{}
	}
	command, _ := args["command"].(string)
	if ClassifyBashCommand(command) != CommandRiskHigh {
		return ToolCallPolicyDecision{}
	}
	return ToolCallPolicyDecision{
		Block:  true,
		Reason: "execution policy blocked high risk bash command",
	}
}

// ClassifyBashCommand classifies command risk for unattended execution. High
// risk detection tokenizes shell control operators and executable paths so
// quoting, compound commands, and common flag variants cannot bypass it.
func ClassifyBashCommand(command string) CommandRisk {
	command = strings.TrimSpace(command)
	if containsHighRiskBash(command) {
		return CommandRiskHigh
	}

	mediumRiskPrefixes := []string{
		"mv ", "cp -r",
		"git push", "git reset --hard", "git clean",
		"npm publish", "go install",
		"apt ", "yum ", "brew ", "pip install",
		"docker ", "kubectl ",
		"curl ", "wget ",
		"ssh ", "scp ",
	}
	for _, prefix := range mediumRiskPrefixes {
		if strings.HasPrefix(command, prefix) {
			return CommandRiskMedium
		}
	}

	lowRiskPrefixes := []string{
		"go ", "make ", "npm ", "yarn ", "node ",
		"python ", "pip ",
		"git status", "git log", "git diff", "git branch",
		"ls", "cat ", "head ", "tail ", "wc ",
		"echo ", "printf ",
		"grep ", "find ", "which ", "type ",
		"cd ", "pwd", "env", "printenv",
	}
	for _, prefix := range lowRiskPrefixes {
		if strings.HasPrefix(command, prefix) {
			return CommandRiskLow
		}
	}

	return CommandRiskMedium
}

func containsHighRiskBash(command string) bool {
	tokens := bashRiskTokens(command)
	for i, token := range tokens {
		base := executableBase(token)
		switch {
		case base == "rm":
			if segmentHasFlag(tokens, i+1, 'r', "--recursive") || segmentHasFlag(tokens, i+1, 'R', "--recursive") {
				return true
			}
		case base == "dd", base == "shred", strings.HasPrefix(base, "mkfs"):
			return true
		case base == "chmod":
			if segmentContains(tokens, i+1, "777") || segmentHasFlag(tokens, i+1, 'R', "--recursive") {
				return true
			}
		case base == "chown":
			if segmentHasFlag(tokens, i+1, 'R', "--recursive") {
				return true
			}
		case base == "sudo", base == "su", base == "shutdown", base == "reboot", base == "halt":
			return true
		case base == "killall":
			return true
		case base == "kill":
			if segmentContains(tokens, i+1, "-9", "--signal=KILL", "--signal=9") {
				return true
			}
		case base == "eval", base == "exec":
			return true
		case isShellExecutable(base):
			if segmentHasFlag(tokens, i+1, 'c', "--command") {
				return true
			}
		case isInlineInterpreter(base):
			if segmentHasFlag(tokens, i+1, 'c', "--command") || segmentHasFlag(tokens, i+1, 'e', "--eval") {
				return true
			}
		case base == "git":
			if segmentContainsSequence(tokens, i+1, "reset", "--hard") || segmentContainsForcedGitClean(tokens, i+1) {
				return true
			}
		case base == "find":
			if segmentContains(tokens, i+1, "-delete") {
				return true
			}
		}

		if token == ">" && i+1 < len(tokens) && strings.HasPrefix(tokens[i+1], "/dev/") {
			return true
		}
		if token == "|" && i+1 < len(tokens) && isShellExecutable(executableBase(tokens[i+1])) {
			return true
		}
	}
	return false
}

func bashRiskTokens(command string) []string {
	command = strings.NewReplacer(
		"&&", " && ", "||", " || ", ">>", " >> ", "<<", " << ",
		";", " ; ", "|", " | ", "&", " & ", ">", " > ", "<", " < ",
		"(", " ( ", ")", " ) ", "{", " { ", "}", " } ", "`", " ` ",
		"\n", " ; ", "\r", " ; ",
	).Replace(command)
	command = strings.Map(func(char rune) rune {
		switch char {
		case '\'', '"', '\\':
			return -1
		default:
			return char
		}
	}, command)
	return strings.Fields(command)
}

func executableBase(token string) string {
	return path.Base(strings.TrimSpace(token))
}

func isShellExecutable(base string) bool {
	switch base {
	case "sh", "bash", "dash", "zsh", "ksh", "fish":
		return true
	default:
		return false
	}
}

func isInlineInterpreter(base string) bool {
	switch base {
	case "python", "python2", "python3", "node", "perl", "ruby", "php", "pwsh", "powershell":
		return true
	default:
		return false
	}
}

func isShellBoundary(token string) bool {
	switch token {
	case ";", "&&", "||", "|", "&", "(", ")", "{", "}", "`", ">", ">>", "<", "<<":
		return true
	default:
		return false
	}
}

func segmentEnd(tokens []string, start int) int {
	end := start
	for end < len(tokens) && !isShellBoundary(tokens[end]) {
		end++
	}
	return end
}

func segmentContains(tokens []string, start int, values ...string) bool {
	end := segmentEnd(tokens, start)
	for _, token := range tokens[start:end] {
		for _, value := range values {
			if token == value {
				return true
			}
		}
	}
	return false
}

func segmentHasFlag(tokens []string, start int, shortFlag rune, longFlag string) bool {
	end := segmentEnd(tokens, start)
	for _, token := range tokens[start:end] {
		if token == longFlag || strings.HasPrefix(token, longFlag+"=") {
			return true
		}
		if strings.HasPrefix(token, "-") && !strings.HasPrefix(token, "--") && strings.ContainsRune(token[1:], shortFlag) {
			return true
		}
	}
	return false
}

func segmentContainsSequence(tokens []string, start int, first, second string) bool {
	end := segmentEnd(tokens, start)
	firstSeen := false
	for _, token := range tokens[start:end] {
		if token == first {
			firstSeen = true
			continue
		}
		if firstSeen && token == second {
			return true
		}
	}
	return false
}

func segmentContainsForcedGitClean(tokens []string, start int) bool {
	end := segmentEnd(tokens, start)
	cleanSeen := false
	for _, token := range tokens[start:end] {
		if token == "clean" {
			cleanSeen = true
			continue
		}
		if cleanSeen && strings.HasPrefix(token, "-") && strings.Contains(token, "f") {
			return true
		}
	}
	return false
}

func beforeToolCallForPolicy(policy ExecutionPolicy, adapterHook func(agent.BeforeToolCallContext) *agent.ToolCallBlockResult) func(agent.BeforeToolCallContext) *agent.ToolCallBlockResult {
	if !policy.RequiresHardCommandGuard() && adapterHook == nil {
		return nil
	}
	return func(ctx agent.BeforeToolCallContext) *agent.ToolCallBlockResult {
		args, _ := ctx.Args.(map[string]any)
		decision := policy.EvaluateToolCall(ctx.ToolCall.Name, args)
		if decision.Block {
			return &agent.ToolCallBlockResult{Block: true, Reason: decision.Reason}
		}
		if adapterHook != nil {
			return adapterHook(ctx)
		}
		return nil
	}
}
