package agentruntime

import (
	"net/netip"
	"net/url"
	"path"
	"strings"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/tools"
)

// CommandRisk is the unattended-execution risk assigned to a bash command.
type CommandRisk string

type shellWord struct {
	text    string
	dynamic bool
}

type shellRedirect struct {
	word   shellWord
	output bool
}

type shellSegment struct {
	raw        string
	words      []shellWord
	redirects  []shellRedirect
	piped      bool
	background bool
}

func isAllDigits(text string) bool {
	if text == "" {
		return false
	}
	for i := 0; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			return false
		}
	}
	return true
}

func isShellNameStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isShellNameChar(c byte) bool {
	return isShellNameStart(c) || c >= '0' && c <= '9'
}

// legacyShellSegments splits a command into simple commands without executing
// or expanding it. It only accepts constructs whose command positions can be
// determined statically; subshells, command substitution, backticks, heredocs
// and malformed quoting return ok=false and keep the approval request.
func legacyShellSegments(command string) ([]shellSegment, bool) {
	var segments []shellSegment
	var current shellSegment
	pendingPiped := false
	segmentStart := 0
	lastWordEnd := -1
	appendWord := func(word shellWord) {
		if len(current.words) == 0 && len(current.redirects) == 0 {
			current.piped = pendingPiped
			pendingPiped = false
		}
		current.words = append(current.words, word)
	}
	flush := func(end int) {
		if len(current.words) > 0 || len(current.redirects) > 0 {
			current.raw = strings.TrimSpace(command[segmentStart:end])
			segments = append(segments, current)
		}
		current = shellSegment{}
	}
	i := 0
	for i < len(command) {
		c := command[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			i++
			continue
		case c == '\\' && i+1 < len(command) && command[i+1] == '\n':
			i += 2
			continue
		case c == '\n' || c == ';' || c == '&' || c == '|':
			opLen := 1
			if (c == '&' || c == '|') && i+1 < len(command) && command[i+1] == c {
				opLen = 2
			}
			current.background = c == '&' && opLen == 1
			flush(i)
			pendingPiped = c == '|' && opLen == 1
			i += opLen
			segmentStart = i
			lastWordEnd = -1
			continue
		case c == '#':
			if i == segmentStart || i > 0 && (command[i-1] == ' ' || command[i-1] == '\t' || strings.ContainsRune("&;|\n(", rune(command[i-1]))) {
				for i < len(command) && command[i] != '\n' {
					i++
				}
				continue
			}
		case c == '(' || c == ')' || c == '`':
			return nil, false
		case c == '<' || c == '>':
			if len(current.words) > 0 && lastWordEnd == i {
				last := current.words[len(current.words)-1]
				if !last.dynamic && isAllDigits(last.text) {
					current.words = current.words[:len(current.words)-1]
				}
			}
			opLen := 1
			if i+1 < len(command) {
				next := command[i+1]
				if c == '>' && (next == '>' || next == '|' || next == '&') || c == '<' && (next == '<' || next == '&') {
					opLen = 2
				}
			}
			op := command[i : i+opLen]
			if op == "<<" {
				return nil, false
			}
			i += opLen
			if op == ">&" || op == "<&" {
				if i < len(command) && (command[i] >= '0' && command[i] <= '9' || command[i] == '-') {
					for i < len(command) && (command[i] >= '0' && command[i] <= '9' || command[i] == '-') {
						i++
					}
					continue
				}
				if op == "<&" {
					words, next, ok := parseShellWord(command, i)
					if !ok {
						return nil, false
					}
					if len(current.words) == 0 && len(current.redirects) == 0 {
						current.piped = pendingPiped
						pendingPiped = false
					}
					current.redirects = append(current.redirects, shellRedirect{word: words, output: false})
					i = next
					continue
				}
			}
			for i < len(command) && (command[i] == ' ' || command[i] == '\t') {
				i++
			}
			if i >= len(command) || strings.ContainsRune(";&|<>()\n", rune(command[i])) {
				return nil, false
			}
			target, next, ok := parseShellWord(command, i)
			if !ok {
				return nil, false
			}
			if len(current.words) == 0 && len(current.redirects) == 0 {
				current.piped = pendingPiped
				pendingPiped = false
			}
			current.redirects = append(current.redirects, shellRedirect{word: target, output: c == '>'})
			i = next
			lastWordEnd = -1
			continue
		}
		word, next, ok := parseShellWord(command, i)
		if !ok {
			return nil, false
		}
		appendWord(word)
		lastWordEnd = next
		i = next
	}
	flush(len(command))
	return segments, true
}

func parseShellWord(command string, i int) (shellWord, int, bool) {
	var b strings.Builder
	dynamic := false
	started := false
	for i < len(command) {
		c := command[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' || strings.ContainsRune(";|&<>()\x60", rune(c)) {
			break
		}
		switch c {
		case '\'':
			end := strings.IndexByte(command[i+1:], '\'')
			if end < 0 {
				return shellWord{}, i, false
			}
			b.WriteString(command[i+1 : i+1+end])
			i += end + 2
			started = true
		case '"':
			i++
			closed := false
			for i < len(command) {
				if command[i] == '"' {
					i++
					closed = true
					break
				}
				if command[i] == '\\' && i+1 < len(command) {
					next := command[i+1]
					switch next {
					case '$', '`', '"', '\\', '\n':
						if next != '\n' {
							b.WriteByte(next)
						}
						dynamic = true
						i += 2
						continue
					default:
						b.WriteByte('\\')
						i++
						continue
					}
				}
				if command[i] == '$' {
					if i+1 < len(command) && command[i+1] == '(' {
						return shellWord{}, i, false
					}
					dynamic = true
					i++
					if i < len(command) && command[i] == '{' {
						depth := 1
						i++
						for i < len(command) && depth > 0 {
							if command[i] == '{' {
								depth++
							} else if command[i] == '}' {
								depth--
							}
							i++
						}
						if depth != 0 {
							return shellWord{}, i, false
						}
						b.WriteString("${")
						continue
					}
					if i < len(command) && isShellNameStart(command[i]) {
						for i < len(command) && isShellNameChar(command[i]) {
							i++
						}
					} else if i < len(command) && strings.ContainsRune("?$#@!*-0123456789", rune(command[i])) {
						i++
					}
					b.WriteByte('$')
					continue
				}
				if command[i] == '`' {
					return shellWord{}, i, false
				}
				b.WriteByte(command[i])
				i++
			}
			if !closed {
				return shellWord{}, i, false
			}
			started = true
		case '\\':
			if i+1 >= len(command) {
				return shellWord{}, i, false
			}
			if command[i+1] == '\n' {
				i += 2
				continue
			}
			b.WriteByte(command[i+1])
			i += 2
			started = true
		case '`':
			return shellWord{}, i, false
		case '$':
			if i+1 < len(command) && command[i+1] == '(' {
				return shellWord{}, i, false
			}
			dynamic = true
			i++
			if i < len(command) && command[i] == '{' {
				depth := 1
				i++
				for i < len(command) && depth > 0 {
					if command[i] == '{' {
						depth++
					} else if command[i] == '}' {
						depth--
					}
					i++
				}
				if depth != 0 {
					return shellWord{}, i, false
				}
				b.WriteString("${")
				started = true
				continue
			}
			if i < len(command) {
				if isShellNameStart(command[i]) {
					for i < len(command) && isShellNameChar(command[i]) {
						i++
					}
				} else if strings.ContainsRune("?$#@!*-0123456789", rune(command[i])) {
					i++
				}
			}
			b.WriteByte('$')
			started = true
		case '*', '?', '[', '{', '}':
			dynamic = true
			b.WriteByte(c)
			i++
			started = true
		case '~':
			if !started {
				dynamic = true
			}
			b.WriteByte(c)
			i++
			started = true
		default:
			b.WriteByte(c)
			i++
			started = true
		}
	}
	if !started {
		return shellWord{}, i, false
	}
	text := b.String()
	if text == "{" || text == "}" || text == "[" || text == "[[" || text == "]]" {
		dynamic = false
	}
	return shellWord{text: text, dynamic: dynamic}, i, true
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

func isShellKeyword(text string) bool {
	switch text {
	case "if", "then", "else", "elif", "fi", "for", "select", "while", "until", "do", "done",
		"case", "esac", "function", "in", "!", "{", "}":
		return true
	default:
		return false
	}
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

// normalizeShellCommand strips shell keywords and leading environment
// assignments and unwraps transparent command wrappers so the actual executed
// command is classified. ok=false means the wrapper form cannot be analyzed
// safely and keeps the approval request.
func normalizeShellCommand(words []shellWord) ([]shellWord, bool) {
	for len(words) > 0 {
		if !words[0].dynamic && isShellKeyword(words[0].text) {
			switch words[0].text {
			case "fi", "done", "esac", "}", "]]", "for", "select", "case", "function", "in":
				return nil, true
			default:
				words = words[1:]
				continue
			}
		}
		if !words[0].dynamic && isShellAssignment(words[0].text) {
			words = words[1:]
			continue
		}
		break
	}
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
			rest := words[1:]
			for len(rest) > 0 && !rest[0].dynamic {
				arg := rest[0].text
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
		return segmentHasFlag(fields, 1, 'r', "--recursive") || segmentHasFlag(fields, 1, 'R', "--recursive")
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
		return segmentContains(fields, 1, "-delete")
	}
	return false
}

func sandboxBashApproval(command string, backend sandbox.Sandbox, blacklist []string) agent.BashDecision {
	ask := agent.BashDecision{Required: true, Decided: true, HardRisk: true}
	segments, ok := shellSegmentsFor(command, tools.ShellDialect(backend))
	if !ok || len(segments) == 0 {
		return ask
	}
	isolated := backend != nil && backend.Level() != sandbox.LevelNone
	compound := len(segments) > 1
	protection, reportsGitProtection := backend.(interface{ GitWriteProtected() bool })
	gitProtected := !reportsGitProtection || protection.GitWriteProtected()
	gitAccess := false
	gitOnly := true
	localGit := true
	required := false
	hardRisk := false
	for _, segment := range segments {
		fields := wordTexts(segment.words)
		if len(fields) < 2 || fields[0] != "git" || (fields[1] != "add" && fields[1] != "commit") ||
			segment.piped || segment.background || len(segment.redirects) != 0 || hasDynamicWord(segment.words) {
			localGit = false
		}
		if blacklistedSegment(segment.raw, fields, blacklist) {
			required = true
			hardRisk = true
		}
		for _, redirect := range segment.redirects {
			if dangerousDevRedirect(redirect.word.text) || redirect.output && redirect.word.dynamic {
				required = true
				hardRisk = true
			}
		}
		words, normalized := normalizeShellCommand(segment.words)
		if !normalized {
			required = true
			hardRisk = true
			continue
		}
		if len(words) == 0 {
			continue
		}
		if words[0].dynamic {
			required = true
			hardRisk = true
			continue
		}
		base := commandBase(words[0].text)
		if commandHighRisk(words) || segment.piped && isShellExecutable(base) {
			required = true
			hardRisk = true
		}
		if base == "git" {
			gitFields := wordTexts(words)
			if gitInspection(gitFields) {
				if isolated && !reportsGitProtection {
					gitAccess = true
				}
				continue
			}
			required = true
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
		if required || containsHighRiskBash(command) {
			return ask
		}
		return agent.BashDecision{}
	}
	if gitAccess {
		if !gitOnly {
			return agent.BashDecision{Required: true, Decided: true, Compound: compound, HardRisk: true, BlockReason: "Run Git metadata changes separately from other commands"}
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
	if risk, ok := parsedShellHighRisk(command); ok {
		return risk
	}
	return containsHighRiskBashTokens(command)
}

// parsedShellHighRisk applies the same shell semantics used by Agent-mode
// command approval to the unattended hard guard. Quoted data, comments and
// redirects are interpreted before looking for a risky executable so harmless
// text such as `echo "rm -rf /"` no longer triggers a hard block.
func parsedShellHighRisk(command string) (bool, bool) {
	segments, ok := parseShellSegments(command)
	if !ok {
		return false, false
	}
	for _, segment := range segments {
		for _, redirect := range segment.redirects {
			if dangerousDevRedirect(redirect.word.text) {
				return true, true
			}
		}
		words, normalized := normalizeShellCommand(segment.words)
		if !normalized {
			return false, false
		}
		if len(words) == 0 || words[0].dynamic {
			continue
		}
		base := commandBase(words[0].text)
		if commandHighRisk(words) || segment.piped && isShellExecutable(base) {
			return true, true
		}
	}
	return false, true
}

func containsHighRiskBashTokens(command string) bool {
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

		if (token == ">" || token == ">>" || token == "<") && i+1 < len(tokens) && dangerousDevRedirect(tokens[i+1]) {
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
