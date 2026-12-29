package tools

import (
	"io"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/sandbox"
)

func TestContainerDiagnostics(t *testing.T) {
	const mapping = "running /usr/bin/newuidmap 18 0 1000 1:\nnewuidmap: write to uid_map failed: Operation not permitted"
	for _, tc := range []struct{ stderr, signal string }{
		{mapping, "id-map-denied"},
		{strings.ReplaceAll(mapping, "uid", "gid"), "id-map-denied"},
		{"Failed to obtain podman configuration: mkdir /run/user/1000/libpod: read-only file system", "runtime-dir-readonly"},
		{"Failed to obtain podman configuration: set sticky bit on: chmod /run/user/1000/libpod: read-only file system", "runtime-dir-readonly"},
		{"database run root A does not match our run root B", "runroot-mismatch"},
		{"database graph driver overlay does not match our graph driver vfs", "driver-mismatch"},
		{"initializing storage: mkdir /home/user/.local/share/containers/storage: read-only file system", "storage-readonly"},
		{strings.ReplaceAll(mapping, "\n", "\n\n"), ""},
		{"docker build: open Dockerfile: permission denied", ""},
		{"newuidmap: write to uid_map failed: Operation not permitted", ""},
	} {
		d := &sandbox.ExecutionDiagnostic{Reason: "nonzero-exit", PermissionSignal: true}
		classifyExecutionStderr(d, []byte(tc.stderr))
		result, err := withDiagnostic(ToolResult{}, nil, d)
		if err != nil || !result.PermissionDenied || d.ContainerSignal != tc.signal || strings.Contains(result.Text, "[container_hint]") != (tc.signal != "") {
			t.Errorf("%s: %s", tc.stderr, result.Text)
		}
	}
	for _, d := range []*sandbox.ExecutionDiagnostic{{Reason: "timeout"}, {Reason: "nonzero-exit", ReleaseUnconfirmed: true}, {Reason: "delivery-unknown"}} {
		classifyExecutionStderr(d, []byte(mapping))
		if d.ContainerSignal != "" {
			t.Fatal(d)
		}
	}
	for _, gap := range []bool{false, true} {
		syncErr := &diagnosticStderr{limitedBuffer: newLimitedBuffer(1 << 20)}
		output := newJobOutput(128)
		for _, w := range []interface {
			io.Writer
			DropBytes(int64)
		}{syncErr, output.writer(true).(jobWriter)} {
			io.WriteString(w, strings.Repeat("a", 1<<20+1)+"\n"+mapping[:34])
			if gap {
				w.DropBytes(1)
			}
			io.WriteString(w, mapping[34:])
		}
		io.WriteString(output.writer(false), strings.Repeat("x", 512))
		for _, tail := range [][]byte{syncErr.tail.bytes(), output.stderrTail()} {
			d := &sandbox.ExecutionDiagnostic{Reason: "nonzero-exit"}
			classifyExecutionStderr(d, tail)
			if (d.ContainerSignal == "id-map-denied") == gap {
				t.Fatalf("gap=%t: %+v", gap, d)
			}
		}
	}
}
