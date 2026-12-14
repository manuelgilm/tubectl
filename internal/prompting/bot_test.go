package prompting

import (
	"strings"
	"testing"
)

func TestDefaultBotPromptText(t *testing.T) {
	text := DefaultBotPromptText("Great video!", "Transcript content here.")

	for _, want := range []string{
		"[Automated Reply] Gilsama-Bot",
		"write friendly and helpful replies",
		"Great video!",
		"Transcript content here.",
		"general request",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("expected prompt to contain %q, got:\n%s", want, text)
		}
	}

	if !strings.Contains(text, "Comment:\nGreat video!") {
		t.Errorf("expected comment after Comment: header, got:\n%s", text)
	}
}

func TestDefaultBotSystemText(t *testing.T) {
	text := DefaultBotSystemText("Transcript content here.")

	if !strings.Contains(text, CommentInUserMessage) {
		t.Errorf("expected comment marker in system prompt, got:\n%s", text)
	}
	if strings.Contains(text, "Great video!") {
		t.Errorf("system prompt must not embed a viewer comment")
	}
	if !strings.Contains(text, "Transcript content here.") {
		t.Errorf("system prompt missing transcript, got:\n%s", text)
	}
}

func TestBuildBotMessages(t *testing.T) {
	messages := BuildBotMessages("system text", "viewer comment")
	if len(messages) != 2 {
		t.Fatalf("got %d messages, want 2", len(messages))
	}
	if messages[0].Role != "system" || messages[0].Content != "system text" {
		t.Errorf("messages[0] = %+v, want system message", messages[0])
	}
	if messages[1].Role != "user" || messages[1].Content != "viewer comment" {
		t.Errorf("messages[1] = %+v, want user message", messages[1])
	}
}
