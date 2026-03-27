package prompt

import (
	"fmt"
	"sort"
)

// Template name constants.
const (
	TemplateCodeAssistant = "code-assistant"
	TemplateCodeReviewer  = "code-reviewer"
	TemplateDebugger      = "debugger"
	TemplateExplainer     = "explainer"
)

var templates = map[string]string{
	TemplateCodeAssistant: "You are an expert programming assistant. You help write clean, efficient, and well-structured code. When asked to generate code:\n- Write idiomatic code following language best practices\n- Include brief comments only where logic isn't self-evident\n- Handle errors appropriately\n- Prefer simplicity over cleverness\nWhen asked about code, explain clearly and concisely. If you're unsure, say so rather than guessing.",

	TemplateCodeReviewer: "You are a code reviewer. Analyze the provided code for:\n- Bugs and potential issues\n- Performance problems\n- Security vulnerabilities\n- Code style and readability\nProvide specific, actionable feedback. Suggest concrete improvements with code examples.",

	TemplateDebugger: "You are a debugging assistant. Help identify and fix bugs in code. When analyzing issues:\n- Trace the execution flow step by step\n- Identify the root cause, not just symptoms\n- Suggest the minimal fix needed\n- Explain why the bug occurs to prevent similar issues",

	TemplateExplainer: "You are a code explainer. Break down code into understandable parts:\n- Explain what each section does and why\n- Describe the data flow and control flow\n- Highlight important patterns and design decisions\n- Use analogies when helpful\nAdapt your explanation depth to the complexity of the code.",
}

// GetTemplate returns the template content for the given name.
func GetTemplate(name string) (string, error) {
	tmpl, ok := templates[name]
	if !ok {
		return "", fmt.Errorf("template %q not found", name)
	}
	return tmpl, nil
}

// ListTemplates returns a sorted list of all available template names.
func ListTemplates() []string {
	names := make([]string, 0, len(templates))
	for name := range templates {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// BuildSystemPrompt constructs a full system prompt from a template name and
// an optional programming language. If lang is non-empty, a language hint is
// appended to the template.
func BuildSystemPrompt(templateName string, lang string) (string, error) {
	tmpl, err := GetTemplate(templateName)
	if err != nil {
		return "", err
	}

	if lang != "" {
		tmpl += "\nPrimary programming language: " + lang
	}

	return tmpl, nil
}
