package agent

import (
	"strings"
	"testing"
)

func TestBuildSystemPromptPreservesProjectGuidelineDuplicates(t *testing.T) {
	const duplicate = "- repeat this project rule"
	prompt := BuildSystemPrompt("agent", nil, "/tmp", duplicate+"\n"+duplicate, duplicate+"\n"+duplicate, nil, nil, false, false, false)
	if got := strings.Count(prompt, duplicate); got != 4 {
		t.Fatalf("project guideline occurrences = %d, want 4", got)
	}
}

func TestRenderSystemPromptSectionsEmpty(t *testing.T) {
	if got := renderSystemPromptSections(nil); got != "" {
		t.Fatalf("renderSystemPromptSections(nil) = %q, want empty", got)
	}
}

func TestBuildSystemPromptEscapesAlreadyEscapedText(t *testing.T) {
	prompt := BuildSystemPrompt("agent", nil, "/tmp", "&lt;project_rule&gt;", "", nil, nil, false, false, false)
	if !strings.Contains(prompt, "&amp;lt;project_rule&amp;gt;") {
		t.Fatalf("already escaped input was double-decoded: %s", prompt)
	}
	if strings.Contains(prompt, "<project_rule>") {
		t.Fatalf("project input escaped its section: %s", prompt)
	}
}
