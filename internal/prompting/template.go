package prompting

import "strings"

// CommentInUserMessage replaces the comment placeholder when a template is
// rendered for the system message. The viewer comment is sent in a separate
// user message instead of being embedded in the system prompt.
const CommentInUserMessage = "(the viewer comment is provided in the user message)"

// RenderTemplate substitutes MLflow-style double-brace placeholders and the
// single-brace placeholders used by local prompt files.
func RenderTemplate(template, comment, transcript string) string {
	return strings.NewReplacer(
		"{{comment}}", comment,
		"{{transcript}}", transcript,
		"{comment}", comment,
		"{transcript}", transcript,
	).Replace(template)
}

// RenderSystemTemplate renders a prompt template for the system message. The
// comment placeholder becomes a marker; the real comment travels in the user
// message.
func RenderSystemTemplate(template, transcript string) string {
	return RenderTemplate(template, CommentInUserMessage, transcript)
}
