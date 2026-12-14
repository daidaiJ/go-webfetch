package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Same title and source URL within one second must still produce distinct files.
func TestFileStoreConcurrentWritesDoNotCollide(t *testing.T) {
	dir := t.TempDir()
	fs, err := NewFileStore(dir, time.Hour)
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}

	const workers = 24
	url := "https://api.github.com/repos/x/y/releases?per_page=8"
	paths := make([]string, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			content := fmt.Sprintf("payload-%02d", i)
			path, _, _, _, err := fs.WriteMarkdownFromReader(strings.NewReader(content), "releases?per_page=8", url)
			if err != nil {
				t.Errorf("write %d: %v", i, err)
				return
			}
			paths[i] = path
		}(i)
	}
	wg.Wait()

	seen := make(map[string]int, workers)
	for i, path := range paths {
		if path == "" {
			continue
		}
		if prev, ok := seen[path]; ok {
			t.Errorf("workers %d and %d both wrote %s", prev, i, filepath.Base(path))
		}
		seen[path] = i
		data, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("read %d: %v", i, err)
			continue
		}
		if want := fmt.Sprintf("payload-%02d\n", i); string(data) != want {
			t.Errorf("%s content = %q, want %q", filepath.Base(path), data, want)
		}
	}
	if len(seen) != workers {
		t.Fatalf("unique files = %d, want %d", len(seen), workers)
	}
}

func TestFileStoreSourceURLSelectsFilename(t *testing.T) {
	dir := t.TempDir()
	fs, err := NewFileStore(dir, time.Hour)
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}

	urlA := "https://api.github.com/repos/a/b/releases?per_page=8"
	urlB := "https://api.github.com/repos/c/d/releases?per_page=8"
	pathA, _, _, _, err := fs.WriteMarkdown("a", "releases?per_page=8", urlA)
	if err != nil {
		t.Fatalf("write A: %v", err)
	}
	pathB, _, _, _, err := fs.WriteMarkdown("b", "releases?per_page=8", urlB)
	if err != nil {
		t.Fatalf("write B: %v", err)
	}

	if pathA == pathB {
		t.Fatalf("different source URLs produced one path: %s", pathA)
	}
	if !strings.HasSuffix(filepath.Base(pathA), "_"+shortHash(urlA)+".md") {
		t.Errorf("filename %q does not carry source URL hash %s", filepath.Base(pathA), shortHash(urlA))
	}
	if !strings.HasSuffix(filepath.Base(pathB), "_"+shortHash(urlB)+".md") {
		t.Errorf("filename %q does not carry source URL hash %s", filepath.Base(pathB), shortHash(urlB))
	}
}
