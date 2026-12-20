package youtube

// --------------------------Getting Comments from a video -----------------------------------------
type CommentThread struct {
	ID      string `json:"id"`
	Snippet struct {
		VideoID         string `json:"videoId"`
		TotalReplyCount int    `json:"totalReplyCount"`
		TopLevelComment struct {
			ID      string `json:"id"`
			Snippet struct {
				AuthorDisplayName string `json:"authorDisplayName"`
				AuthorChannelID   struct {
					Value string `json:"value"`
				} `json:"authorChannelId"`
				TextDisplay  string `json:"textDisplay"`
				TextOriginal string `json:"textOriginal"`
				ParentID     string `json:"parentId"`
				PublishedAt  string `json:"publishedAt"`
				UpdatedAt    string `json:"updatedAt"`
			} `json:"snippet"`
		} `json:"topLevelComment"`
		Replies struct {
			Comments []Comment `json:"comments"`
		} `json:"replies"`
	} `json:"snippet"`
}

type Comment struct {
	ID      string `json:"id"`
	Snippet struct {
		AuthorDisplayName string `json:"authorDisplayName"`
		AuthorChannelID   struct {
			Value string `json:"value"`
		} `json:"authorChannelId"`
		TextDisplay  string `json:"textDisplay"`
		TextOriginal string `json:"textOriginal"`
		ParentID     string `json:"parentId"`
		PublishedAt  string `json:"publishedAt"`
		UpdatedAt    string `json:"updatedAt"`
	} `json:"snippet"`
}
