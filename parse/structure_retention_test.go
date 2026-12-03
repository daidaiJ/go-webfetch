package parse

import (
	"context"
	"strings"
	"testing"
)

func TestProcessHTMLRetainsHeadingsWithNoiseClasses(t *testing.T) {
	filler := strings.Repeat("This paragraph supplies enough article text for readability to consider the document substantive. ", 6)
	html := `<!doctype html><html><head><title>Fixture Article</title></head><body>
<article>
<h1>Fixture Article</h1>
<p>` + filler + `</p>
<h2 class="longform-header-two">Section One</h2>
<p>` + filler + `</p>
</article>
</body></html>`

	result, err := ProcessHTML(context.Background(), html, "https://example.com/article")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Markdown, "Section One") {
		t.Fatalf("heading with header class was dropped:\n%s", result.Markdown)
	}
}

func TestProcessHTMLRetainsLoneLinkBlockText(t *testing.T) {
	filler := strings.Repeat("This paragraph supplies enough article text for readability to consider the document substantive. ", 6)
	html := `<!doctype html><html><head><title>Fixture Article</title></head><body>
<article>
<h1>Fixture Article</h1>
<p>To understand the mechanics firsthand, I built</p>
<div class="css-g5y9jx"><a href="https://github.com/example/branchvm"><span>BranchVM</span></a></div>
<p>. I wanted to inspect the runtime.</p>
<p>` + filler + `</p>
</article>
</body></html>`

	result, err := ProcessHTML(context.Background(), html, "https://example.com/article")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Markdown, "BranchVM") {
		t.Fatalf("lone-link wrapper text was dropped:\n%s", result.Markdown)
	}
}

func TestProcessHTMLStillDropsHeaderLikeDivs(t *testing.T) {
	filler := strings.Repeat("This paragraph supplies enough article text for readability to consider the document substantive. ", 6)
	html := `<!doctype html><html><head><title>Fixture Article</title></head><body>
<article>
<h1>Fixture Article</h1>
<p>` + filler + `</p>
<div class="header">NAV_NOISE_SENTINEL</div>
</article>
</body></html>`

	result, err := ProcessHTML(context.Background(), html, "https://example.com/article")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result.Markdown, "NAV_NOISE_SENTINEL") {
		t.Fatalf("header-like div was retained as article content:\n%s", result.Markdown)
	}
}
