package cmd

import (
	"encoding/json"
	"fmt"
	"github.com/spf13/cobra"
)

var (
	getCommentArgs struct {
		commentID string
	}
	replyToCommentArgs struct {
		commentID   string
		text        string
		autoApprove bool
	}
	deleteCommentArgs struct {
		commentID string
		force     bool
	}
)

func confirmAction(cmd *cobra.Command, prompt string, autoApprove bool) (bool, error) {
	if autoApprove {
		return true, nil
	}
	_, _ = fmt.Fprint(cmd.ErrOrStderr(), prompt)
	var response string
	if _, err := fmt.Fscanln(cmd.InOrStdin(), &response); err != nil {
		return false, fmt.Errorf("reading confirmation (use --auto-approve in non-interactive mode): %w", err)
	}
	if response != "y" && response != "Y" {
		fmt.Println("Cancelled.")
		return false, nil
	}
	return true, nil
}

var replyToCommentCmd = &cobra.Command{
	Use:   "reply",
	Short: "Reply to a given comment using the YouTube Data API",
	Long: `Replies to an existing comment thread. Requires --comment-id
(the parent comment ID) and --text (the reply content).

By default a confirmation prompt is shown before posting.
Use --auto-approve to skip the prompt.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		confirmed, err := confirmAction(cmd, fmt.Sprintf("Post reply %q? [y/N]: ", replyToCommentArgs.text), replyToCommentArgs.autoApprove)
		if err != nil {
			return err
		}
		if !confirmed {
			return nil
		}

		client, err := loadClient(cmd.Context())
		if err != nil {
			return fmt.Errorf("loading client: %w", err)
		}
		comment, err := client.ReplyToComment(cmd.Context(), replyToCommentArgs.commentID, replyToCommentArgs.text)
		if err != nil {
			return fmt.Errorf("replying to comment %s : %w", replyToCommentArgs.commentID, err)
		}
		fmt.Printf("comment: %s posted\n", comment.Snippet.TextDisplay)

		return nil
	},
}

var deleteCommentCmd = &cobra.Command{
	Use:   "delete",
	Short: "Delete a comment",
	Long: `Deletes a comment by ID. This action is irreversible.

By default a confirmation prompt is shown before deleting.
Use --force to skip the prompt.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		confirmed, err := confirmAction(cmd, fmt.Sprintf("Delete comment %s? This cannot be undone. [y/N]: ", deleteCommentArgs.commentID), deleteCommentArgs.force)
		if err != nil {
			return err
		}
		if !confirmed {
			return nil
		}

		client, err := loadClient(cmd.Context())
		if err != nil {
			return fmt.Errorf("loading client: %w", err)
		}
		err = client.DeleteComment(cmd.Context(), deleteCommentArgs.commentID)
		if err != nil {
			return fmt.Errorf("deleting comment %s: %w", deleteCommentArgs.commentID, err)
		}
		fmt.Printf("comment %s deleted!\n", deleteCommentArgs.commentID)
		return nil
	},
}

var getCommentCmd = &cobra.Command{
	Use:   "get",
	Short: "Get a comment by ID",
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := loadClient(cmd.Context())
		if err != nil {
			return fmt.Errorf("loading client: %w", err)
		}
		comment, err := client.GetComment(cmd.Context(), getCommentArgs.commentID)
		if err != nil {
			return fmt.Errorf("getting comment %s: %w", getCommentArgs.commentID, err)
		}

		data, err := json.MarshalIndent(comment, "", "  ")
		if err != nil {
			return fmt.Errorf("marshaling comment: %w", err)
		}
		fmt.Println(string(data))
		return nil
	},
}
var commentCmd = &cobra.Command{
	Use:   "comment",
	Short: "YouTube comment operations",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("comment called")
	},
}

func init() {
	rootCmd.AddCommand(commentCmd)
	commentCmd.AddCommand(getCommentCmd)
	getCommentCmd.Flags().StringVar(&getCommentArgs.commentID, "comment-id", "", "Id of the comment")
	_ = getCommentCmd.MarkFlagRequired("comment-id")

	commentCmd.AddCommand(replyToCommentCmd)
	replyToCommentCmd.Flags().StringVar(&replyToCommentArgs.commentID, "comment-id", "", "Id of the Parent comment")
	_ = replyToCommentCmd.MarkFlagRequired("comment-id")
	replyToCommentCmd.Flags().StringVar(&replyToCommentArgs.text, "text", "", "text to use as reply")
	_ = replyToCommentCmd.MarkFlagRequired("text")
	replyToCommentCmd.Flags().BoolVar(&replyToCommentArgs.autoApprove, "auto-approve", false, "Skip confirmation prompt and post directly")

	commentCmd.AddCommand(deleteCommentCmd)
	deleteCommentCmd.Flags().StringVar(&deleteCommentArgs.commentID, "comment-id", "", "Id of the Parent comment")
	_ = deleteCommentCmd.MarkFlagRequired("comment-id")
	deleteCommentCmd.Flags().BoolVar(&deleteCommentArgs.force, "force", false, "Skip confirmation prompt and delete directly")

}
