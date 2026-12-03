package openaiapi_test

import (
	"testing"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/serve"
)

// Serve's API default mode is user configuration too. A router value must not
// make session construction fail, and it must not be widened to full access.
func TestServeRouterDefaultModeResolvesReadOnly(t *testing.T) {
	cfg := serve.DefaultConfig()
	cfg.API.DefaultMode = "router"

	mode, err := agentruntime.PolicyForSource(agentruntime.SourceWebUI, cfg.API.DefaultMode).ResolveMode("", "")
	if err != nil {
		t.Fatalf("resolving a router serve default failed: %v", err)
	}
	if mode == "router" {
		t.Fatal("serve resolved router as an effective default without a worker binding")
	}
	if mode != agentruntime.ModePlan {
		t.Fatalf("serve default resolved to %q, want the read-only %q", mode, agentruntime.ModePlan)
	}
}

// An explicit router request is no longer a valid mode: Router mode has been
// removed, so the resolver rejects it instead of silently downgrading it.
func TestServeExplicitRouterRequestIsRejected(t *testing.T) {
	if _, err := agentruntime.PolicyForSource(agentruntime.SourceWebUI, "yolo").ResolveMode("", "router"); err == nil {
		t.Fatal("an explicit router request was accepted after Router mode removal")
	}
}
