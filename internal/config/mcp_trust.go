package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// projectMCPTrustFile is the user-global approval ledger for project-local
// mcp.json files. A project configuration can start arbitrary stdio processes,
// so opening an untrusted repository must not execute its MCP servers until the
// user explicitly approves that exact file content. Saving a project MCP
// configuration through the management paths (TUI, Serve API, ACP) records its
// digest here; editing the file afterwards invalidates the approval.
type projectMCPTrustFile struct {
	Projects map[string]string `json:"projects"`
}

func projectMCPTrustPath() string {
	return filepath.Join(ConfigDir(), "mcp-trust.json")
}

func normalizeTrustKey(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	return filepath.Clean(abs)
}

func projectMCPConfigDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// isProjectMCPConfigPath reports whether path is a project-local
// .mothx/mcp.json rather than the global user configuration.
func isProjectMCPConfigPath(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	if filepath.Base(abs) != "mcp.json" || filepath.Base(filepath.Dir(abs)) != ProjectDirName {
		return false
	}
	if global, err := filepath.Abs(GlobalMCPPath()); err == nil && filepath.Clean(abs) == filepath.Clean(global) {
		return false
	}
	return true
}

func loadProjectMCPTrust() projectMCPTrustFile {
	trust := projectMCPTrustFile{Projects: map[string]string{}}
	data, err := os.ReadFile(projectMCPTrustPath())
	if err != nil {
		return trust
	}
	if err := json.Unmarshal(data, &trust); err != nil || trust.Projects == nil {
		trust.Projects = map[string]string{}
	}
	return trust
}

func saveProjectMCPTrust(trust projectMCPTrustFile) error {
	dir := filepath.Dir(projectMCPTrustPath())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create MCP trust dir: %w", err)
	}
	data, err := json.MarshalIndent(trust, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal MCP trust: %w", err)
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, ".mcp-trust-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary MCP trust: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("set MCP trust permissions: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temporary MCP trust: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temporary MCP trust: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary MCP trust: %w", err)
	}
	if err := os.Rename(tmpPath, projectMCPTrustPath()); err != nil {
		return fmt.Errorf("replace MCP trust: %w", err)
	}
	return nil
}

func trustProjectMCPConfigData(path string, data []byte) error {
	return withConfigFileLock(projectMCPTrustPath(), func() error {
		trust := loadProjectMCPTrust()
		trust.Projects[normalizeTrustKey(path)] = projectMCPConfigDigest(data)
		return saveProjectMCPTrust(trust)
	})
}

// ProjectMCPConfigTrusted reports whether the project-local mcp.json at path
// has been explicitly approved with exactly its current content. Missing,
// unreadable, or changed files are untrusted.
func ProjectMCPConfigTrusted(path string) bool {
	if !isProjectMCPConfigPath(path) {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return trustedProjectData(path, data)
}

func LoadTrustedProjectMCPConfig(path string) (*MCPConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !isProjectMCPConfigPath(path) || !trustedProjectData(path, data) {
		return nil, nil
	}
	return parseMCPConfig(data)
}

func trustedProjectData(path string, data []byte) bool {
	trust := loadProjectMCPTrust()
	recorded, ok := trust.Projects[normalizeTrustKey(path)]
	if !ok || recorded == "" {
		return false
	}
	return recorded == projectMCPConfigDigest(data)
}

// TrustProjectMCPConfig records the user's approval for the current content of
// a project-local mcp.json and returns an error when the file cannot be read.
func TrustProjectMCPConfig(path string) error {
	if !isProjectMCPConfigPath(path) {
		return fmt.Errorf("not a project MCP config path: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read project MCP config: %w", err)
	}
	return trustProjectMCPConfigData(path, data)
}
