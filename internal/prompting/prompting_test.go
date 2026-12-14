package prompting

import (
	"strings"
	"testing"
)

func TestBuildMessagesYTBot(t *testing.T) {
	messages, err := BuildMessagesYTBot("Great video!", "This is the transcript content.")
	if err != nil {
		t.Fatalf("BuildMessagesYTBot: %v", err)
	}
	if len(messages) != 2 {
		t.Fatalf("got %d messages, want 2", len(messages))
	}
	if messages[0].Role != "system" {
		t.Errorf("role = %q, want system", messages[0].Role)
	}
	if strings.Contains(messages[0].Content, "Great video!") {
		t.Errorf("system content must not embed the comment")
	}
	if !strings.Contains(messages[0].Content, CommentInUserMessage) {
		t.Errorf("system content missing comment marker")
	}
	if !strings.Contains(messages[0].Content, "This is the transcript content.") {
		t.Errorf("system content missing transcript text")
	}
	if messages[1].Role != "user" {
		t.Errorf("role = %q, want user", messages[1].Role)
	}
	if messages[1].Content != "Great video!" {
		t.Errorf("user content = %q, want comment", messages[1].Content)
	}
}
