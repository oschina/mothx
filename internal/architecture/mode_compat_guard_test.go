package architecture

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

var (
	legacyModeIdentifier = regexp.MustCompile(`\bModePlan\b`)
	legacyModeList       = regexp.MustCompile(`(?m)(serveModes|Modes)\s*=\s*\[\]string\{[^}]*"plan"`)
)

// TestAdaptersDoNotParseLegacyPlanMode keeps historical plan/router
// compatibility inside internal/agentruntime. Client/adapters must not
// independently enumerate the removed plan mode or expose it as a new
// selectable default.
func TestAdaptersDoNotParseLegacyPlanMode(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate architecture guard")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	adapterRoots := []string{"internal/acp", "internal/serve", "internal/tui", "cmd", "native"}
	var violations []string
	for _, dir := range adapterRoots {
		base := filepath.Join(root, dir)
		err := filepath.Walk(base, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				switch info.Name() {
				case ".git", "node_modules", "dist", "build":
					return filepath.SkipDir
				}
				return nil
			}
			if filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if legacyModeIdentifier.Match(content) {
				violations = append(violations, fmt.Sprintf("%s: adapters must use the shared agentruntime mode compatibility path instead of referencing ModePlan", rel))
			}
			if legacyModeList.Match(content) {
				violations = append(violations, fmt.Sprintf("%s: selectable mode list must contain only agent, yolo, and os", rel))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(violations) > 0 {
		t.Fatalf("legacy plan mode leaked into adapters:\n- %s", strings.Join(violations, "\n- "))
	}
}
