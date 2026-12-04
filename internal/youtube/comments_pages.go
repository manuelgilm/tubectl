package youtube

import (
	"context"
	"fmt"
	"strconv"
)

type CommentThreadsPage struct {
	Items         []CommentThread `json:"items"`
	NextPageToken string          `json:"nextPageToken"`
}

// GetCommentThreadsPage fetches one page of comment threads, including the
// inline replies returned by the API.
func (c *Client) GetCommentThreadsPage(ctx context.Context, videoID, pageToken string, maxResults int, order string) (*CommentThreadsPage, error) {
	if maxResults <= 0 {
		maxResults = 100
	}
	params := map[string]string{
		"part":       "snippet,replies",
		"videoId":    videoID,
		"maxResults": strconv.Itoa(maxResults),
		"order":      order,
	}
	if pageToken != "" {
		params["pageToken"] = pageToken
	}

	var page CommentThreadsPage
	if err := c.get(ctx, "/commentThreads", params, &page); err != nil {
		return nil, err
	}
	return &page, nil
}

type CommentsPage struct {
	Items         []Comment `json:"items"`
	NextPageToken string    `json:"nextPageToken"`
}

// ListCommentReplies returns all replies below a top-level comment.
func (c *Client) ListCommentReplies(ctx context.Context, parentID string) ([]Comment, error) {
	var all []Comment
	pageToken := ""

	for page := 0; page < 20; page++ {
		params := map[string]string{
			"part":       "snippet",
			"parentId":   parentID,
			"maxResults": "100",
		}
		if pageToken != "" {
			params["pageToken"] = pageToken
		}

		var result CommentsPage
		if err := c.get(ctx, "/comments", params, &result); err != nil {
			return nil, fmt.Errorf("list replies for %s: %w", parentID, err)
		}
		all = append(all, result.Items...)
		if result.NextPageToken == "" {
			break
		}
		pageToken = result.NextPageToken
	}
	return all, nil
}
