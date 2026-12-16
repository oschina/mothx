package provider

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// SSEDataLine extracts the payload of an SSE "data:" field. Per the SSE spec
// the single space after the colon is optional; accepting both forms keeps
// compatibility with gateways that emit "data:{...}".
func SSEDataLine(line string) (string, bool) {
	if !strings.HasPrefix(line, "data:") {
		return "", false
	}
	data := strings.TrimPrefix(line, "data:")
	if strings.HasPrefix(data, " ") {
		data = data[1:]
	}
	return data, true
}

// MaxSSELineBytes bounds one physical SSE line accepted from an upstream.
const MaxSSELineBytes = 16 << 20

// SSEDataReader decodes an SSE byte stream into data payloads. It supports
// multi-line data frames terminated by a blank line, while preserving the
// legacy one-event-per-line form many OpenAI-compatible gateways emit.
type SSEDataReader struct {
	scanner        *bufio.Scanner
	data           strings.Builder
	hasData        bool
	maxFrame       int
	frameEventOrID bool
	current        string
	err            error
}

func NewSSEDataReader(r io.Reader, maxLine int) *SSEDataReader {
	if maxLine <= 0 {
		maxLine = MaxSSELineBytes
	}
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, min(64*1024, maxLine)), maxLine)
	return &SSEDataReader{scanner: scanner, maxFrame: maxLine}
}

// Data returns the payload produced by the most recent successful Next call.
func (r *SSEDataReader) Data() string { return r.current }

// Err returns the first scanner/read error, if any.
func (r *SSEDataReader) Err() error {
	if r == nil {
		return nil
	}
	return r.err
}

func (r *SSEDataReader) emitCurrent() bool {
	r.frameEventOrID = false
	if !r.hasData {
		return false
	}
	r.current = r.data.String()
	r.data.Reset()
	r.hasData = false
	return true
}

// Next reports whether another SSE data payload is available.
func (r *SSEDataReader) Next() bool {
	if r == nil || r.scanner == nil || r.err != nil {
		return false
	}
	for r.scanner.Scan() {
		line := strings.TrimSuffix(r.scanner.Text(), "\r")
		if line == "" {
			if r.emitCurrent() {
				return true
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, value := line, ""
		if colon := strings.IndexByte(line, ':'); colon >= 0 {
			field, value = line[:colon], line[colon+1:]
			if strings.HasPrefix(value, " ") {
				value = value[1:]
			}
		}
		switch field {
		case "event", "id":
			r.frameEventOrID = true
		case "data":
			first := !r.hasData
			remaining := r.maxFrame - r.data.Len()
			if !first {
				remaining--
			}
			if len(value) > remaining {
				r.err = fmt.Errorf("SSE frame exceeds %d bytes", r.maxFrame)
				r.data.Reset()
				return false
			}
			if !first {
				r.data.WriteByte('\n')
			}
			r.data.WriteString(value)
			r.hasData = true
			if first && !r.frameEventOrID && (value == "[DONE]" || json.Valid([]byte(value))) {
				return r.emitCurrent()
			}
		}
	}
	if err := r.scanner.Err(); err != nil {
		r.err = err
		return false
	}
	return r.emitCurrent()
}

// ReadLineWithin reads one newline-terminated line without allowing the
// assembled line to exceed max bytes. The returned line includes the delimiter
// when present.
func ReadLineWithin(reader *bufio.Reader, max int) (string, error) {
	if max <= 0 {
		max = MaxSSELineBytes
	}
	var buf []byte
	for {
		part, err := reader.ReadSlice('\n')
		if len(buf)+len(part) > max {
			return "", fmt.Errorf("SSE line exceeds %d bytes", max)
		}
		buf = append(buf, part...)
		if err == bufio.ErrBufferFull {
			continue
		}
		return string(buf), err
	}
}
