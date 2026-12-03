package tools

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/sandbox"
)

func TestChangedToolParameterSchemas(t *testing.T) {
	t.Run("ls", func(t *testing.T) {
		properties := toolParameterProperties(t, NewLsTool(NewRegistry(t.TempDir(), sandbox.NewNoneSandbox())))
		limit, ok := properties["limit"]
		if !ok {
			t.Fatal("ls schema missing limit")
		}
		if limit.Type != "integer" || limit.Minimum == nil || *limit.Minimum != 1 {
			t.Fatalf("ls limit schema = %+v", limit)
		}
	})

	t.Run("grep", func(t *testing.T) {
		properties := toolParameterProperties(t, NewGrepTool(NewRegistry(t.TempDir(), sandbox.NewNoneSandbox())))
		for _, name := range []string{"pattern", "path", "include", "maxResults", "glob", "ignoreCase", "literal", "context"} {
			if _, ok := properties[name]; !ok {
				t.Errorf("grep schema missing %s", name)
			}
		}
		for _, name := range []string{"glob", "ignoreCase", "literal"} {
			want := map[string]string{"glob": "string", "ignoreCase": "boolean", "literal": "boolean"}[name]
			if got := properties[name].Type; got != want {
				t.Errorf("grep %s type = %q, want %q", name, got, want)
			}
		}
		contextSchema := properties["context"]
		if contextSchema.Type != "integer" || contextSchema.Minimum == nil || *contextSchema.Minimum != 0 ||
			contextSchema.Maximum == nil || *contextSchema.Maximum != maxGrepContextLines {
			t.Fatalf("grep context schema = %+v", contextSchema)
		}
	})
}

type toolParameterSchema struct {
	Type    string   `json:"type"`
	Minimum *float64 `json:"minimum"`
	Maximum *float64 `json:"maximum"`
}

func toolParameterProperties(t *testing.T, tool Tool) map[string]toolParameterSchema {
	t.Helper()
	var schema struct {
		Properties map[string]toolParameterSchema `json:"properties"`
	}
	if err := json.Unmarshal(tool.Parameters(), &schema); err != nil {
		t.Fatalf("unmarshal %s parameters: %v", tool.Name(), err)
	}
	return schema.Properties
}

func TestOptionalIntInRange(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	tests := []struct {
		name    string
		value   any
		minimum int
		maximum int
		want    int
		wantErr bool
	}{
		{name: "int", value: 5, minimum: 0, maximum: 20, want: 5},
		{name: "int32", value: int32(5), minimum: 0, maximum: 20, want: 5},
		{name: "int64", value: int64(5), minimum: 0, maximum: 20, want: 5},
		{name: "float64", value: float64(5), minimum: 0, maximum: 20, want: 5},
		{name: "float32", value: float32(5), minimum: 0, maximum: 20, want: 5},
		{name: "minimum", value: float64(0), minimum: 0, maximum: 20, want: 0},
		{name: "maximum", value: float64(20), minimum: 0, maximum: 20, want: 20},
		{name: "max int", value: maxInt, minimum: 1, maximum: maxInt, want: maxInt},
		{name: "below minimum", value: -1, minimum: 0, maximum: 20, wantErr: true},
		{name: "above maximum", value: 21, minimum: 0, maximum: 20, wantErr: true},
		{name: "fraction", value: 1.5, minimum: 0, maximum: 20, wantErr: true},
		{name: "nan", value: math.NaN(), minimum: 0, maximum: 20, wantErr: true},
		{name: "positive infinity", value: math.Inf(1), minimum: 0, maximum: 20, wantErr: true},
		{name: "negative infinity", value: math.Inf(-1), minimum: 0, maximum: 20, wantErr: true},
		{name: "int64 overflow boundary", value: float64(1 << 63), minimum: 0, maximum: maxInt, wantErr: true},
		{name: "string", value: "5", minimum: 0, maximum: 20, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := optionalIntInRange(map[string]any{"value": tt.value}, "value", 7, tt.minimum, tt.maximum)
			if (err != nil) != tt.wantErr {
				t.Fatalf("optionalIntInRange(%v) error = %v, wantErr %v", tt.value, err, tt.wantErr)
			}
			if err == nil && got != tt.want {
				t.Fatalf("optionalIntInRange(%v) = %d, want %d", tt.value, got, tt.want)
			}
		})
	}

	got, err := optionalIntInRange(nil, "missing", 7, 0, 20)
	if err != nil || got != 7 {
		t.Fatalf("missing value = %d, %v; want default 7", got, err)
	}
}

func TestGrepToolExecuteMaxResultsExcludesContext(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sample.txt"), []byte("match one\nbetween\nmatch two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tool := NewGrepTool(NewRegistry(dir, sandbox.NewNoneSandbox()))
	result, err := tool.Execute(context.Background(), map[string]any{
		"pattern":    "match",
		"path":       ".",
		"context":    float64(1),
		"maxResults": float64(1),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := strings.Count(result.Text, "match "); got != 1 {
		t.Fatalf("matching lines = %d, want 1: %s", got, result.Text)
	}
	if !strings.Contains(result.Text, "between") || !strings.Contains(result.Text, "truncated") {
		t.Fatalf("expected context and truncation notice: %s", result.Text)
	}
}

func TestGrepToolExecuteNestedGlob(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "src", "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		"src/nested/match.go": "needle\n",
		"src/nested/skip.txt": "needle\n",
		"other.go":            "needle\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tool := NewGrepTool(NewRegistry(dir, sandbox.NewNoneSandbox()))
	result, err := tool.Execute(context.Background(), map[string]any{
		"pattern": "needle",
		"path":    ".",
		"glob":    "src/**/*.go",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(result.Text, "match.go") || strings.Contains(result.Text, "skip.txt") || strings.Contains(result.Text, "other.go") {
		t.Fatalf("nested glob matched wrong files: %s", result.Text)
	}
}

func TestSearchGrepFileContainsPanic(t *testing.T) {
	results, err, panicErr := searchGrepFile(nil, "invalid.txt")
	if panicErr == nil {
		t.Fatal("expected panic to be converted to panicErr")
	}
	if err != nil || results != nil {
		t.Fatalf("panic result = %v, %v; want nil results and no ordinary error", results, err)
	}
}

func TestGrepToolExecuteInvalidUTF8DoesNotPanic(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "invalid.txt"), []byte{0x0a, 0xbe, 0x89, 0x31, 0xe7, 0x30}, 0o644); err != nil {
		t.Fatal(err)
	}
	tool := NewGrepTool(NewRegistry(dir, sandbox.NewNoneSandbox()))
	result, err := tool.Execute(context.Background(), map[string]any{
		"pattern":    "1",
		"path":       ".",
		"ignoreCase": true,
		"literal":    true,
	})
	if err != nil {
		if !strings.Contains(err.Error(), "grep search failed") {
			t.Fatalf("unexpected search error: %v", err)
		}
		return
	}
	if strings.TrimSpace(result.Text) == "" {
		t.Fatal("successful search returned empty output")
	}
}

func TestGrepToolExecuteRejectsInvalidGlob(t *testing.T) {
	tool := NewGrepTool(NewRegistry(t.TempDir(), sandbox.NewNoneSandbox()))
	if _, err := tool.Execute(context.Background(), map[string]any{"pattern": "x", "glob": "["}); err == nil {
		t.Fatal("expected invalid glob error")
	}
}

func TestLsToolExecuteExactLimitDoesNotTruncate(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tool := NewLsTool(NewRegistry(dir, sandbox.NewNoneSandbox()))
	result, err := tool.Execute(context.Background(), map[string]any{"path": ".", "limit": float64(2)})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(result.Text, "truncated") {
		t.Fatalf("exact limit should not truncate: %s", result.Text)
	}
}
