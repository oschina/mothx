package tools

import (
	"context"
	"errors"
	"io"
	"slices"
	"sort"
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

type jobGap struct {
	offset int64
	before int64
}

type jobOutput struct {
	mu            sync.Mutex
	data          []jobByte
	limit         int64
	written       int64
	skipped       int64
	gaps          []jobGap
	stderrStart   int64
	pendingStdout []byte
	pendingStderr []byte
	done          bool
	wake          chan struct{}
}

type jobPage struct {
	Stdout, Stderr []byte
	Next, Dropped  int64
	Done, More     bool
}

type jobWriter struct {
	output  *jobOutput
	stderr  bool
	pending *[]byte
}

func newJobOutput(limit int) *jobOutput {
	return &jobOutput{limit: int64(max(1, limit))}
}

func (output *jobOutput) writer(stderr bool) io.Writer {
	pending := &output.pendingStdout
	if stderr {
		pending = &output.pendingStderr
	}
	return jobWriter{output, stderr, pending}
}

func (writer jobWriter) DropBytes(count int64) {
	output := writer.output
	output.mu.Lock()
	defer output.mu.Unlock()
	if output.done || count <= 0 {
		return
	}
	if len(output.gaps) == 0 || output.gaps[len(output.gaps)-1].offset != output.written {
		output.gaps = append(output.gaps, jobGap{offset: output.written, before: output.written + output.skipped})
	}
	output.skipped += count + int64(len(*writer.pending))
	*writer.pending = nil
	if writer.stderr {
		output.stderrStart = output.written
	}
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
	if len(*writer.pending) != 0 {
		chunk = append(*writer.pending, chunk...)
		*writer.pending = nil
	}
	for index := len(chunk) - 1; index >= 0 && len(chunk)-index < utf8.UTFMax; index-- {
		if utf8.RuneStart(chunk[index]) {
			if !utf8.FullRune(chunk[index:]) {
				*writer.pending = append([]byte(nil), chunk[index:]...)
				chunk = chunk[:index]
			}
			break
		}
	}
	if len(chunk) > 0 {
		output.appendLocked(chunk, writer.stderr)
		output.notifyLocked()
	}
	return total, nil
}

func (output *jobOutput) appendLocked(chunk []byte, stderr bool) {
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
		output.data[output.written%output.limit] = jobByte{value, stderr}
		output.written++
	}
	for len(output.gaps) > 0 && output.gaps[0].offset <= output.written-output.limit {
		output.gaps = output.gaps[1:]
	}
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
	start := max(output.stderrStart, output.written-output.limit)
	var stderr []byte
	for offset := output.written - 1; offset >= start && len(stderr) < jobPageSize; offset-- {
		item := output.data[offset%output.limit]
		if item.stderr {
			stderr = append(stderr, item.value)
		}
	}
	slices.Reverse(stderr)
	return stderr
}

func (output *jobOutput) finish() {
	output.mu.Lock()
	defer output.mu.Unlock()
	output.appendLocked(output.pendingStdout, false)
	output.appendLocked(output.pendingStderr, true)
	output.pendingStdout, output.pendingStderr = nil, nil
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

func (output *jobOutput) pageWindowLocked(cursor int64) (start, end, skipped int64) {
	start = max(0, output.written-output.limit)
	end, skipped = output.written, output.skipped
	index := sort.Search(len(output.gaps), func(index int) bool {
		return output.gaps[index].before > cursor
	})
	if index > 0 {
		start = max(start, output.gaps[index-1].offset)
	}
	if index < len(output.gaps) {
		gap := output.gaps[index]
		end, skipped = gap.offset, gap.before-gap.offset
	}
	return max(start, cursor-skipped), end, skipped
}

func (output *jobOutput) read(ctx context.Context, cursor int64, maxBytes int, wait time.Duration) (jobPage, error) {
	output.mu.Lock()
	defer output.mu.Unlock()
	if cursor < 0 || cursor > output.written+output.skipped || maxBytes <= 0 {
		return jobPage{}, errors.New("invalid job output cursor or page size")
	}
	if cursor == output.written+output.skipped && !output.done && wait > 0 {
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
	start, stop, skipped := output.pageWindowLocked(cursor)
	end := output.pageEndLocked(start, start+min(stop-start, int64(maxBytes)))
	next := end + skipped
	page := jobPage{Next: next, Dropped: start + skipped - cursor, Done: output.done, More: next < output.written+output.skipped}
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
