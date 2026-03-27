package prompt

import (
	"strings"
	"testing"
)

func TestGetTemplate(t *testing.T) {
	names := []string{
		TemplateCodeAssistant,
		TemplateCodeReviewer,
		TemplateDebugger,
		TemplateExplainer,
	}

	for _, name := range names {
		tmpl, err := GetTemplate(name)
		if err != nil {
			t.Errorf("GetTemplate(%q): unexpected error: %v", name, err)
			continue
		}
		if tmpl == "" {
			t.Errorf("GetTemplate(%q): returned empty string", name)
		}
	}
}

func TestGetTemplateNotFound(t *testing.T) {
	_, err := GetTemplate("nonexistent")
	if err == nil {
		t.Error("GetTemplate(nonexistent) should return error")
	}
}

func TestListTemplates(t *testing.T) {
	list := ListTemplates()

	if len(list) != 4 {
		t.Fatalf("ListTemplates() returned %d items, want 4", len(list))
	}

	want := []string{
		TemplateCodeAssistant,
		TemplateCodeReviewer,
		TemplateDebugger,
		TemplateExplainer,
	}

	for i, name := range want {
		if list[i] != name {
			t.Errorf("ListTemplates()[%d] = %q, want %q", i, list[i], name)
		}
	}
}

func TestBuildSystemPrompt(t *testing.T) {
	// Without language
	prompt, err := BuildSystemPrompt(TemplateCodeAssistant, "")
	if err != nil {
		t.Fatalf("BuildSystemPrompt without lang: %v", err)
	}
	if strings.Contains(prompt, "Primary programming language") {
		t.Error("prompt without lang should not contain language hint")
	}

	// With language
	prompt, err = BuildSystemPrompt(TemplateCodeAssistant, "Go")
	if err != nil {
		t.Fatalf("BuildSystemPrompt with lang: %v", err)
	}
	if !strings.Contains(prompt, "Primary programming language: Go") {
		t.Error("prompt with lang should contain language hint")
	}

	// Non-existent template
	_, err = BuildSystemPrompt("nonexistent", "")
	if err == nil {
		t.Error("BuildSystemPrompt with bad template should return error")
	}
}
