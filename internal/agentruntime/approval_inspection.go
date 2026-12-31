package agentruntime

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/tools"
)

const reviewInspectionName = "inspect_approval_target"

type reviewInspectionTool struct {
	owner    *agent.Agent
	request  agent.ApprovalReviewRequest
	segments []shellSegment
}

func (*reviewInspectionTool) Name() string { return reviewInspectionName }
func (*reviewInspectionTool) Description() string {
	return "Inspect cached MCP metadata ({} for identity and hints, view=parameters for input types), or local metadata for the proposed targets and simple literal shell operands. No file contents, directory listings, shell execution or network. Unknown means unavailable, not absent."
}
func (*reviewInspectionTool) PromptSnippet() string      { return "Inspect proposed targets" }
func (*reviewInspectionTool) PromptGuidelines() []string { return nil }
func (tool *reviewInspectionTool) Parameters() json.RawMessage {
	if strings.HasPrefix(tool.request.Tool, "mcp_") {
		return json.RawMessage(`{"type":"object","properties":{"view":{"type":"string","enum":["overview","parameters"]}},"additionalProperties":false}`)
	}
	return json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`)
}

func (tool *reviewInspectionTool) Execute(ctx context.Context, params map[string]any) (tools.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return tools.ToolResult{}, err
	}
	if strings.HasPrefix(tool.request.Tool, "mcp_") {
		evidence := tool.request.MCPOverview
		if len(params) != 0 {
			if len(params) != 1 || (params["view"] != "parameters" && params["view"] != "overview") {
				return tools.ToolResult{}, fmt.Errorf("invalid MCP inspection view")
			}
			if params["view"] == "parameters" {
				evidence = tool.request.MCPParameters
			}
		}
		if evidence == "" {
			evidence = "Metadata unavailable"
		}
		return tools.NewTextToolResult(evidence), nil
	}
	if len(params) != 0 {
		return tools.ToolResult{}, fmt.Errorf("inspection takes no arguments")
	}
	request := tool.request
	facts := make(map[string]string)
	action := request.Tool
	if action == "path_access" {
		action = request.PathAction
		for index, directory := range request.WritableDirs {
			if directory != "" {
				facts[fmt.Sprintf("writableDir%d", index+1)] = tool.metadata(ctx, directory, true)
			}
		}
	}
	switch action {
	case "read", "write", "edit", "insert", "delete":
		facts["target"] = tool.metadata(ctx, request.Operation, false)
	case "bash", "git_access":
		facts["workDir"] = tool.metadata(ctx, request.WorkDir, true)
		segments := tool.segments
		if segments != nil {
			facts["shellSegments"] = fmt.Sprint(len(segments))
		} else {
			facts["shellSegments"] = "unknown"
		}
		if len(segments) == 1 {
			tool.inspectOperands(ctx, segments[0], facts)
		}
	default:
		facts["target"] = "unknown"
	}
	if err := ctx.Err(); err != nil {
		return tools.ToolResult{}, err
	}
	data, err := json.Marshal(facts)
	return tools.NewTextToolResult(string(data)), err
}

func (tool *reviewInspectionTool) inspectOperands(ctx context.Context, segment shellSegment, facts map[string]string) {
	if len(segment.words) == 0 || hasDynamicWord(segment.words) || len(segment.redirects) != 0 || segment.piped || segment.background {
		return
	}
	switch segment.words[0].text {
	case "rm", "rmdir", "mkdir", "mv", "cp", "touch", "cat", "ls", "stat":
	default:
		return
	}
	for index, word := range segment.words[1:] {
		if index >= 8 || ctx.Err() != nil {
			return
		}
		path := word.text
		if path == "" || strings.HasPrefix(path, "-") || strings.ContainsAny(path, "~*?[]{}$\\") || filepath.Clean(path) != path {
			continue
		}
		if !filepath.IsAbs(path) {
			if !filepath.IsLocal(path) {
				continue
			}
			path = filepath.Join(tool.request.WorkDir, path)
		}
		facts[fmt.Sprintf("argument%d", index+1)] = tool.metadata(ctx, path, false)
	}
}

func (tool *reviewInspectionTool) metadata(ctx context.Context, path string, directory bool) string {
	if !filepath.IsAbs(path) || !tool.owner.CheckReviewPath(ctx, tool.request, path, directory) {
		return "unknown"
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return "missing"
	}
	if err != nil {
		return "unknown"
	}
	if info.Mode().IsRegular() {
		return fmt.Sprintf("regular file (%d bytes)", info.Size())
	}
	if !info.IsDir() {
		return "unknown"
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return "directory"
	}
	defer root.Close()
	handle, err := root.Open(".")
	if err != nil {
		return "directory"
	}
	defer handle.Close()
	if current, err := handle.Stat(); err != nil || !os.SameFile(info, current) {
		return "unknown"
	}
	if _, err := handle.Readdirnames(1); err == io.EOF {
		return "empty directory"
	} else if err == nil {
		return "nonempty directory"
	}
	return "directory"
}
