package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/startvibecoding/go-ripgrep/pkg/globset"
	"github.com/startvibecoding/go-ripgrep/pkg/ignore"
	"github.com/startvibecoding/go-ripgrep/pkg/matcher"
	"github.com/startvibecoding/go-ripgrep/pkg/printer"
	"github.com/startvibecoding/go-ripgrep/pkg/searcher"
)

const (
	maxGrepOutputBytes  = 200000
	maxGrepContextLines = 20
)

// GrepTool searches file contents using the go-ripgrep SDK.
type GrepTool struct {
	registry *Registry
}

// NewGrepTool creates a new grep tool.
func NewGrepTool(r *Registry) *GrepTool {
	return &GrepTool{registry: r}
}

func (t *GrepTool) Name() string { return "grep" }

func (t *GrepTool) Description() string {
	return "Search file contents using regex or literal patterns. Returns matching lines with file paths and line numbers, with optional context lines. Invalid regex patterns automatically fall back to literal search unless literal is explicitly set."
}

func (t *GrepTool) PromptSnippet() string {
	return "Search file contents for patterns (preferred for code search, respects .gitignore)"
}

func (t *GrepTool) PromptGuidelines() []string {
	return nil
}

func (t *GrepTool) Parameters() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"pattern": {
				"type": "string",
				"description": "Regex pattern to search for. Invalid regex patterns automatically fall back to literal search."
			},
			"path": {
				"type": "string",
				"description": "Directory or file to search in (default: current directory)"
			},
			"include": {
				"type": "string",
				"description": "File pattern to include (e.g. '*.go'); ignored when glob is set"
			},
			"glob": {
				"type": "string",
				"description": "File glob filter relative to path (e.g. 'src/**/*.go'); takes precedence over include"
			},
			"ignoreCase": {
				"type": "boolean",
				"description": "Case-insensitive search (default false)"
			},
			"literal": {
				"type": "boolean",
				"description": "Treat pattern as a literal string instead of regex (default false)"
			},
			"context": {
				"type": "integer",
				"minimum": 0,
				"maximum": 20,
				"description": "Number of lines to show before and after each match (default 0, max 20)"
			},
			"maxResults": {
				"type": "integer",
				"description": "Maximum number of matching lines, excluding context (default 100)"
			}
		},
		"required": ["pattern"]
	}`)
}

func (t *GrepTool) Execute(ctx context.Context, params map[string]any) (ToolResult, error) {
	pattern, _ := params["pattern"].(string)
	if pattern == "" {
		return ToolResult{}, fmt.Errorf("pattern is required")
	}

	searchPath := t.registry.GetWorkDir()
	if v, ok := params["path"].(string); ok && v != "" {
		searchPath = v
	}
	resolvedSearchPath, err := t.registry.ResolveToolPath(ctx, searchPath, false)
	if err != nil {
		return ToolResult{}, fmt.Errorf("invalid path: %w", err)
	}
	searchPath = resolvedSearchPath
	if _, err := os.Stat(searchPath); err != nil {
		return ToolResult{}, fmt.Errorf("invalid path: %w", err)
	}

	include, _ := params["include"].(string)
	if glob, _ := params["glob"].(string); glob != "" {
		include = glob
	}
	ignoreCase, _ := params["ignoreCase"].(bool)
	literal, _ := params["literal"].(bool)
	contextLines, err := optionalNonNegativeInt(params, "context", 0, maxGrepContextLines)
	if err != nil {
		return ToolResult{}, err
	}
	maxResults := 100
	if v, ok := params["maxResults"].(float64); ok && v > 0 {
		maxResults = int(v)
	}

	m, err := matcher.BuildMatcher(pattern, literal, ignoreCase, false)
	literalFallback := false
	if err != nil && !literal {
		// Tool callers may provide literal code containing regex metacharacters.
		m, err = matcher.BuildMatcher(pattern, true, ignoreCase, false)
		literalFallback = err == nil
	}
	if err != nil {
		return ToolResult{}, fmt.Errorf("grep search failed: %w", err)
	}

	var includeGlob *globset.GlobSet
	if include != "" {
		var err error
		includeGlob, err = globset.NewGlobSet([]string{include})
		if err != nil {
			return ToolResult{}, fmt.Errorf("grep search failed: %w", err)
		}
	}

	searchCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	files, err := t.collectGrepFiles(searchCtx, searchPath, includeGlob)
	if err != nil {
		return ToolResult{}, fmt.Errorf("grep search failed: %w", err)
	}

	// Search files concurrently. Each worker owns its Searcher because Searcher
	// keeps reusable line buffers and is not safe to share between goroutines.
	workerCount := runtime.NumCPU()
	if workerCount > 8 {
		workerCount = 8
	}
	if workerCount > len(files) {
		workerCount = len(files)
	}
	if workerCount == 0 {
		workerCount = 1
	}

	type grepResult struct {
		index   int
		results []*printer.FileResult
	}
	resultCh := make(chan grepResult, workerCount*2)
	searchErrCh := make(chan error, 1)
	fileCh := make(chan struct {
		index int
		file  grepFile
	}, workerCount*2)
	var workers sync.WaitGroup
	for i := 0; i < workerCount; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			workerSearcher := searcher.NewSearcher(m, contextLines, contextLines, 0, false)
			workerSearcher.SetContext(searchCtx)
			for {
				select {
				case <-searchCtx.Done():
					return
				case job, ok := <-fileCh:
					if !ok {
						return
					}
					results, err, panicErr := searchGrepFile(workerSearcher, job.file.Path)
					if panicErr != nil {
						select {
						case searchErrCh <- panicErr:
						default:
						}
						cancel()
						return
					}
					if err != nil {
						continue
					}
					select {
					case resultCh <- grepResult{index: job.index, results: results}:
					case <-searchCtx.Done():
						return
					}
				}
			}
		}()
	}
	go func() {
		for i, file := range files {
			select {
			case fileCh <- struct {
				index int
				file  grepFile
			}{index: i, file: file}:
			case <-searchCtx.Done():
				close(fileCh)
				return
			}
		}
		close(fileCh)
	}()
	go func() {
		workers.Wait()
		close(resultCh)
	}()

	resultsByIndex := make(map[int][]*printer.FileResult, workerCount)
	collectedMatches := 0
	for result := range resultCh {
		resultsByIndex[result.index] = result.results
		for _, res := range result.results {
			if res == nil {
				continue
			}
			for _, match := range res.Matches {
				if !match.IsContext {
					collectedMatches++
				}
			}
		}
		if maxResults > 0 && collectedMatches >= maxResults {
			cancel()
		}
	}
	select {
	case err := <-searchErrCh:
		return ToolResult{}, fmt.Errorf("grep search failed: %w", err)
	default:
	}

	var lines []string
	bytesUsed := 0
	count := 0
	truncated := false
	for i := range files {
		for _, res := range resultsByIndex[i] {
			if res == nil {
				continue
			}
			for _, match := range res.Matches {
				if !match.IsContext && maxResults > 0 && count >= maxResults {
					truncated = true
					break
				}
				separator := ":"
				if match.IsContext {
					separator = "-"
				}
				line := fmt.Sprintf("%s%s%d%s%s", res.Path, separator, match.LineNum, separator, strings.TrimRight(match.Line, "\r\n"))
				if bytesUsed+len(line) > maxGrepOutputBytes {
					truncated = true
					break
				}
				lines = append(lines, line)
				bytesUsed += len(line)
				if !match.IsContext {
					count++
				}
			}
			if truncated {
				break
			}
		}
		if truncated {
			break
		}
	}

	if len(lines) == 0 {
		if truncated {
			return NewTextToolResult(fmt.Sprintf("... (truncated at %d bytes; no complete line fit)", maxGrepOutputBytes)), nil
		}
		if literalFallback {
			return NewTextToolResult("(invalid regex; fell back to literal search)\n(no matches found)"), nil
		}
		return NewTextToolResult("(no matches found)"), nil
	}

	output := strings.Join(lines, "\n")
	if literalFallback {
		output = "(invalid regex; fell back to literal search)\n" + output
	}
	if truncated {
		if maxResults > 0 && count >= maxResults {
			output += fmt.Sprintf("\n... (truncated, showing first %d results)", maxResults)
		} else {
			output += fmt.Sprintf("\n... (truncated at %d bytes)", maxGrepOutputBytes)
		}
	}

	return NewTextToolResult(output), nil
}

type grepFile struct {
	Path string
	Rel  string
}

// searchGrepFile contains panics from the third-party searcher at the tool
// boundary. Some matcher builds panic on invalid UTF-8; returning an error keeps
// a malformed or binary file from terminating the Agent process.
func searchGrepFile(searcher *searcher.Searcher, path string) (results []*printer.FileResult, err error, panicErr error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			results = nil
			panicErr = fmt.Errorf("search %s: %v", path, recovered)
		}
	}()
	results, err = searcher.SearchFile(path)
	return results, err, nil
}

func (t *GrepTool) collectGrepFiles(ctx context.Context, root string, includeGlob *globset.GlobSet) ([]grepFile, error) {
	info, err := os.Lstat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		if shouldIncludeGrepPath(root, filepath.Base(root), includeGlob) {
			return []grepFile{{Path: root, Rel: filepath.Base(root)}}, nil
		}
		return nil, nil
	}

	stack := ignore.NewIgnoreStack(false, false, 0)
	stack.LoadBaseRules(root)

	var files []grepFile
	err = t.walkGrepDir(ctx, root, root, stack, includeGlob, &files)
	if err != nil {
		return nil, err
	}
	return files, nil
}

func (t *GrepTool) walkGrepDir(ctx context.Context, root, dir string, stack *ignore.IgnoreStack, includeGlob *globset.GlobSet, files *[]grepFile) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	if err := stack.Push(dir); err != nil {
		return err
	}
	defer stack.Pop()

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		// Symlink entries are never traversed or searched: a workspace symlink
		// can point at host files outside the session roots.
		if entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		isDir := entry.IsDir()
		if t.registry.checkFileAccess(ctx, path, false) != nil || stack.IsIgnored(path, isDir) {
			continue
		}
		if isDir {
			if err := t.walkGrepDir(ctx, root, path, stack.Clone(), includeGlob, files); err != nil {
				return err
			}
			continue
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			rel = filepath.Base(path)
		}
		if shouldIncludeGrepPath(path, rel, includeGlob) {
			*files = append(*files, grepFile{Path: path, Rel: rel})
		}
	}
	return nil
}

func shouldIncludeGrepPath(path, rel string, includeGlob *globset.GlobSet) bool {
	if ignore.ShouldIgnoreByType(filepath.Base(path), nil, nil) {
		return false
	}
	if includeGlob == nil {
		return true
	}
	return !includeGlob.MatchGlobFilter(filepath.ToSlash(rel))
}
