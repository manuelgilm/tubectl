package prompting

import (
	"strings"
	"testing"
)

func TestRenderTemplate(t *testing.T) {
	tests := []struct {
		name     string
		template string
		want     string
	}{
		{
			name:     "single braces",
			template: "C={comment} T={transcript}",
			want:     "C=hello T=world",
		},
		{
			name:     "double braces",
			template: "C={{comment}} T={{transcript}}",
			want:     "C=hello T=world",
		},
		{
			name:     "mixed",
			template: "{{comment}} / {transcript}",
			want:     "hello / world",
		},
		{
			name:     "no placeholders",
			template: "static prompt",
			want:     "static prompt",
		},
		{
			name:     "repeated",
			template: "{{comment}} and {comment}",
			want:     "hello and hello",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := RenderTemplate(tt.template, "hello", "world")
			if got != tt.want {
				t.Errorf("RenderTemplate() = %q, want %q", got, tt.want)
			}
			if strings.Contains(got, "{{") || strings.Contains(got, "}}") {
				t.Errorf("RenderTemplate() left double braces: %q", got)
			}
		})
	}
}

func TestRenderSystemTemplate(t *testing.T) {
	got := RenderSystemTemplate("C={{comment}} T={{transcript}}", "world")
	want := "C=" + CommentInUserMessage + " T=world"
	if got != want {
		t.Errorf("RenderSystemTemplate() = %q, want %q", got, want)
	}
	if strings.Contains(got, "{{") || strings.Contains(got, "}}") {
		t.Errorf("RenderSystemTemplate() left double braces: %q", got)
	}
}
