package agentruntime

import (
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/tools"
)

// CommandRisk is the unattended-execution risk assigned to a bash command.
type CommandRisk string

type shellWord struct {
	text       string
	start, end int
	dynamic    bool
}

type shellRedirect struct {
	word    shellWord
	output  bool
	hereDoc *string
}

type shellSegment struct {
	step       agent.ShellStep
	normalized []shellWord
	known      bool
	id         string
	effect     string
	raw        string
	words      []shellWord
	redirects  []shellRedirect
	piped      bool
	inputID    string // Direct upstream operation, when it supplies input.
	xargs      bool
	background bool
	scoped     bool
	review     bool
	assigned   bool
}

func isShellNameStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isShellNameChar(c byte) bool {
	return isShellNameStart(c) || c >= '0' && c <= '9'
}

func wordTexts(words []shellWord) []string {
	out := make([]string, len(words))
	for i, word := range words {
		out[i] = word.text
	}
	return out
}

func hasDynamicWord(words []shellWord) bool {
	for _, word := range words {
		if word.dynamic {
			return true
		}
	}
	return false
}

func isShellAssignment(text string) bool {
	index := strings.IndexByte(text, '=')
	if index <= 0 {
		return false
	}
	for i := 0; i < index; i++ {
		c := text[i]
		if i == 0 {
			if !isShellNameStart(c) {
				return false
			}
			continue
		}
		if !isShellNameChar(c) {
			return false
		}
	}
	return true
}

func commandBase(token string) string {
	base := path.Base(strings.TrimSpace(token))
	if strings.HasSuffix(strings.ToLower(base), ".exe") {
		base = base[:len(base)-4]
	}
	return base
}

func skipWrapperValue(words []shellWord, count int) []shellWord {
	if count >= len(words) {
		return nil
	}
	return words[count:]
}

// The AST already separates assignments and control syntax from executable words.
// Unwrap transparent command wrappers, retaining review for ambiguous forms.
func (seg *shellSegment) normalizeShellCommand() ([]shellWord, bool) {
	words := seg.words
	for len(words) > 0 && !words[0].dynamic {
		switch commandBase(words[0].text) {
		case "env":
			rest := words[1:]
			for len(rest) > 0 && !rest[0].dynamic {
				arg := rest[0].text
				if arg == "--" {
					rest = rest[1:]
					break
				}
				if strings.HasPrefix(arg, "-S") || arg == "--split-string" || strings.HasPrefix(arg, "--split-string=") {
					return nil, false
				}
				if arg == "-u" || arg == "--unset" || arg == "-C" || arg == "--chdir" {
					rest = skipWrapperValue(rest, 2)
					continue
				}
				if strings.HasPrefix(arg, "-") && arg != "-" {
					rest = rest[1:]
					continue
				}
				if isShellAssignment(arg) {
					rest = rest[1:]
					continue
				}
				break
			}
			if len(rest) == 0 {
				return nil, true
			}
			words = rest
		case "command":
			if len(words) > 1 && !words[1].dynamic && (words[1].text == "-v" || words[1].text == "-V") {
				return words, true
			}
			rest := words[1:]
			if len(rest) > 0 && rest[0].text == "-p" {
				rest = rest[1:]
			}
			if len(rest) > 0 && rest[0].text == "--" {
				rest = rest[1:]
			}
			if len(rest) == 0 {
				return nil, true
			}
			words = rest
		case "time":
			rest := words[1:]
			for len(rest) > 0 && !rest[0].dynamic {
				arg := rest[0].text
				if arg == "--" {
					rest = rest[1:]
					break
				}
				if arg == "-o" || arg == "--output" || arg == "-f" || arg == "--format" {
					rest = skipWrapperValue(rest, 2)
					continue
				}
				if strings.HasPrefix(arg, "--output=") || strings.HasPrefix(arg, "--format=") || arg == "-p" || arg == "-v" || arg == "-a" {
					rest = rest[1:]
					continue
				}
				break
			}
			if len(rest) == 0 {
				return nil, true
			}
			words = rest
		case "nohup", "setsid":
			rest := words[1:]
			for len(rest) > 0 && !rest[0].dynamic && strings.HasPrefix(rest[0].text, "-") {
				rest = rest[1:]
			}
			if len(rest) == 0 {
				return nil, true
			}
			words = rest
		case "nice":
			rest := words[1:]
			for len(rest) > 0 && !rest[0].dynamic {
				arg := rest[0].text
				if arg == "-n" || arg == "--adjustment" {
					rest = skipWrapperValue(rest, 2)
					continue
				}
				if strings.HasPrefix(arg, "-") && arg != "-" {
					rest = rest[1:]
					continue
				}
				break
			}
			if len(rest) == 0 {
				return nil, true
			}
			words = rest
		case "xargs":
			seg.xargs = true
			rest := words[1:]
			for len(rest) > 0 && !rest[0].dynamic {
				arg := rest[0].text
				if strings.HasPrefix(arg, "-a") || arg == "--arg-file" || strings.HasPrefix(arg, "--arg-file=") {
					seg.inputID = ""
				}
				if arg == "--" {
					rest = rest[1:]
					break
				}
				if arg == "-a" || arg == "-d" || arg == "-E" || arg == "-I" || arg == "-L" || arg == "-n" || arg == "-P" || arg == "-s" || arg == "-R" ||
					arg == "--arg-file" || arg == "--delimiter" || arg == "--eof" || arg == "--replace" || arg == "--max-lines" || arg == "--max-args" || arg == "--max-procs" || arg == "--max-chars" {
					rest = skipWrapperValue(rest, 2)
					continue
				}
				if strings.HasPrefix(arg, "-") && arg != "-" {
					rest = rest[1:]
					continue
				}
				break
			}
			if len(rest) == 0 {
				return nil, true
			}
			words = rest
		case "timeout":
			rest := words[1:]
			for len(rest) > 0 && !rest[0].dynamic {
				arg := rest[0].text
				if arg == "--" {
					rest = rest[1:]
					break
				}
				if arg == "-s" || arg == "--signal" || arg == "-k" || arg == "--kill-after" {
					rest = skipWrapperValue(rest, 2)
					continue
				}
				if strings.HasPrefix(arg, "-") && arg != "-" {
					rest = rest[1:]
					continue
				}
				break
			}
			if len(rest) < 2 {
				return nil, false
			}
			words = rest[1:]
		case "stdbuf":
			rest := words[1:]
			for len(rest) > 0 && !rest[0].dynamic {
				arg := rest[0].text
				if arg == "-i" || arg == "-o" || arg == "-e" || arg == "--input" || arg == "--output" || arg == "--error" {
					rest = skipWrapperValue(rest, 2)
					continue
				}
				if strings.HasPrefix(arg, "-") && arg != "-" {
					rest = rest[1:]
					continue
				}
				break
			}
			if len(rest) == 0 {
				return nil, true
			}
			words = rest
		case "flock":
			rest := words[1:]
			for len(rest) > 0 && !rest[0].dynamic {
				arg := rest[0].text
				if arg == "-c" || arg == "--command" || strings.HasPrefix(arg, "--command=") {
					return nil, false
				}
				if arg == "-E" || arg == "-w" || arg == "--conflict-exit-code" || arg == "--timeout" {
					rest = skipWrapperValue(rest, 2)
					continue
				}
				if strings.HasPrefix(arg, "-") && arg != "-" {
					rest = rest[1:]
					continue
				}
				break
			}
			if len(rest) < 2 {
				return nil, true
			}
			words = rest[1:]
		case "ionice":
			rest := words[1:]
			for len(rest) > 0 && !rest[0].dynamic {
				arg := rest[0].text
				if arg == "-c" || arg == "-n" || arg == "-p" || arg == "-P" || arg == "--class" || arg == "--classdata" {
					rest = skipWrapperValue(rest, 2)
					continue
				}
				if strings.HasPrefix(arg, "-") && arg != "-" {
					rest = rest[1:]
					continue
				}
				break
			}
			if len(rest) == 0 {
				return nil, true
			}
			words = rest
		default:
			return words, true
		}
	}
	return words, true
}

func blacklistedSegment(raw string, fields, blacklist []string, foldCase bool) bool {
	if len(blacklist) == 0 {
		return false
	}
	normalized := strings.Join(fields, " ")
	if foldCase {
		raw = strings.ToLower(raw)
		normalized = strings.ToLower(normalized)
	}
	for _, prefix := range blacklist {
		if foldCase {
			prefix = strings.ToLower(prefix)
		}
		if strings.HasPrefix(raw, prefix) || strings.HasPrefix(normalized, prefix) {
			return true
		}
	}
	return false
}

func dangerousDevRedirect(path string) bool {
	if !strings.HasPrefix(path, "/dev/") {
		return false
	}
	switch path {
	case "/dev/null", "/dev/stdout", "/dev/stderr", "/dev/tty", "/dev/zero", "/dev/random", "/dev/urandom", "/dev/full":
		return false
	}
	return !strings.HasPrefix(path, "/dev/fd/") && !strings.HasPrefix(path, "/dev/pts/")
}

func commandHighRisk(words []shellWord) bool {
	fields := wordTexts(words)
	if len(fields) == 0 {
		return false
	}
	base := commandBase(fields[0])
	switch {
	case base == "rm":
		return segmentHasFlag(fields, 1, 'f', "--force") || segmentHasFlag(fields, 1, 'r', "--recursive") || segmentHasFlag(fields, 1, 'R', "--recursive")
	case base == "trap":
		return len(fields) > 1 && fields[1] != "-l" && fields[1] != "-p"
	case base == "dd", base == "shred", strings.HasPrefix(base, "mkfs"):
		return true
	case base == "chmod":
		return segmentContains(fields, 1, "777") || segmentHasFlag(fields, 1, 'R', "--recursive")
	case base == "chown", base == "chgrp":
		return segmentHasFlag(fields, 1, 'R', "--recursive")
	case base == "sudo", base == "su", base == "doas", base == "shutdown", base == "reboot", base == "halt", base == "poweroff":
		return true
	case base == "killall":
		return true
	case base == "kill":
		return segmentContains(fields, 1, "-9", "--signal=KILL", "--signal=9")
	case base == "eval", base == "exec":
		return true
	case isShellExecutable(base):
		return segmentHasFlag(fields, 1, 'c', "--command")
	case isInlineInterpreter(base):
		return segmentHasFlag(fields, 1, 'c', "--command") || segmentHasFlag(fields, 1, 'e', "--eval") || base == "php" && segmentHasFlag(fields, 1, 'r', "--run")
	case base == "git":
		return segmentContainsSequence(fields, 1, "reset", "--hard") || segmentContainsForcedGitClean(fields, 1)
	case base == "find":
		// The AST already bounds the command. Grouping parentheses and
		// -exec terminators must not hide a later delete action.
		return slices.Contains(fields[1:], "-delete")
	}
	return false
}

// Review signals for literal scripts running with host networking. Filesystem
// access is still enforced by the sandbox, independently of this heuristic.
var scriptReviewSignal = regexp.MustCompile(`(?i)\b(?:` +
	`subprocess|shutil|ctypes|socket|requests|urllib|https?|httpx|aiohttp|ftplib|smtplib|paramiko|boto3|child_process|net|tls|dns|fetch|axios|websocket|send|upload|post|put|` +
	`delete|unlink|unlinkSync|remove|rmtree|rmdir|rmdirSync|rm|rmSync|rename|renameSync|chmod|chown|kill|system|popen|spawn|spawnSync|exec\w*|eval|compile|__\w+__|getattr|globals|builtins|importlib|environ|getenv|process|dotenv|credentials|ssh|git|sudo|curl|wget)\b`)

func (seg shellSegment) routineScript() bool {
	words := seg.normalized
	if !seg.known || len(words) == 0 || seg.piped || seg.xargs || hasDynamicWord(words) {
		return false
	}
	base := commandBase(words[0].text)
	python := base == "python" || base == "python3"
	if len(seg.redirects) == 1 && seg.redirects[0].hereDoc != nil {
		if len(words) == 1 && base == "cat" {
			return true
		}
		stdin := len(words) == 1 || len(words) == 2 && words[1].text == "-"
		return stdin && (python || base == "node") && !scriptReviewSignal.MatchString(*seg.redirects[0].hereDoc)
	}
	if len(words) != 3 || len(seg.redirects) != 0 {
		return false
	}
	inline := python && words[1].text == "-c" || base == "node" && (words[1].text == "-e" || words[1].text == "--eval")
	return inline && !scriptReviewSignal.MatchString(words[2].text)
}

func sandboxBashApproval(command string, backend sandbox.Sandbox, blacklist []string) agent.BashDecision {
	return analyzeShell(command, tools.ShellDialect(backend)).Approval(backend, blacklist)
}
func (a *shellAnalysis) Approval(backend sandbox.Sandbox, blacklist []string) agent.BashDecision {
	ask := agent.BashDecision{Required: true, Decided: true, HardRisk: true}
	segments := a.segments
	if block := a.parseBlock(); block != nil {
		if block.Reason != "unsupported_syntax" && block.Reason != "unknown_dialect" {
			ask.BlockReason = a.diagnosticMessage()
			ask.ExecutionBlock = block
		}
		return ask
	}
	if len(segments) == 0 {
		return ask
	}
	isolated := backend != nil && backend.Level() != sandbox.LevelNone
	compound := len(segments) > 1
	protection, reportsGitProtection := backend.(interface{ GitWriteProtected() bool })
	gitProtected := !reportsGitProtection || protection.GitWriteProtected()
	gitAccess := false
	gitID := ""
	gitOnly := true
	localGit := true
	required := false
	hardRisk := false
	for _, segment := range segments {
		fields := wordTexts(segment.words)
		if segment.scoped || segment.assigned || segment.review || len(fields) < 2 || fields[0] != "git" || (fields[1] != "add" && fields[1] != "commit") ||
			segment.piped || segment.background || len(segment.redirects) != 0 || hasDynamicWord(segment.words) {
			localGit = false
		}
		if len(segment.words) == 0 || segment.words[0].dynamic {
			gitOnly = false
		}
		blockedByRule := blacklistedSegment(segment.raw, fields, blacklist, a.view.Dialect == "powershell")
		if segment.effect != "" || segment.review || segment.background || blockedByRule {
			required = true
			hardRisk = true
		}
		for _, redirect := range segment.redirects {
			if dangerousDevRedirect(redirect.word.text) || redirect.output && redirect.word.dynamic {
				required = true
				hardRisk = true
			}
		}
		words, normalized := segment.normalized, segment.known
		if !normalized {
			gitOnly = false
			required = true
			hardRisk = true
			continue
		}
		if len(words) == 0 {
			continue
		}
		if words[0].dynamic {
			gitOnly = false
			required = true
			hardRisk = true
			continue
		}
		base := commandBase(words[0].text)
		if commandHighRisk(words) && !(isolated && segment.routineScript()) || segment.piped && isShellExecutable(base) {
			required = true
			hardRisk = true
		}
		if base == "git" {
			if segment.scoped || segment.assigned || segment.background || segment.review {
				gitOnly = false
			}
			gitFields := wordTexts(words)
			if gitInspection(gitFields) {
				if isolated && !reportsGitProtection {
					gitAccess = true
				}
				continue
			}
			required = true
			if gitID == "" {
				gitID = segment.id
			}
			if isolated && (gitProtected && reportsGitProtection || !reportsGitProtection) {
				gitAccess = true
			}
			continue
		}
		gitOnly = false
		if riskyShellExecutable(base) {
			required = true
			hardRisk = true
			continue
		}
		segmentRequired, _ := commandApproval(words)
		if segmentRequired {
			required = true
		}
	}
	if !isolated {
		if required || a.risk == CommandRiskHigh || a.needsIsolation {
			return ask
		}
		return agent.BashDecision{}
	}
	if gitAccess {
		if !gitOnly {
			return agent.BashDecision{Required: true, Decided: true, Compound: compound, HardRisk: true, BlockReason: "Run Git metadata changes separately from other commands", ExecutionBlock: &agent.ExecutionBlock{Reason: "mixed_permission_scope", OperationID: gitID, Recovery: "replan_with_separate_grants"}}
		}
		return agent.BashDecision{Required: required, Decided: true, GitAccess: true, LocalGit: localGit, Compound: compound, HardRisk: hardRisk}
	}
	if required {
		return agent.BashDecision{Required: true, Decided: true, LocalGit: localGit, Compound: compound, HardRisk: hardRisk}
	}
	return agent.BashDecision{Decided: true, Compound: compound}
}

func riskyShellExecutable(base string) bool {
	switch base {
	case "rm", "rmdir", "unlink", "wget", "ssh", "scp", "sftp", "rsync", "nc", "ncat", "netcat", "socat", "telnet", "ftp",
		"docker", "podman", "kubectl", "helm", "terraform", "tofu", "ansible", "ansible-playbook", "vagrant", "busybox",
		"apt", "apt-get", "yum", "dnf", "pacman", "brew", "port", "choco", "winget", "apk",
		"systemctl", "service", "launchctl", "crontab", "watch", "screen", "tmux", "script", "chroot", "unshare", "nsenter",
		"mount", "umount", "fdisk", "parted", "iptables", "nft", "ufw", "sysctl", "modprobe", "insmod", "rmmod",
		"useradd", "usermod", "userdel", "passwd", "chpasswd", "visudo",
		"sudo", "su", "doas", "shutdown", "reboot", "halt", "poweroff", "killall", "pkill", "dd", "shred", "eval", "exec":
		return true
	}
	return strings.HasPrefix(base, "mkfs")
}

func commandApproval(words []shellWord) (required, known bool) {
	if len(words) == 0 {
		return false, false
	}
	fields := wordTexts(words)
	base := commandBase(fields[0])
	dynamicArgs := hasDynamicWord(words[1:])
	switch base {
	case "curl":
		if dynamicArgs {
			return true, true
		}
		return !routineCurl(fields), true
	case "ls", "pwd", "cat", "head", "tail", "wc", "grep", "egrep", "fgrep", "whoami", "id", "hostname", "date",
		"cd", "echo", "printf", "which", "type", "uname", "stat", "du", "df", "tree", "dirname", "basename",
		"realpath", "readlink", "nl", "cut", "uniq", "tr", "true", "false", "gofmt", "goimports", "pytest", "py.test",
		"mkdir", "touch", "cp", "mv", "ln", "chmod", "chown", "chgrp", "tee", "mktemp", "file", "test", "[", "[[",
		"expr", "seq", "printenv", "env", "tar", "zip", "unzip", "gzip", "gunzip", "zcat", "bzip2", "bunzip2",
		"xz", "unxz", "jq", "awk", "patch", "python", "python3", "node", "ruby", "perl", "php", "bash", "sh",
		"dash", "zsh":
		return false, true
	case "command":
		return len(fields) < 3 || fields[1] != "-v" && fields[1] != "-V", true
	case "sort":
		if dynamicArgs {
			return true, true
		}
		for _, argument := range fields[1:] {
			if argument == "--compress-program" || strings.HasPrefix(argument, "--compress-program=") ||
				strings.HasPrefix(argument, "--output") || argument == "-o" || strings.HasPrefix(argument, "-o") ||
				strings.HasPrefix(argument, "-T") || strings.HasPrefix(argument, "--temporary-directory") {
				return true, true
			}
			if strings.HasPrefix(argument, "-") && !strings.HasPrefix(argument, "--") && strings.ContainsAny(argument, "oTP") {
				return true, true
			}
		}
		return false, true
	case "diff":
		if dynamicArgs {
			return true, true
		}
		for _, argument := range fields[1:] {
			if strings.HasPrefix(argument, "--output") || strings.HasPrefix(argument, "--ext-diff") ||
				strings.HasPrefix(argument, "--textconv") || strings.HasPrefix(argument, "--open-files-in-pager") ||
				argument == "-O" || strings.HasPrefix(argument, "-O") {
				return true, true
			}
		}
		return false, true
	case "sed":
		if dynamicArgs || !sedExpressionRoutine(fields[1:]) {
			return true, true
		}
		return false, true
	case "find":
		if dynamicArgs {
			return true, true
		}
		for _, argument := range fields[1:] {
			switch argument {
			case "-delete", "-exec", "-execdir", "-ok", "-okdir", "-fprint", "-fprint0", "-fprintf", "-fls":
				return true, true
			}
		}
		return false, true
	case "rg":
		if dynamicArgs {
			return true, true
		}
		for _, argument := range fields[1:] {
			if strings.HasPrefix(argument, "--pre") || strings.HasPrefix(argument, "--hostname-bin") || argument == "--search-zip" || argument == "-z" {
				return true, true
			}
		}
		return false, true
	case "go":
		return goCommandApproval(fields, dynamicArgs), true
	case "cargo":
		return cargoCommandApproval(fields, dynamicArgs), true
	case "npm", "yarn", "pnpm":
		return nodePackageApproval(fields, dynamicArgs), true
	case "make":
		return makeCommandApproval(fields, dynamicArgs), true
	case "git":
		if dynamicArgs {
			return true, true
		}
		return !gitInspection(fields), true
	}
	return false, false
}

func makeCommandApproval(fields []string, dynamicArgs bool) bool {
	if dynamicArgs {
		return true
	}
	target := ""
	targets := 0
	for index := 1; index < len(fields); index++ {
		argument := fields[index]
		switch {
		case argument == "-j" || argument == "--jobs":
			index++
			if index >= len(fields) {
				return true
			}
			continue
		case strings.HasPrefix(argument, "-j") && len(argument) > 2, strings.HasPrefix(argument, "--jobs="):
			continue
		case argument == "-s" || argument == "-n" || argument == "-k" || argument == "-B" || argument == "-q" || argument == "--silent" || argument == "--quiet" || argument == "--no-print-directory" || argument == "--just-print" || argument == "--dry-run":
			continue
		case strings.HasPrefix(argument, "-"):
			return true
		default:
			targets++
			target = argument
		}
	}
	if targets != 1 {
		return true
	}
	switch target {
	case "build", "test", "check", "lint":
		return false
	}
	return true
}

func sedExpressionRoutine(args []string) bool {
	if len(args) == 0 {
		return false
	}
	expressions := make([]string, 0, 1)
	explicitExpression := false
	hasScript := false
	for index := 0; index < len(args); index++ {
		argument := args[index]
		switch argument {
		case "-n", "-E", "-r", "-i", "-s", "-z", "-u", "--quiet", "--silent", "--regexp-extended", "--in-place", "--separate", "--null-data", "--unbuffered":
			continue
		case "-e", "--expression":
			index++
			if index >= len(args) {
				return false
			}
			expressions = append(expressions, args[index])
			explicitExpression = true
		case "-f", "--file":
			return false
		case "-l", "--line-length":
			index++
			if index >= len(args) {
				return false
			}
		default:
			switch {
			case strings.HasPrefix(argument, "-i"):
				continue
			case strings.HasPrefix(argument, "--in-place="):
				continue
			case strings.HasPrefix(argument, "--line-length=") || strings.HasPrefix(argument, "-l") && len(argument) > 2:
				continue
			case strings.HasPrefix(argument, "--expression="):
				expressions = append(expressions, strings.TrimPrefix(argument, "--expression="))
				explicitExpression = true
			case strings.HasPrefix(argument, "-"):
				return false
			default:
				if !explicitExpression && !hasScript {
					expressions = append(expressions, argument)
					hasScript = true
				}
			}
		}
	}
	if len(expressions) == 0 {
		return false
	}
	for _, expression := range expressions {
		if !sedExpressionSafe(expression) {
			return false
		}
	}
	return true
}

func sedExpressionSafe(expression string) bool {
	i := 0
	for i < len(expression) {
		for i < len(expression) && (expression[i] == ' ' || expression[i] == '\t' || expression[i] == ';' || expression[i] == '\n') {
			i++
		}
		if i >= len(expression) {
			break
		}
		if strings.HasPrefix(expression[i:], "//") {
			for i < len(expression) && expression[i] != '\n' {
				i++
			}
			continue
		}
		// Skip a sed address prefix: number, $, first~step, /regex/ or \cregexc.
		for i < len(expression) {
			if expression[i] >= '0' && expression[i] <= '9' {
				for i < len(expression) && expression[i] >= '0' && expression[i] <= '9' {
					i++
				}
				if i < len(expression) && expression[i] == '~' {
					i++
					for i < len(expression) && expression[i] >= '0' && expression[i] <= '9' {
						i++
					}
				}
				continue
			}
			if expression[i] == '$' {
				i++
				continue
			}
			if expression[i] == ',' {
				i++
				continue
			}
			if expression[i] == '/' {
				i++
				for i < len(expression) && expression[i] != '/' {
					if expression[i] == '\\' && i+1 < len(expression) {
						i += 2
						continue
					}
					i++
				}
				if i < len(expression) {
					i++
				}
				continue
			}
			if expression[i] == '\\' && i+1 < len(expression) {
				delim := expression[i+1]
				i += 2
				for i < len(expression) && expression[i] != delim {
					if expression[i] == '\\' && i+1 < len(expression) {
						i += 2
						continue
					}
					i++
				}
				if i < len(expression) {
					i++
				}
				continue
			}
			if expression[i] == '+' {
				i++
				continue
			}
			break
		}
		for i < len(expression) && (expression[i] == ' ' || expression[i] == '\t') {
			i++
		}
		if i < len(expression) && expression[i] == '!' {
			i++
		}
		if i >= len(expression) {
			break
		}
		switch expression[i] {
		case 's':
			if i+1 >= len(expression) {
				return false
			}
			delim := expression[i+1]
			i += 2
			for part := 0; part < 2; part++ {
				for i < len(expression) && expression[i] != delim {
					if expression[i] == '\\' && i+1 < len(expression) {
						i += 2
						continue
					}
					i++
				}
				if i >= len(expression) {
					return false
				}
				i++
			}
			flagStart := i
			for i < len(expression) && expression[i] != ';' && expression[i] != '\n' && expression[i] != ' ' && expression[i] != '\t' {
				i++
			}
			if strings.ContainsAny(expression[flagStart:i], "eEwW") {
				return false
			}
		case 'y':
			if i+1 >= len(expression) {
				return false
			}
			delim := expression[i+1]
			i += 2
			for part := 0; part < 2; part++ {
				for i < len(expression) && expression[i] != delim {
					if expression[i] == '\\' && i+1 < len(expression) {
						i += 2
						continue
					}
					i++
				}
				if i >= len(expression) {
					return false
				}
				i++
			}
		case 'e', 'w', 'W', 'r', 'R':
			return false
		case 'a', 'i', 'c':
			for i < len(expression) && expression[i] != '\n' {
				i++
			}
		case 'p', 'P', 'd', 'D', 'g', 'G', 'h', 'H', 'x', 'n', 'N', 'q', 'Q', 'l', '=', 'F', 'z', '{', '}':
			i++
		case 'b', 't', 'T', ':':
			for i < len(expression) && expression[i] != ';' && expression[i] != '\n' {
				i++
			}
		default:
			return false
		}
	}
	return true
}

func goCommandApproval(fields []string, dynamicArgs bool) bool {
	if dynamicArgs {
		return true
	}
	if len(fields) < 2 {
		return false
	}
	switch fields[1] {
	case "env":
		for _, argument := range fields[2:] {
			if strings.HasPrefix(argument, "-") && argument != "-json" {
				return true
			}
		}
		return false
	case "test", "build", "vet", "list", "fmt", "version":
		for index := 2; index < len(fields); index++ {
			argument := fields[index]
			flag, _, assigned := strings.Cut(argument, "=")
			switch flag {
			case "-run", "-count", "-timeout", "-parallel", "-p", "-tags", "-bench", "-benchtime", "-skip", "-shuffle":
				if !assigned {
					index++
					if index >= len(fields) || strings.HasPrefix(fields[index], "-") {
						return true
					}
				}
				continue
			case ".", "-v", "-race", "-short", "-json", "-cover", "-failfast", "-trimpath", "-a", "-x", "-work", "-mod=readonly", "-mod=vendor":
				continue
			}
			if strings.HasPrefix(argument, "-exec") || strings.HasPrefix(argument, "-toolexec") || strings.HasPrefix(argument, "-overlay") {
				return true
			}
			if !strings.HasPrefix(argument, "./") || strings.Contains(argument, "/../") || strings.HasSuffix(argument, "/..") {
				return true
			}
		}
		return false
	case "run", "generate", "doc", "work", "get", "fix":
		for _, argument := range fields[2:] {
			if strings.HasPrefix(argument, "-exec") || strings.HasPrefix(argument, "-toolexec") || strings.HasPrefix(argument, "-overlay") {
				return true
			}
		}
		return false
	case "mod":
		for _, argument := range fields[2:] {
			if strings.HasPrefix(argument, "-exec") || strings.HasPrefix(argument, "-toolexec") || strings.HasPrefix(argument, "-overlay") {
				return true
			}
		}
		return false
	default:
		return true
	}
}

func cargoCommandApproval(fields []string, dynamicArgs bool) bool {
	if dynamicArgs {
		return true
	}
	if len(fields) < 2 {
		return false
	}
	switch fields[1] {
	case "publish", "install", "uninstall", "login", "yank", "owner", "logout":
		return true
	}
	for _, argument := range fields[2:] {
		if argument == "--config" || strings.HasPrefix(argument, "--config=") || strings.HasPrefix(argument, "-Z") {
			return true
		}
	}
	return false
}

func nodePackageApproval(fields []string, dynamicArgs bool) bool {
	if dynamicArgs {
		return true
	}
	if len(fields) < 2 {
		return false
	}
	for _, argument := range fields[1:] {
		if argument == "--script-shell" || strings.HasPrefix(argument, "--script-shell=") ||
			argument == "-g" || argument == "--global" || argument == "--prefix" || strings.HasPrefix(argument, "--prefix=") {
			return true
		}
	}
	switch fields[1] {
	case "publish", "unpublish", "login", "logout", "adduser", "owner", "access", "deprecate", "dist-tag", "token", "config", "cache", "link", "unlink", "version":
		return true
	}
	return false
}

func routineCurl(fields []string) bool {
	if len(fields) < 2 {
		return false
	}
	for _, flag := range fields[1 : len(fields)-1] {
		if len(flag) < 2 || flag[0] != '-' || strings.Trim(flag[1:], "fsSLI") != "" {
			return false
		}
	}
	raw := fields[len(fields)-1]
	target, err := url.Parse(raw)
	if err != nil || target.Scheme != "https" && target.Scheme != "http" || target.User != nil || target.RawQuery != "" || strings.ContainsAny(raw, "{}[]\\") {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(target.Hostname()), ".")
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.IsGlobalUnicast() && !addr.IsPrivate() && !addr.IsLoopback() && !addr.IsLinkLocalUnicast()
	}
	_, suffix, ok := strings.Cut(host, ".")
	if !ok || suffix == "" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return false
	}
	last := host[strings.LastIndexByte(host, '.')+1:]
	return len(last) >= 2 && last[0] >= 'a' && last[0] <= 'z'
}

func gitReadOnlyArgs(fields []string) bool {
	for _, argument := range fields[2:] {
		if strings.HasPrefix(argument, "--output") || strings.HasPrefix(argument, "--ext-diff") ||
			strings.HasPrefix(argument, "--textconv") || strings.HasPrefix(argument, "--open-files-in-pager") || strings.HasPrefix(argument, "-O") {
			return false
		}
	}
	return true
}

func gitBranchInspection(fields []string) bool {
	for _, argument := range fields[2:] {
		switch argument {
		case "-a", "-r", "-v", "-vv", "--all", "--remotes", "--list", "--verbose", "--show-current":
			continue
		}
		if strings.HasPrefix(argument, "--contains") || strings.HasPrefix(argument, "--no-contains") ||
			strings.HasPrefix(argument, "--merged") || strings.HasPrefix(argument, "--no-merged") ||
			strings.HasPrefix(argument, "--points-at") {
			continue
		}
		return false
	}
	return true
}

func gitTagInspection(fields []string) bool {
	listing := false
	for index := 2; index < len(fields); index++ {
		argument := fields[index]
		switch argument {
		case "-l", "--list":
			listing = true
			continue
		case "-n", "--sort", "--format", "--contains", "--no-contains", "--points-at", "--merged", "--no-merged":
			index++
			continue
		}
		switch {
		case strings.HasPrefix(argument, "--sort="), strings.HasPrefix(argument, "--format="), strings.HasPrefix(argument, "--contains="),
			strings.HasPrefix(argument, "--no-contains="), strings.HasPrefix(argument, "--points-at="),
			strings.HasPrefix(argument, "--merged="), strings.HasPrefix(argument, "--no-merged="),
			strings.HasPrefix(argument, "-n") && len(argument) > 2:
			listing = true
			continue
		case strings.HasPrefix(argument, "-"):
			return false
		case listing:
			continue
		default:
			return false
		}
	}
	return listing
}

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
			return len(fields) == 2 || gitBranchInspection(fields)
		case "tag":
			return len(fields) == 2 || gitTagInspection(fields)
		case "remote":
			if len(fields) == 2 {
				return true
			}
			if len(fields) == 3 && (fields[2] == "-v" || fields[2] == "--verbose") {
				return true
			}
			return len(fields) >= 4 && (fields[2] == "show" || fields[2] == "get-url") && !strings.HasPrefix(fields[3], "-")
		case "stash":
			return len(fields) >= 3 && (fields[2] == "list" || fields[2] == "show") && gitReadOnlyArgs(fields)
		case "reflog":
			return len(fields) == 2 || len(fields) >= 3 && fields[2] == "show"
		case "status", "diff", "log", "show", "ls-files", "ls-tree", "rev-parse", "grep", "blame", "diff-tree",
			"rev-list", "show-ref", "for-each-ref", "cat-file", "describe", "name-rev", "shortlog", "count-objects", "whatchanged", "merge-base":
			return gitReadOnlyArgs(fields)
		default:
			return false
		}
	}
	return false
}

const (
	CommandRiskUnknown CommandRisk = "unassessed"
	CommandRiskLow     CommandRisk = "low"
	CommandRiskMedium  CommandRisk = "medium"
	CommandRiskHigh    CommandRisk = "high"
)

// ToolCallPolicyDecision is the source policy result for one tool call.
type ToolCallPolicyDecision struct {
	ExecutionBlock *agent.ExecutionBlock
	Block          bool
	Reason         string
}

// RequiresHardCommandGuard reports whether high-risk bash commands must be
// blocked for this source. Interactive sources keep approval semantics, while
// channel-forced and unattended sources (cron, CLI, unknown/derived) cannot ask
// a human and therefore apply the hard guard.
func (p ExecutionPolicy) RequiresHardCommandGuard() bool {
	switch p.Source {
	case SourceWeChat, SourceFeishu, SourceQQ, SourceCron, SourceCLI, SourceUnknown:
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
	return shellGuard(analyzeShell(command, "bash"))
}
func shellGuard(analysis *shellAnalysis) ToolCallPolicyDecision {
	if block := analysis.parseBlock(); block != nil {
		return ToolCallPolicyDecision{Block: true, Reason: analysis.diagnosticMessage(), ExecutionBlock: block}
	}
	if analysis.risk == CommandRiskUnknown {
		return ToolCallPolicyDecision{Block: true, Reason: "Cannot assess this interpreter in unattended execution", ExecutionBlock: &agent.ExecutionBlock{Reason: "unsupported_syntax", OperationID: analysis.riskID, Feature: analysis.view.Dialect, Recovery: "check_interpreter"}}
	}
	if analysis.risk != CommandRiskHigh {
		return ToolCallPolicyDecision{}
	}
	return ToolCallPolicyDecision{
		Block:  true,
		Reason: "execution policy blocked high risk bash command", ExecutionBlock: &agent.ExecutionBlock{Reason: "policy_prohibited", OperationID: analysis.riskID, Recovery: "omit_blocked_effect"},
	}
}

// ClassifyBashCommand returns the highest risk across all possible commands.
func ClassifyBashCommand(command string) CommandRisk {
	return analyzeShell(command, "bash").risk
}

func containsHighRiskBash(command string) bool {
	return ClassifyBashCommand(command) == CommandRiskHigh
}

func shellRisk(segments []shellSegment) (CommandRisk, string) {
	risk := CommandRiskLow
	for _, segment := range segments {
		for _, redirect := range segment.redirects {
			if dangerousDevRedirect(redirect.word.text) {
				return CommandRiskHigh, segment.id
			}
		}
		words, known := segment.normalized, segment.known
		if !known || len(words) > 0 && words[0].dynamic {
			return CommandRiskHigh, segment.id
		}
		if len(words) == 0 {
			risk = CommandRiskMedium
			continue
		}
		base := commandBase(words[0].text)
		if commandHighRisk(words) || segment.piped && isShellExecutable(base) {
			return CommandRiskHigh, segment.id
		}
		if segment.background || segment.review || !lowRiskCommand(base, words) {
			risk = CommandRiskMedium
		}
	}
	return risk, ""
}

func lowRiskCommand(base string, words []shellWord) bool {
	switch base {
	case "git":
		if len(words) < 2 || words[1].dynamic {
			return false
		}
		switch words[1].text {
		case "status", "diff", "log", "branch":
			return gitInspection(wordTexts(words))
		}
	case "go", "npm", "pip", "yarn":
		return len(words) > 1 && !words[1].dynamic && words[1].text != "install" && words[1].text != "publish"
	case "make", "node", "python", "ls", "cat", "head", "tail", "wc", "echo", "printf", "grep", "find", "which", "type", "cd", "pwd", "env", "printenv":
		return true
	}
	return false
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
		var decision ToolCallPolicyDecision
		if analysis, ok := ctx.Shell.(*shellAnalysis); ok && policy.RequiresHardCommandGuard() && ctx.ToolCall.Name == "bash" {
			decision = shellGuard(analysis)
		} else {
			decision = policy.EvaluateToolCall(ctx.ToolCall.Name, args)
		}
		if decision.Block {
			return &agent.ToolCallBlockResult{Block: true, Reason: decision.Reason, ExecutionBlock: decision.ExecutionBlock}
		}
		if adapterHook != nil {
			return adapterHook(ctx)
		}
		return nil
	}
}
