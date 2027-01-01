package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestConfirmAction(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		autoApprove bool
		want        bool
		wantErr     bool
	}{
		{"auto approve", "", true, true, false},
		{"lowercase yes", "y\n", false, true, false},
		{"uppercase yes", "Y\n", false, true, false},
		{"no", "n\n", false, false, false},
		{"other answer", "maybe\n", false, false, false},
		{"eof", "", false, false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &cobra.Command{}
			cmd.SetIn(strings.NewReader(tt.input))
			cmd.SetErr(&bytes.Buffer{})

			got, err := confirmAction(cmd, "Proceed? [y/N]: ", tt.autoApprove)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got confirmed=%v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("confirmAction() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("confirmAction() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCommandsAbortWhenConfirmationDeclined(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	t.Run("comment reply", func(t *testing.T) {
		replyToCommentArgs.commentID = "comment-1"
		replyToCommentArgs.text = "reply text"
		replyToCommentArgs.autoApprove = false

		cmd := &cobra.Command{}
		cmd.SetIn(strings.NewReader("n\n"))
		cmd.SetErr(&bytes.Buffer{})

		if err := replyToCommentCmd.RunE(cmd, nil); err != nil {
			t.Fatalf("RunE() error = %v, want nil after declining", err)
		}
	})

	t.Run("comment delete", func(t *testing.T) {
		deleteCommentArgs.commentID = "comment-1"
		deleteCommentArgs.force = false

		cmd := &cobra.Command{}
		cmd.SetIn(strings.NewReader("n\n"))
		cmd.SetErr(&bytes.Buffer{})

		if err := deleteCommentCmd.RunE(cmd, nil); err != nil {
			t.Fatalf("RunE() error = %v, want nil after declining", err)
		}
	})

	t.Run("video comment", func(t *testing.T) {
		postCommentArgs.videoID = "video-1"
		postCommentArgs.text = "comment text"
		postCommentArgs.autoApprove = false

		cmd := &cobra.Command{}
		cmd.SetIn(strings.NewReader("n\n"))
		cmd.SetErr(&bytes.Buffer{})

		if err := postCommentCmd.RunE(cmd, nil); err != nil {
			t.Fatalf("RunE() error = %v, want nil after declining", err)
		}
	})
}
