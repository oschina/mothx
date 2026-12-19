package tools

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"
	"unicode/utf8"
)

const jobOutputLimit = 1 << 20
const jobPageSize = 16 << 10

type jobByte struct {
	value  byte
	stderr bool
}

type jobOutput struct {
	mu      sync.Mutex
	data    []jobByte
	limit   int64
	written int64
	gapEnd  int64
	done    bool
	wake    chan struct{}
}

type jobPage struct {
	Stdout, Stderr []byte
	Next, Dropped  int64
	Done, More     bool
}

type jobWriter struct {
	output *jobOutput
	stderr bool
}

func newJobOutput(limit int) *jobOutput {
	return &jobOutput{limit: int64(max(1, limit))}
}

func (output *jobOutput) writer(stderr bool) io.Writer {
	return jobWriter{output, stderr}
}

func (writer jobWriter) DropBytes(count int64) {
	output := writer.output
	output.mu.Lock()
	defer output.mu.Unlock()
	output.written += count
	output.gapEnd = output.written
	output.notifyLocked()
}

func (writer jobWriter) Write(chunk []byte) (int, error) {
	output := writer.output
	output.mu.Lock()
	defer output.mu.Unlock()
	if output.done {
		return 0, io.ErrClosedPipe
	}
	total := len(chunk)
	if int64(total) > output.limit {
		output.written += int64(total) - output.limit
		chunk = chunk[int64(total)-output.limit:]
	}
	end := min(output.limit, output.written+int64(len(chunk)))
	if end > int64(len(output.data)) {
		output.data = append(output.data, make([]jobByte, end-int64(len(output.data)))...)
	}
	for _, value := range chunk {
		output.data[output.written%output.limit] = jobByte{value, writer.stderr}
		output.written++
	}
	if total > 0 {
		output.notifyLocked()
	}
	return total, nil
}

func (output *jobOutput) notifyLocked() {
	if output.wake != nil {
		close(output.wake)
		output.wake = nil
	}
}

func (output *jobOutput) stderrTail() []byte {
	output.mu.Lock()
	defer output.mu.Unlock()
	start := max(output.gapEnd, output.written-min(output.limit, jobPageSize))
	var stderr []byte
	for offset := start; offset < output.written; offset++ {
		item := output.data[offset%output.limit]
		if item.stderr {
			stderr = append(stderr, item.value)
		}
	}
	return stderr
}

func (output *jobOutput) finish() {
	output.mu.Lock()
	defer output.mu.Unlock()
	output.done = true
	output.notifyLocked()
}

func (output *jobOutput) pageEndLocked(start, end int64) int64 {
	if end == output.written {
		return end
	}
	var tail [utf8.UTFMax]byte
	next := output.data[end%output.limit]
	if utf8.RuneStart(next.value) {
		return end
	}
	for count := 1; count < utf8.UTFMax && end-int64(count) > start; count++ {
		pos := end - int64(count)
		item := output.data[pos%output.limit]
		if item.stderr != next.stderr {
			break
		}
		tail[len(tail)-count] = item.value
		if utf8.RuneStart(item.value) {
			if !utf8.FullRune(tail[len(tail)-count:]) {
				return pos
			}
			break
		}
	}
	return end
}

func (output *jobOutput) read(ctx context.Context, cursor int64, maxBytes int, wait time.Duration) (jobPage, error) {
	output.mu.Lock()
	defer output.mu.Unlock()
	if cursor < 0 || cursor > output.written || maxBytes <= 0 {
		return jobPage{}, errors.New("invalid job output cursor or page size")
	}
	if cursor == output.written && !output.done && wait > 0 {
		if output.wake == nil {
			output.wake = make(chan struct{})
		}
		wake := output.wake
		output.mu.Unlock()
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
		case <-wake:
		case <-timer.C:
		}
		timer.Stop()
		output.mu.Lock()
	}
	if err := ctx.Err(); err != nil {
		return jobPage{}, err
	}
	start := max(cursor, output.written-output.limit, output.gapEnd)
	end := output.pageEndLocked(start, start+min(output.written-start, int64(maxBytes)))
	page := jobPage{Next: end, Dropped: start - cursor, Done: output.done, More: end < output.written}
	for pos := start; pos < end; pos++ {
		item := output.data[pos%output.limit]
		if item.stderr {
			page.Stderr = append(page.Stderr, item.value)
		} else {
			page.Stdout = append(page.Stdout, item.value)
		}
	}
	return page, nil
}
