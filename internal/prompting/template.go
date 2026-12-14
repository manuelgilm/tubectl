package prompting

import "strings"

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
