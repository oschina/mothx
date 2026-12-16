package provider

import (
	"bufio"
	"strings"
	"testing"
)

func TestSSEDataReaderSupportsMultiLineAndLegacyOneLineFrames(t *testing.T) {
	input := "event: message\ndata: {\"a\":\n" +
		"data: 1}\n\n" +
		"data: {\"b\":2}\n" +
		"data: [DONE]\n"
	reader := NewSSEDataReader(strings.NewReader(input), MaxSSELineBytes)
	var got []string
	for reader.Next() {
		got = append(got, reader.Data())
	}
	if err := reader.Err(); err != nil {
		t.Fatal(err)
	}
	want := []string{"{\"a\":\n1}", "{\"b\":2}", "[DONE]"}
	if len(got) != len(want) {
		t.Fatalf("payloads = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("payload[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestReadLineWithinRejectsOversizedLine(t *testing.T) {
	reader := bufio.NewReaderSize(strings.NewReader(strings.Repeat("x", 100)+"\n"), 16)
	if _, err := ReadLineWithin(reader, 50); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("ReadLineWithin error = %v, want size error", err)
	}
}

func TestSSEFrameBudget(t *testing.T) {
	for _, prefix := range []string{"", "event: message\n"} {
		reader := NewSSEDataReader(strings.NewReader(prefix+strings.Repeat("data: abcdefgh\n", 4)+"\n"), 32)
		if reader.Next() || reader.Err() == nil || reader.Next() {
			t.Fatal("oversized frame accepted")
		}
	}
	reader := NewSSEDataReader(strings.NewReader("data: [\ndata: 1]\n\ndata: [DONE]\n"), 32)
	if !reader.Next() || reader.Data() != "[\n1]" || !reader.Next() || reader.Data() != "[DONE]" {
		t.Fatal("lost frame boundary")
	}
}
