package agentruntime

import (
	"strings"

	ast "github.com/startvibecoding/mothx-ast"
)

// Impacts point into the original operation. The reviewer can follow several
// effects of one command without a second copy of its arguments or payloads.
type shellImpact struct {
	OperationID      string `json:"operationId"`
	InputOperationID string `json:"inputOperationId,omitempty"`
	Kind             string `json:"kind"`
	Start            int    `json:"start"`
	End              int    `json:"end"`
	Dynamic          bool   `json:"dynamic,omitempty"`
	Background       bool   `json:"background,omitempty"`
}

type impactWriter struct {
	evidence    *shellEvidence
	id, inputID string
	background  bool
	command     shellWord
}

func (w impactWriter) record(kind string, word shellWord) {
	e := w.evidence
	if len(e.Impacts) >= maxShellEvidence {
		e.Truncated = true
		return
	}
	e.Impacts = append(e.Impacts, shellImpact{
		OperationID: w.id, InputOperationID: w.inputID, Kind: kind,
		Start: word.start, End: word.end, Dynamic: word.dynamic, Background: w.background,
	})
}

func (w impactWriter) indirect(kind string) {
	w.command.dynamic = true
	w.record(kind, w.command)
}

const (
	fileRead   = "filesystem.read"
	fileWrite  = "filesystem.write"
	fileDelete = "filesystem.delete"
)

func (e *shellEvidence) redirectImpacts(id, operator, op string, target shellWord, background bool) {
	w := impactWriter{evidence: e, id: id, background: background}
	switch op {
	case "<":
		w.record(fileRead, target)
	case "<>":
		w.record(fileRead, target)
		w.record(fileWrite, target)
	case ">", ">>", ">|", "&>", "&>>", "*>", "*>>":
		w.record(fileWrite, target)
	case ">&":
		// Bash and Zsh also use >&file for combined output. A descriptor
		// number, descriptor move or close has no file operand.
		combined := operator == ">&" && (e.Dialect == "bash" || e.Dialect == "zsh")
		descriptor := strings.Trim(strings.TrimSuffix(target.text, "-"), "0123456789") == ""
		if combined && !descriptor {
			w.record(fileWrite, target)
		}
	}
}

func (e *shellEvidence) commandImpacts(seg shellSegment, cmd *ast.Command) {
	w := impactWriter{
		evidence: e, id: seg.id, background: seg.background,
		command: shellWord{start: cmd.Offset, end: cmd.End, dynamic: hasDynamicWord(seg.words) || seg.xargs},
	}
	if seg.xargs {
		w.inputID = seg.inputID
	}
	switch {
	case seg.effect != "":
		w.record(seg.effect, w.command)
		return
	case !seg.known || len(seg.normalized) == 0 || seg.normalized[0].dynamic:
		w.record("unresolved", w.command)
		return
	}
	name := commandBase(seg.normalized[0].text)
	args := seg.normalized[1:]
	if e.Dialect == "powershell" {
		// These aliases may bind pipeline objects to a path. Alias resolution
		// depends on the host, so keep it local to potential impacts.
		switch seg.normalized[0].text {
		case "del", "erase", "rd", "ri", "rm", "rmdir":
			name = "remove-item"
		case "cp", "copy", "cpi":
			name = "copy-item"
		case "mv", "move", "mi":
			name = "move-item"
		}
	}
	switch name {
	case "cat", "ls", "stat", "head", "tail", "mkdir", "touch", "tee", "rm", "rmdir", "unlink", "shred", "cp", "mv":
		if name == "tee" {
			w.inputID = seg.inputID
		}
		w.fileImpacts(name, args, seg.xargs)
	case "get-childitem", "get-content", "get-item", "test-path", "set-content", "add-content", "out-file", "remove-item", "copy-item", "move-item":
		w.cmdletImpacts(name, args, seg.inputID)
	case "rg", "grep", "find":
		w.record(fileRead, w.command)
		if name == "find" && findDeletes(args) {
			w.indirect(fileDelete)
		}
	case "ssh":
		w.record("remote.execute", w.command)
	case "scp", "rsync", "sftp":
		w.record("network.transfer", w.command)
	case "git":
		w.gitImpacts(seg.normalized)
	case "curl", "wget", "invoke-webrequest", "invoke-restmethod":
		w.webImpacts(name, args, seg.inputID)
	case "systemctl", "sysctl", "mount", "umount":
		w.record("system.modify", w.command)
	}
}

// Parentheses and semicolons in a find expression are arguments of the
// already parsed command. The token-based segment boundary would stop early.
func findDeletes(args []shellWord) bool {
	for i := 0; i < len(args); i++ {
		switch args[i].text {
		case "-delete":
			return true
		case "-name", "-iname", "-path", "-ipath", "-regex", "-iregex", "-printf", "-fprint", "-fprint0":
			i++
		case "-exec", "-execdir", "-ok", "-okdir":
			for i++; i < len(args) && args[i].text != ";" && args[i].text != "+"; i++ {
			}
		}
	}
	return false
}

func (w impactWriter) gitImpacts(words []shellWord) {
	if gitInspection(wordTexts(words)) {
		w.record("git.read", w.command)
		return
	}
	args := gitSubcommand(words[1:])
	if len(args) > 0 && !args[0].dynamic && !gitPreview(args) {
		switch args[0].text {
		case "fetch", "pull", "clone":
			w.record("git.write", w.command)
			w.record("network.transfer", w.command)
			return
		case "restore", "reset", "clean", "checkout", "switch", "merge", "cherry-pick", "revert", "rm", "mv", "init", "apply":
			w.record("git.write", w.command)
			return
		}
	}
	w.record("git.operation", w.command)
}

func gitPreview(args []shellWord) bool {
	command := args[0].text
	for _, arg := range args[1:] {
		if arg.text == "--" {
			break
		}
		if arg.text == "--dry-run" || command == "apply" && arg.text == "--check" {
			return true
		}
		// -n has different meanings for other commands, e.g. clone -n.
		switch command {
		case "clean", "rm", "mv":
			if strings.HasPrefix(arg.text, "-") && !strings.HasPrefix(arg.text, "--") && strings.Contains(arg.text, "n") {
				return true
			}
		}
	}
	return false
}

func fileEffect(name string) string {
	switch name {
	case "rm", "rmdir", "unlink", "shred", "mv", "move-item", "remove-item":
		return fileDelete
	case "mkdir", "touch", "tee", "set-content", "add-content", "out-file":
		return fileWrite
	default:
		return fileRead
	}
}

func (w impactWriter) fileImpacts(name string, args []shellWord, xargs bool) {
	kind := fileEffect(name)
	moveOrCopy := name == "cp" || name == "mv"
	paths, destination, ok := fileOperands(name, args)
	if xargs || !ok || moveOrCopy && len(paths) == 0 {
		w.indirect(kind)
		if moveOrCopy {
			w.indirect(fileWrite)
		}
		return
	}
	if len(paths) == 0 && name == "ls" {
		w.record(kind, w.command)
	}
	for _, path := range paths {
		if path.text == "-" && (name == "cat" || name == "head" || name == "tail") {
			continue
		}
		w.record(kind, path)
	}
	if moveOrCopy {
		w.record(fileWrite, destination)
	}
}

// Resolve only options with known arity. Guessing which argument an unknown
// flag consumes could identify the wrong file as the destination.
func fileOperands(name string, args []shellWord) (paths []shellWord, destination shellWord, ok bool) {
	var switches string
	switch name {
	case "cp":
		switches = "aRrfinvLTpPdu"
	case "mv":
		switches = "finvTu"
	case "rm":
		switches = "fIiRrdv"
	case "mkdir", "rmdir":
		switches = "pv"
	case "cat":
		switches = "AbeEnstTuv"
	case "ls":
		switches = "ahlAFdRrt1"
	case "tee":
		switches = "ai"
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg.text == "--":
			paths = append(paths, args[i+1:]...)
			i = len(args)
		case !strings.HasPrefix(arg.text, "-") || arg.text == "-":
			paths = append(paths, arg)
		case (name == "cp" || name == "mv") && (arg.text == "-t" || arg.text == "--target-directory"):
			i++
			if i >= len(args) || destination.end != 0 {
				return nil, shellWord{}, false
			}
			destination = args[i]
		case (name == "cp" || name == "mv") && (strings.HasPrefix(arg.text, "-t") || strings.HasPrefix(arg.text, "--target-directory=")):
			destination = arg
		case (name == "head" || name == "tail") && (arg.text == "-n" || arg.text == "-c"):
			i++
		case (name == "cp" || name == "rm") && arg.text == "--recursive":
		case strings.Trim(arg.text[1:], switches) != "":
			return nil, shellWord{}, false
		}
	}
	if (name == "cp" || name == "mv") && destination.end == 0 && len(paths) > 0 {
		destination = paths[len(paths)-1]
		paths = paths[:len(paths)-1]
	}
	return paths, destination, true
}

func (w impactWriter) cmdletImpacts(name string, args []shellWord, inputID string) {
	kind := fileEffect(name)
	moveOrCopy := name == "copy-item" || name == "move-item"
	var path, destination shellWord
	var literal, hasValue bool
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch strings.ToLower(arg.text) {
		case "-recurse", "-force", "-name", "-file", "-directory", "-hidden", "-raw", "-append", "-nonewline":
		case "-value", "-inputobject":
			hasValue = true
			i++
		case "-totalcount", "-tail", "-encoding", "-filter", "-erroraction":
			i++
		case "-path", "-literalpath", "-filepath", "-destination":
			i++
			if i < len(args) {
				if strings.EqualFold(arg.text, "-destination") {
					destination = args[i]
				} else {
					path = args[i]
					literal = strings.EqualFold(arg.text, "-literalpath")
				}
			}
		default:
			if strings.HasPrefix(arg.text, "-") {
				w.indirect(kind)
				if moveOrCopy {
					w.indirect(fileWrite)
				}
				return
			}
			if path.end == 0 {
				path = arg
			} else if moveOrCopy {
				destination = arg
			} else {
				hasValue = true
			}
		}
	}
	if path.end != 0 {
		if !literal && strings.ContainsAny(path.text, "*?[") {
			path.dynamic = true
		}
		if kind == fileWrite && !hasValue {
			w.inputID = inputID
		}
		w.record(kind, path)
	} else if inputID != "" {
		input := w
		input.inputID = inputID
		input.indirect(kind)
	} else {
		w.record(kind, w.command)
	}
	if moveOrCopy {
		if destination.end != 0 {
			w.record(fileWrite, destination)
		} else {
			w.indirect(fileWrite)
		}
	}
}

// A web request can read a file, send data and save a response in one call.
// Keep the source range of an attached option intact, including its quoting.
func (w impactWriter) webImpacts(name string, args []shellWord, inputID string) {
	upload, output := false, false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg.text == "--" {
			break
		}
		flag, value, attached := webOption(name, arg.text)
		switch flag {
		case "":
			continue
		case "--remote-name":
			w.indirect(fileWrite)
			continue
		case "--spider":
			output = true
			continue
		}
		if !attached {
			i++
			if i >= len(args) {
				w.command.dynamic = true
				break
			}
			arg = args[i]
			value = arg.text
		}
		switch flag {
		case "output":
			output = true
			if value != "-" {
				w.record(fileWrite, arg)
			}
		case "file", "data", "urlencode", "body", "form":
			upload = true
			path, file := uploadFile(flag, value)
			send := w
			if file && path == "-" && name == "curl" {
				arg.dynamic = true
				send.inputID = inputID
			} else if file {
				w.record(fileRead, arg)
			}
			// Even a known file can be sent to a runtime-supplied destination.
			arg.dynamic = arg.dynamic || w.command.dynamic
			send.record("network.upload", arg)
		}
	}
	if name == "wget" && !output {
		w.indirect(fileWrite)
	}
	if !upload {
		w.record("network.request", w.command)
	}
}

func uploadFile(flag, value string) (string, bool) {
	switch flag {
	case "file":
		return value, true
	case "data":
		return strings.CutPrefix(value, "@")
	case "urlencode":
		prefix, path, found := strings.Cut(value, "@")
		return path, found && !strings.Contains(prefix, "=")
	case "form":
		_, part, _ := strings.Cut(value, "=")
		if strings.HasPrefix(part, "@") || strings.HasPrefix(part, "<") {
			path, _, _ := strings.Cut(part[1:], ";")
			return path, true
		}
	}
	return "", false
}

// Options such as -H consume a value even if that value looks like a flag.
func webOption(name, text string) (string, string, bool) {
	if !strings.HasPrefix(text, "-") {
		return "", "", false
	}
	flag, value, attached := strings.Cut(text, "=")
	switch name {
	case "curl":
		if !strings.HasPrefix(text, "--") {
			short := strings.TrimLeft(text[1:], "fsSLIkqvN")
			if short == "" {
				return "", "", false
			}
			flag, value, attached = "-"+short[:1], short[1:], len(short) > 1
		}
		switch flag {
		case "-o", "--output":
			return "output", value, attached
		case "-O", "--remote-name":
			return "--remote-name", "", false
		case "-T", "--upload-file":
			return "file", value, attached
		case "-d", "--data", "--data-binary", "--data-ascii", "--json":
			return "data", value, attached
		case "--data-urlencode":
			return "urlencode", value, attached
		case "-F", "--form":
			return "form", value, attached
		case "--form-string", "--data-raw":
			return "body", value, attached
		case "-H", "--header", "-X", "--request", "-u", "--user", "--url", "-A", "--user-agent":
			return "skip", value, attached
		}
	case "wget":
		switch {
		case strings.HasPrefix(text, "-O"):
			return "output", text[2:], len(text) > 2
		case flag == "--output-document":
			return "output", value, attached
		case flag == "--post-file" || flag == "--body-file":
			return "file", value, attached
		case flag == "--post-data" || flag == "--body-data":
			return "body", value, attached
		case flag == "--spider":
			return flag, "", false
		}
	default:
		flag, value, attached = strings.Cut(text, ":")
		switch strings.ToLower(flag) {
		case "-infile":
			return "file", value, attached
		case "-outfile":
			return "output", value, attached
		case "-body", "-form":
			return "body", value, attached
		case "-uri", "-method", "-headers":
			return "skip", value, attached
		}
	}
	return "", "", false
}
