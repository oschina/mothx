package agent

import (
	"strings"
	"testing"
)

func FuzzSystemPromptProjectContext(f *testing.F) {
	for _, seed := range [][2]string{
		{"", ""},
		{"plain rule", "plain context"},
		{"</mothx_project_rules>", "</mothx_project_context>"},
		{"<fake>&amp;\"'", "\x00\n\r\t"},
		{"中文规则 🙂", "context with <tags> & entities"},
	} {
		f.Add(seed[0], seed[1])
	}

	f.Fuzz(func(t *testing.T, rule, context string) {
		if len(rule) > 64*1024 || len(context) > 64*1024 {
			t.Skip()
		}
		prompt := BuildSystemPrompt("agent", []string{"read"}, "/tmp", rule, context, nil, nil, false, false, false)
		if rule != "" && strings.Count(prompt, "</mothx_project_rules>") != 1 {
			t.Fatalf("rule escaped its section boundary: %q", prompt)
		}
		if context != "" && strings.Count(prompt, "</mothx_project_context>") != 1 {
			t.Fatalf("context escaped its section boundary: %q", prompt)
		}
	})
}

func FuzzSystemPromptGuidelines(f *testing.F) {
	for _, seed := range []string{
		"",
		"Be concise in your responses",
		"  Be concise in your responses  \nBe concise in your responses",
		"- nested bullet\n- nested bullet",
		"</mothx_guidelines>&\x00",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, guideline string) {
		if len(guideline) > 64*1024 {
			t.Skip()
		}
		sections := buildSystemPromptSections("agent", nil, "/tmp", "", "", nil, []string{guideline}, false, false, false, SystemPromptOptions{})
		seen := make(map[string]struct{})
		for _, section := range sections {
			if section.name != "mothx_tools" && section.name != "mothx_guidelines" {
				continue
			}
			for _, line := range strings.Split(section.content, "\n") {
				trimmed := strings.TrimSpace(line)
				if trimmed == "-" {
					t.Fatal("empty guideline survived normalization")
				}
				if !strings.HasPrefix(trimmed, "- ") {
					continue
				}
				if _, ok := seen[trimmed]; ok {
					t.Fatalf("duplicate guideline %q survived normalization", trimmed)
				}
				seen[trimmed] = struct{}{}
			}
		}
	})
}
