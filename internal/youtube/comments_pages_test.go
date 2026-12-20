package youtube

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetCommentThreadsPage_DecodesTotalReplyCount(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/commentThreads" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("part"); got != "snippet,replies" {
			t.Errorf("part = %q, want snippet,replies", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[
			{"id":"thread-1","snippet":{"videoId":"v1","totalReplyCount":3,
			 "topLevelComment":{"id":"thread-1","snippet":{"textDisplay":"hi"}}}}
		],"nextPageToken":""}`))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	page, err := c.GetCommentThreadsPage(context.Background(), "v1", "", 100, "time")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(page.Items))
	}
	if page.Items[0].Snippet.TotalReplyCount != 3 {
		t.Fatalf("totalReplyCount = %d, want 3", page.Items[0].Snippet.TotalReplyCount)
	}
}

func TestListCommentReplies_Paginates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/comments" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("parentId"); got != "parent-1" {
			t.Errorf("parentId = %q, want parent-1", got)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("pageToken") {
		case "":
			_, _ = w.Write([]byte(`{"items":[{"id":"r1","snippet":{"parentId":"parent-1"}}],"nextPageToken":"tok2"}`))
		case "tok2":
			_, _ = w.Write([]byte(`{"items":[{"id":"r2","snippet":{"parentId":"parent-1"}}]}`))
		default:
			_, _ = w.Write([]byte(`{"items":[]}`))
		}
	}))
	defer srv.Close()

	c := newTestClient(srv)
	replies, err := c.ListCommentReplies(context.Background(), "parent-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(replies) != 2 {
		t.Fatalf("replies = %d, want 2", len(replies))
	}
	if replies[0].ID != "r1" || replies[1].ID != "r2" {
		t.Fatalf("replies = %+v", replies)
	}
}
