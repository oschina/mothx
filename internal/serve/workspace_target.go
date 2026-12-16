package serve

// Shared target resolution for every read-only workspace projection
// (git changes, files listing/preview). One owner for the "which directory is
// this panel about?" decision: session tabs resolve through the canonical
// activeSessionManager (the same GetSessionWorkDir contract as the terminal
// API), and draft tabs without a session row may supply an explicit path.
// Adapters must not grow per-panel fallbacks; new projections call these
// functions only. This file is a migration bridge: when ACP/Desktop gain the
// equivalent mothx/files/* projections, the resolver moves into
// internal/agentruntime alongside the Runtime-owned session identity and the
// allowlist entry here is removed.

import (
	"net/http"
	"path/filepath"
	"strings"

	"github.com/oschina/mothx/internal/util"
)

func sessionWorkDirTarget(sessions activeSessionManager, r *http.Request) (string, string) {
	q := r.URL.Query()
	return sessionWorkDirTargetFrom(q.Get("sessionId"), q.Get("path"), sessions)
}

// sessionWorkDirTarget projects the canonical session workdir, or validates a
// draft path against the configured allowed WorkDirs before exposing workspace
// files/git state.
func (rt *channelRuntime) sessionWorkDirTarget(sessions activeSessionManager, r *http.Request) (string, string) {
	dir, problem := sessionWorkDirTarget(sessions, r)
	if dir == "" || problem != "" {
		return dir, problem
	}
	if strings.TrimSpace(r.URL.Query().Get("sessionId")) != "" {
		return dir, ""
	}
	if rt == nil {
		return dir, ""
	}
	cfg := rt.configSnapshot()
	if cfg == nil {
		return dir, ""
	}
	if cfg.API.AllowedWorkDirs != nil {
		if err := cfg.API.ValidateWorkDir(dir); err != nil {
			return "", err.Error()
		}
		return dir, ""
	}
	if len(cfg.Security.AllowedWorkDirs) > 0 {
		for _, allowed := range cfg.Security.AllowedWorkDirs {
			within, err := util.IsWithinPath(allowed, dir)
			if err == nil && within {
				return dir, ""
			}
		}
		return "", "directory is not in allowed_work_dirs"
	}
	return dir, ""
}

func sessionWorkDirTargetFrom(rawSessionID, rawPath string, sessions activeSessionManager) (string, string) {
	if id := strings.TrimSpace(rawSessionID); id != "" {
		if sessions == nil {
			return "", "session not found"
		}
		if cwd, err := sessions.GetSessionWorkDir(id); err == nil && cwd != "" {
			return cwd, ""
		}
		for _, info := range sessions.ListActiveSessions() {
			if info.ID == id && info.WorkDir != "" {
				return info.WorkDir, ""
			}
		}
		return "", "session not found"
	}
	path := strings.TrimSpace(rawPath)
	if path == "" {
		return "", "path or sessionId is required"
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err.Error()
	}
	return abs, ""
}
