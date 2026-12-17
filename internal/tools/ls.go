package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// LsTool lists directory contents.
type LsTool struct {
	registry *Registry
}

// NewLsTool creates a new ls tool.
func NewLsTool(r *Registry) *LsTool {
	return &LsTool{registry: r}
}

func (t *LsTool) Name() string { return "ls" }

func (t *LsTool) Description() string {
	return "List directory contents with details. Shows files and directories with sizes and types. Output is limited to 500 entries by default; use limit for a different maximum."
}

func (t *LsTool) PromptSnippet() string {
	return "List directory contents (preferred for directory inspection)"
}

func (t *LsTool) PromptGuidelines() []string {
	return nil
}

func (t *LsTool) Parameters() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"path": {
				"type": "string",
				"description": "Directory to list (default: current directory)"
			},
			"limit": {
				"type": "integer",
				"minimum": 1,
				"description": "Maximum number of entries to return (default 500)"
			}
		}
	}`)
}

func (t *LsTool) Execute(ctx context.Context, params map[string]any) (ToolResult, error) {
	limit, err := optionalPositiveInt(params, "limit", 500)
	if err != nil {
		return ToolResult{}, err
	}

	dirPath := t.registry.GetWorkDir()
	if v, ok := params["path"].(string); ok && v != "" {
		var err error
		if dirPath, err = t.registry.ResolveToolPath(ctx, v, false); err != nil {
			return ToolResult{}, fmt.Errorf("invalid path: %w", err)
		}
	}

	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return ToolResult{}, fmt.Errorf("read directory: %w", err)
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir() != entries[j].IsDir() {
			return entries[i].IsDir()
		}
		return entries[i].Name() < entries[j].Name()
	})

	var sb strings.Builder
	count := 0
	truncated := false
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || t.registry.checkFileAccess(ctx, filepath.Join(dirPath, name), false) != nil {
			continue
		}

		info, err := entry.Info()
		if err != nil {
			continue
		}

		if count >= limit {
			truncated = true
			break
		}
		if entry.IsDir() {
			sb.WriteString(fmt.Sprintf("  📁 %s/\n", name))
		} else {
			size := formatSize(info.Size())
			sb.WriteString(fmt.Sprintf("  📄 %s (%s)\n", name, size))
		}
		count++
	}

	if truncated {
		sb.WriteString(fmt.Sprintf("... (truncated, showing first %d entries)\n", limit))
	}
	result := sb.String()
	if result == "" {
		return NewTextToolResult("(empty directory)"), nil
	}
	return NewTextToolResult(result), nil
}

func optionalPositiveInt(params map[string]any, key string, defaultValue int) (int, error) {
	return optionalIntInRange(params, key, defaultValue, 1, int(^uint(0)>>1))
}

func optionalNonNegativeInt(params map[string]any, key string, defaultValue, maximum int) (int, error) {
	return optionalIntInRange(params, key, defaultValue, 0, maximum)
}

func optionalIntInRange(params map[string]any, key string, defaultValue, minimum, maximum int) (int, error) {
	value, ok := params[key]
	if !ok {
		return defaultValue, nil
	}
	switch typed := value.(type) {
	case int:
		return validateIntInRange(int64(typed), key, minimum, maximum)
	case int32:
		return validateIntInRange(int64(typed), key, minimum, maximum)
	case int64:
		return validateIntInRange(typed, key, minimum, maximum)
	case float64:
		return validateFloatIntInRange(typed, key, minimum, maximum)
	case float32:
		return validateFloatIntInRange(float64(typed), key, minimum, maximum)
	default:
		return 0, fmt.Errorf("%s must be an integer between %d and %d", key, minimum, maximum)
	}
}

func validateIntInRange(value int64, key string, minimum, maximum int) (int, error) {
	if value < int64(minimum) || value > int64(maximum) {
		return 0, fmt.Errorf("%s must be an integer between %d and %d", key, minimum, maximum)
	}
	return int(value), nil
}

func validateFloatIntInRange(value float64, key string, minimum, maximum int) (int, error) {
	// float64 cannot represent every int64. Reject the overflowing boundary
	// before conversion so a huge JSON number cannot become a negative limit.
	if math.IsNaN(value) || math.IsInf(value, 0) || math.Trunc(value) != value ||
		value < float64(minimum) || value > float64(maximum) || value >= float64(1<<63) {
		return 0, fmt.Errorf("%s must be an integer between %d and %d", key, minimum, maximum)
	}
	return int(int64(value)), nil
}

func formatSize(bytes int64) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
	)
	switch {
	case bytes >= GB:
		return fmt.Sprintf("%.1fGB", float64(bytes)/float64(GB))
	case bytes >= MB:
		return fmt.Sprintf("%.1fMB", float64(bytes)/float64(MB))
	case bytes >= KB:
		return fmt.Sprintf("%.1fKB", float64(bytes)/float64(KB))
	default:
		return fmt.Sprintf("%dB", bytes)
	}
}
