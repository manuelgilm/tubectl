package cmd

import (
	"testing"

	"github.com/manuelgilm/tubectl/internal/youtube"
)

func TestFormatTranscriptLines(t *testing.T) {
	tr := &youtube.Transcript{
		Lines: []youtube.TranscriptLine{
			{Start: 0, Text: "Hello"},
			{Start: 65.5, Text: "World"},
		},
	}
	lines := formatTranscriptLines(tr)
	if len(lines) != 2 || lines[0] != "[00:00] Hello" || lines[1] != "[01:05] World" {
		t.Errorf("lines = %q", lines)
	}
}
