package sandbox

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/startvibecoding/mothx-runner/runner"
)

type execProcess struct {
	ctx            context.Context
	host           *execHost
	action         hostedAction
	opts           ExecOpts
	shell          string
	client         *execClient
	handle         string
	stdout, stderr io.Writer
	terminalTail   []byte
	done           chan struct{}
	result         runner.Result
	err            error
}

func (*execProcess) PID() int { return 0 }

func (process *execProcess) Wait() (int, error) {
	<-process.done
	if process.result.Reason == "" {
		if !errors.Is(process.err, ErrDeliveryUnknown) {
			return -1, fmt.Errorf("%w: %w", ErrDeliveryUnknown, process.err)
		}
		return -1, process.err
	}
	return runnerExit(&process.result, nil)
}

func (process *execProcess) Diagnostic() ExecutionDiagnostic {
	<-process.done
	if process.result.Reason == "" {
		return ExecutionDiagnostic{Reason: "delivery-unknown", Backend: "exec-server", ExitUnconfirmed: true}
	}
	diagnostic := runnerDiagnostic(process.ctx, &process.result)
	diagnostic.ReleaseUnconfirmed = process.err != nil
	return diagnostic
}

func (process *execProcess) WriteInput(ctx context.Context, index int, text string, eof bool) (int, error) {
	action, _ := ctx.Value(hostedActionKey{}).(hostedAction)
	if !process.opts.HostedInput || action.agentID != process.action.agentID || action.policy != process.action.policy || RunScopeFromContext(ctx) != RunScopeFromContext(process.ctx) || process.ctx.Err() != nil {
		return 0, ErrPolicyRejected
	}
	binding, err := process.host.binding(ctx, action, process.shell, process.opts)
	if err != nil {
		return 0, err
	}
	data, err := json.Marshal(binding)
	if err != nil || process.client.digest != fmt.Sprintf("%x", sha256.Sum256(data)) {
		return 0, ErrPolicyRejected
	}
	var receipt struct {
		Written *int `json:"written"`
		Index   *int `json:"inputIndex"`
	}
	request := execMessage{Op: "write", Handle: process.handle, CallID: execDigest(action.callID), Index: index, Text: text, EOF: eof}
	if err := process.client.call(ctx, request, &receipt); err != nil {
		return 0, err
	}
	next := index + 1
	if eof {
		next = 0
	}
	if receipt.Index == nil || receipt.Written == nil || *receipt.Index != next || *receipt.Written != len(text) {
		return 0, process.client.fail()
	}
	return *receipt.Written, nil
}

func (process *execProcess) terminalOutput(data []byte, done bool) []byte {
	if len(process.terminalTail) != 0 {
		data = append(process.terminalTail, data...)
		process.terminalTail = nil
	}
	for offset := 0; offset < len(data); {
		if !done && !utf8.FullRune(data[offset:]) {
			process.terminalTail = append([]byte(nil), data[offset:]...)
			return data[:offset]
		}
		char, size := utf8.DecodeRune(data[offset:])
		if char == utf8.RuneError && size == 1 || char != '\n' && char != '\t' && !unicode.IsPrint(char) {
			for index := range size {
				data[offset+index] = '?'
			}
		}
		offset += size
	}
	return data
}

func (process *execProcess) read(stream string, cursor *int64, output io.Writer) (bool, bool, error) {
	var page struct {
		Done    *bool  `json:"done"`
		More    *bool  `json:"more"`
		Data    []byte `json:"dataBase64"`
		Next    int64  `json:"cursor"`
		Dropped int64  `json:"droppedBytes"`
	}
	request := execMessage{Op: "read", Handle: process.handle, Stream: stream, Cursor: *cursor}
	if err := process.client.call(context.Background(), request, &page); err != nil {
		return false, false, err
	}
	if page.Done == nil || page.More == nil || page.Data == nil || page.Next < *cursor || page.Dropped < 0 || page.Next-*cursor-int64(len(page.Data)) != page.Dropped || len(page.Data) > 16<<10 || *page.More && page.Next == *cursor {
		return false, false, process.client.fail()
	}
	if process.opts.PTY && stream == "stderr" && page.Next != 0 {
		return false, false, process.client.fail()
	}
	if output != nil {
		if page.Dropped > 0 {
			page.Dropped += int64(len(process.terminalTail))
			process.terminalTail = nil
			if sink, ok := output.(interface{ DropBytes(int64) }); ok {
				sink.DropBytes(page.Dropped)
			} else if _, err := fmt.Fprintf(output, "\n[exec-server dropped %d bytes]\n", page.Dropped); err != nil {
				return false, false, process.client.fail()
			}
		}
		if process.opts.PTY && stream == "stdout" {
			page.Data = process.terminalOutput(page.Data, *page.Done && !*page.More)
		}
		if len(page.Data) > 0 {
			if count, err := output.Write(page.Data); err != nil || count != len(page.Data) {
				return false, false, process.client.fail()
			}
		}
	}
	*cursor = page.Next
	return *page.Done && !*page.More, *page.More, nil
}

func (process *execProcess) follow() {
	defer close(process.done)
	process.err = process.collect()
}

func (process *execProcess) collect() error {
	var stdout, stderr int64
	cancel := process.ctx.Done()
	control := func(op string, result any) error {
		return process.client.call(context.Background(), execMessage{Op: op, Handle: process.handle}, result)
	}
	ticker := time.NewTicker(40 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.Now().Add(process.opts.Timeout + 15*time.Second)
	for {
		if time.Now().After(deadline) {
			return process.client.fail()
		}
		if cancel != nil && process.ctx.Err() != nil {
			if err := control("cancel", &struct{}{}); err != nil {
				return err
			}
			cancel = nil
			deadline = time.Now().Add(10 * time.Second)
		}
		outDone, outMore, err := process.read("stdout", &stdout, process.stdout)
		if err != nil {
			return err
		}
		errDone, errMore, err := process.read("stderr", &stderr, process.stderr)
		if err != nil {
			return err
		}
		if outDone && errDone {
			break
		}
		if outMore || errMore {
			continue
		}
		select {
		case <-cancel:
		case <-ticker.C:
		}
	}
	var status struct {
		Done bool `json:"done"`
		Exit struct {
			runner.Result
			Code *int `json:"exitCode"`
		} `json:"exit"`
	}
	if err := control("status", &status); err != nil {
		return err
	}
	exit := status.Exit
	if !status.Done || exit.Code == nil || exit.Backend != "bwrap" || exit.Mode != runner.ModeStandard || exit.Network != runner.NetworkNotIsolated || exit.Reason == "" || exit.Enforcement != runner.EnforcementFull && exit.Enforcement != runner.EnforcementPartial {
		return process.client.fail()
	}
	process.result = exit.Result
	process.result.ExitCode = *exit.Code
	var receipt struct {
		Released bool `json:"released"`
	}
	if err := control("release", &receipt); err != nil || !receipt.Released {
		return process.client.fail()
	}
	return nil
}
