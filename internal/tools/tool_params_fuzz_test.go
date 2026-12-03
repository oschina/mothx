package tools

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/oschina/mothx/internal/sandbox"
)

func FuzzOptionalIntInRange(f *testing.F) {
	for _, seed := range []struct {
		raw  int64
		flt  float64
		kind uint8
	}{
		{0, 0, 0},
		{5, 5, 1},
		{20, 20, 2},
		{-1, -1, 3},
		{21, 21, 4},
		{0, 1.5, 3},
		{0, math.NaN(), 3},
		{0, math.Inf(1), 3},
		{0, 0, 5},
	} {
		f.Add(seed.raw, seed.flt, seed.kind)
	}

	f.Fuzz(func(t *testing.T, raw int64, flt float64, kind uint8) {
		var value any
		var valid bool
		switch kind % 6 {
		case 0:
			value = int(raw)
			valid = raw >= 0 && raw <= 20
		case 1:
			value = int32(raw)
			valid = raw >= 0 && raw <= 20
		case 2:
			value = raw
			valid = raw >= 0 && raw <= 20
		case 3:
			value = flt
			valid = !math.IsNaN(flt) && !math.IsInf(flt, 0) && math.Trunc(flt) == flt && flt >= 0 && flt <= 20
		case 4:
			value = float32(flt)
			asFloat := float64(float32(flt))
			valid = !math.IsNaN(asFloat) && !math.IsInf(asFloat, 0) && math.Trunc(asFloat) == asFloat && asFloat >= 0 && asFloat <= 20
		case 5:
			value = "5"
			valid = false
		}

		got, err := optionalIntInRange(map[string]any{"value": value}, "value", 7, 0, 20)
		if (err == nil) != valid {
			t.Fatalf("optionalIntInRange(%T(%v)) error = %v, valid = %v", value, value, err, valid)
		}
		if err == nil && (got < 0 || got > 20) {
			t.Fatalf("optionalIntInRange(%T(%v)) = %d outside range", value, value, got)
		}
	})
}

func FuzzGrepToolExecute(f *testing.F) {
	for _, seed := range []struct {
		content    string
		pattern    string
		ignoreCase bool
		literal    bool
		context    uint8
	}{
		{"", "x", false, false, 0},
		{"hello\nworld\n", "hello", false, false, 0},
		{"before\nHello\nafter\n", "hello", true, false, 1},
		{"value [ literal\n", "[", false, true, 0},
		{"one\ntwo\nthree\n", "two", false, false, 21},
		{"中文 🙂\n", "中文", false, false, 2},
	} {
		f.Add(seed.content, seed.pattern, seed.ignoreCase, seed.literal, seed.context)
	}

	f.Fuzz(func(t *testing.T, content, pattern string, ignoreCase, literal bool, contextLines uint8) {
		if len(content) > 4096 || len(pattern) > 256 {
			t.Skip()
		}
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "sample.txt"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		tool := NewGrepTool(NewRegistry(dir, sandbox.NewNoneSandbox()))
		params := map[string]any{
			"pattern":    pattern,
			"path":       ".",
			"ignoreCase": ignoreCase,
			"literal":    literal,
			"context":    float64(contextLines),
		}
		result, err := tool.Execute(context.Background(), params)
		if pattern == "" || contextLines > maxGrepContextLines {
			if err == nil {
				t.Fatalf("expected error for pattern %q, context %d", pattern, contextLines)
			}
			return
		}
		if err != nil {
			if !utf8.ValidString(content) {
				return
			}
			t.Fatalf("unexpected error for pattern %q, context %d: %v", pattern, contextLines, err)
		}
		if strings.TrimSpace(result.Text) == "" {
			t.Fatal("successful grep returned empty output")
		}
		replayed, err := tool.Execute(context.Background(), params)
		if err != nil {
			t.Fatalf("replay failed: %v", err)
		}
		if replayed.Text != result.Text {
			t.Fatalf("grep output is not deterministic:\nfirst: %q\nsecond: %q", result.Text, replayed.Text)
		}
	})
}
