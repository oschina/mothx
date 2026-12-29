package tools

import (
	"bytes"
	"strings"

	"github.com/oschina/mothx/internal/sandbox"
)

// Keep a separate ring so neither stdout nor the display limit can evict stderr.
type stderrTailBuffer struct {
	data    []byte
	next    int
	partial bool
}

func (b *stderrTailBuffer) reset() {
	b.data = b.data[:0]
	b.next = 0
	b.partial = true
}

func (b *stderrTailBuffer) append(p []byte) {
	if len(p) == 0 {
		return
	}
	if len(p) > jobPageSize {
		b.partial = p[len(p)-jobPageSize-1] != '\n'
		b.data = append(b.data[:0], p[len(p)-jobPageSize:]...)
		b.next = 0
		return
	}
	n := min(jobPageSize-len(b.data), len(p))
	b.data = append(b.data, p[:n]...)
	p = p[n:]
	if len(p) == 0 {
		return
	}
	b.partial = b.data[(b.next+len(p)-1)%jobPageSize] != '\n'
	copied := copy(b.data[b.next:], p)
	copy(b.data, p[copied:])
	b.next = (b.next + len(p)) % jobPageSize
}

func (b *stderrTailBuffer) bytes() []byte {
	tail := make([]byte, 0, len(b.data))
	tail = append(tail, b.data[b.next:]...)
	tail = append(tail, b.data[:b.next]...)
	if b.partial {
		_, tail, _ = bytes.Cut(tail, []byte{'\n'})
	}
	return tail
}

type diagnosticStderr struct {
	*limitedBuffer
	tail stderrTailBuffer
}

func (w *diagnosticStderr) Write(p []byte) (int, error) {
	w.tail.append(p)
	return w.limitedBuffer.Write(p)
}
func (w *diagnosticStderr) DropBytes(n int64) {
	if n > 0 {
		w.tail.reset()
		w.limitedBuffer.DropBytes(n)
	}
}

func classifyExecutionStderr(d *sandbox.ExecutionDiagnostic, stderr []byte) {
	if d == nil || d.Reason != "nonzero-exit" || d.ReleaseUnconfirmed || d.ExitUnconfirmed {
		return
	}
	addServiceSignal(d, stderr)
	if d.ServiceSignal != "" {
		return
	}
	var mapping string
	remaining := 0
	for raw := range strings.SplitSeq(strings.ToLower(string(stderr)), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			remaining = 0
			continue
		}
		switch {
		case strings.Contains(line, "failed to obtain podman configuration") &&
			(strings.Contains(line, "mkdir ") || strings.Contains(line, "set sticky bit on: chmod ")) &&
			strings.Contains(line, "/libpod") && strings.Contains(line, "read-only file system"):
			d.ContainerSignal = "runtime-dir-readonly"
		case strings.Contains(line, "/containers/storage") && strings.Contains(line, "read-only file system") && (strings.Contains(line, "initializing source") || strings.Contains(line, "storage:") || strings.Contains(line, "initializing storage")):
			d.ContainerSignal = "storage-readonly"
		case strings.Contains(line, "database run root ") && strings.Contains(line, "does not match our run root "):
			d.ContainerSignal = "runroot-mismatch"
		case strings.Contains(line, "database graph driver ") && strings.Contains(line, "does not match our graph driver "):
			d.ContainerSignal = "driver-mismatch"
		case strings.Contains(line, "running ") && strings.Contains(line, "newuidmap "):
			mapping, remaining = "uid", 3
		case strings.Contains(line, "running ") && strings.Contains(line, "newgidmap "):
			mapping, remaining = "gid", 3
		case remaining > 0 && strings.Contains(line, "new"+mapping+"map: write to "+mapping+"_map failed: operation not permitted"):
			d.ContainerSignal = "id-map-denied"
		}
		remaining--
	}
}

func containerHint(signal string) string {
	switch signal {
	case "runtime-dir-readonly":
		return "Podman could not create its runtime directory."
	case "id-map-denied":
		return "The user or group mapping failed. Directory permissions cannot resolve it."
	case "storage-readonly":
		return "Container storage is read-only. Preserve the existing store."
	case "runroot-mismatch":
		return "The requested runtime root conflicts with the existing container database."
	case "driver-mismatch":
		return "The requested storage driver conflicts with the existing container database."
	}
	return ""
}
