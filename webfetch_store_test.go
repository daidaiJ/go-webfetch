package webfetch

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type recordingStore struct {
	content    string
	title      string
	sourceURL  string
	path       string
	cleanN     int
	cleanErr   error
	cleanCalls int
}

func (s *recordingStore) WriteMarkdown(content string, title string, sourceURL string) (string, int, int, string, error) {
	s.content = content
	s.title = title
	s.sourceURL = sourceURL
	lines := strings.Count(content, "\n") + 1
	return s.path, lines, len(content), "preview", nil
}

func (s *recordingStore) WriteMarkdownFromReader(r io.Reader, title string, sourceURL string) (string, int, int, string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return "", 0, 0, "", err
	}
	return s.WriteMarkdown(string(data), title, sourceURL)
}

func (s *recordingStore) Clean() (int, error) {
	s.cleanCalls++
	return s.cleanN, s.cleanErr
}

func newLargeHTMLServer(t *testing.T) *httptest.Server {
	t.Helper()
	var body strings.Builder
	body.WriteString("<html><body><h1>Releases</h1>")
	for i := 0; i < 40; i++ {
		body.WriteString("<p>release notes line</p>")
	}
	body.WriteString("</body></html>")
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(body.String()))
	}))
}

func TestConfigStoreReceivesSavedOutput(t *testing.T) {
	ts := newLargeHTMLServer(t)
	defer ts.Close()

	store := &recordingStore{path: "remote://bucket/object.md"}
	engine, err := New(Config{Store: store, MaxInlineLines: 1, BlockPrivateIP: false})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer engine.Close()

	result, err := engine.Fetch(context.Background(), ts.URL)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if result.Mode != "saved_to_file" {
		t.Fatalf("Mode = %q, want saved_to_file", result.Mode)
	}
	if result.FilePath != store.path {
		t.Errorf("FilePath = %q, want %q", result.FilePath, store.path)
	}
	if store.content == "" || !strings.Contains(store.content, "Releases") {
		t.Errorf("store did not receive markdown: %q", store.content)
	}
	if store.title == "" {
		t.Error("store did not receive a title")
	}
	if store.sourceURL != ts.URL {
		t.Errorf("sourceURL = %q, want %q", store.sourceURL, ts.URL)
	}
}

func TestFetchOptionsStoreOverridesConfigStore(t *testing.T) {
	ts := newLargeHTMLServer(t)
	defer ts.Close()

	engineStore := &recordingStore{path: "engine.md"}
	callStore := &recordingStore{path: "call.md"}
	engine, err := New(Config{Store: engineStore, MaxInlineLines: 1, BlockPrivateIP: false})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer engine.Close()

	result, err := engine.FetchWithOpts(context.Background(), ts.URL, FetchOptions{Store: callStore})
	if err != nil {
		t.Fatalf("FetchWithOpts: %v", err)
	}
	if result.FilePath != callStore.path {
		t.Errorf("FilePath = %q, want %q", result.FilePath, callStore.path)
	}
	if callStore.content == "" {
		t.Error("per-call store did not receive markdown")
	}
	if engineStore.content != "" {
		t.Error("engine store should not be used when FetchOptions.Store is set")
	}
}

func TestCleanFilesDelegatesToCustomCleaner(t *testing.T) {
	store := &recordingStore{cleanN: 3}
	engine, err := New(Config{Store: store})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer engine.Close()

	n, err := engine.CleanFiles()
	if err != nil || n != 3 {
		t.Fatalf("CleanFiles = (%d, %v), want (3, nil)", n, err)
	}
	if store.cleanCalls != 1 {
		t.Errorf("Clean calls = %d, want 1", store.cleanCalls)
	}
}
