package parse

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

type recordingStore struct {
	title     string
	sourceURL string
}

func (s *recordingStore) WriteMarkdown(content string, title string, sourceURL string) (string, int, int, string, error) {
	s.title = title
	s.sourceURL = sourceURL
	return "/tmp/mock/test.md", 1, len(content), content, nil
}

func (s *recordingStore) WriteMarkdownFromReader(r io.Reader, title string, sourceURL string) (string, int, int, string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return "", 0, 0, "", err
	}
	return s.WriteMarkdown(string(data), title, sourceURL)
}

func TestProcessResponseSavedOutputPassesSourceURL(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"items":[1,2,3]}`))
	}))
	defer ts.Close()

	resp, err := http.Get(ts.URL)
	if err != nil {
		t.Fatalf("http.Get: %v", err)
	}
	defer resp.Body.Close()

	store := &recordingStore{}
	out, err := ProcessResponse(context.Background(), toFhttpResponse(resp), ts.URL, "application/json", Options{
		MaxInlineLines: 1,
		Store:          store,
	})
	if err != nil {
		t.Fatalf("ProcessResponse: %v", err)
	}
	if out.Mode != "saved_to_file" {
		t.Fatalf("Mode = %q, want saved_to_file", out.Mode)
	}
	if store.sourceURL != ts.URL {
		t.Errorf("sourceURL = %q, want %q", store.sourceURL, ts.URL)
	}
}
