package parse

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

func parseBodyNode(t *testing.T, bodyHTML string) *html.Node {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader("<!doctype html><html><body>" + bodyHTML + "</body></html>"))
	if err != nil {
		t.Fatal(err)
	}
	body := doc.Find("body")
	if body.Length() == 0 || len(body.Nodes) == 0 {
		t.Fatal("body not found")
	}
	return body.Nodes[0]
}

func nodeHTML(t *testing.T, n *html.Node) string {
	t.Helper()
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if err := html.Render(&b, c); err != nil {
			t.Fatal(err)
		}
	}
	return b.String()
}

func TestDefuddleSelectorsRemoveNoiseAndProtectContent(t *testing.T) {
	// Adapted from https://github.com/kepano/defuddle rule behavior.
	raw := `<div class="ad-slot">AD_NOISE</div>` +
		`<div class="newsletter-signup">SUB_NOISE</div>` +
		`<section id="theroleofthings"><p>KEEP_SECTION</p></section>` +
		`<h2 id="related-work">KEEP_HEADING</h2>` +
		`<p><span id="term-related-claim">KEEP_INLINE</span></p>` +
		`<section class="level2" id="sec-related"><p>KEEP_LEVEL</p></section>` +
		`<table><thead><tr><th>H</th></tr></thead><tbody><tr><td class="post-comment">KEEP_TABLE</td></tr></tbody></table>` +
		`<div class="hidden sm:flex">KEEP_RESPONSIVE</div>` +
		`<ol class="footnotes"><li class="post-comment">KEEP_FOOTNOTE</li></ol>` +
		`<div class="newsletter-signup"><pre><code>KEEP_CODE</code></pre></div>`

	cleaned := preCleanHTML(raw)
	for _, want := range []string{
		"KEEP_SECTION", "KEEP_HEADING", "KEEP_INLINE", "KEEP_LEVEL",
		"KEEP_TABLE", "KEEP_RESPONSIVE", "KEEP_FOOTNOTE", "KEEP_CODE",
	} {
		if !strings.Contains(cleaned, want) {
			t.Errorf("selector rules removed protected content %q:\n%s", want, cleaned)
		}
	}
	for _, unwanted := range []string{"AD_NOISE", "SUB_NOISE"} {
		if strings.Contains(cleaned, unwanted) {
			t.Errorf("selector rules kept noise %q:\n%s", unwanted, cleaned)
		}
	}
}

func TestDefuddleHiddenElements(t *testing.T) {
	raw := `<div style="opacity: 0">HIDDEN_OPACITY</div>` +
		`<div hidden>HIDDEN_ATTR</div>` +
		`<div aria-hidden="true">HIDDEN_ARIA</div>` +
		`<div class="hidden">HIDDEN_CLASS</div>` +
		`<div class="sm:hidden">HIDDEN_VARIANT</div>` +
		`<div class="hidden sm:flex">KEEP_RESPONSIVE</div>` +
		`<div class="empty:hidden">KEEP_EMPTY_VARIANT</div>` +
		`<span class="paywall" aria-hidden="true">KEEP_PAYWALL</span>` +
		`<span style="display:none"><math><mi>x</mi></math></span>`

	cleaned := preCleanHTML(raw)
	for _, want := range []string{"KEEP_RESPONSIVE", "KEEP_EMPTY_VARIANT", "KEEP_PAYWALL", "<math>"} {
		if !strings.Contains(cleaned, want) {
			t.Errorf("hidden rules removed protected content %q:\n%s", want, cleaned)
		}
	}
	for _, unwanted := range []string{"HIDDEN_OPACITY", "HIDDEN_ATTR", "HIDDEN_ARIA", "HIDDEN_CLASS", "HIDDEN_VARIANT"} {
		if strings.Contains(cleaned, unwanted) {
			t.Errorf("hidden rules kept hidden content %q:\n%s", unwanted, cleaned)
		}
	}
}

func TestDefuddleHeadingPermalinkCleanup(t *testing.T) {
	root := parseBodyNode(t, `<h2 id="install">Install<a class="anchor-link" href="#install" aria-label="Direct link to Install">#</a></h2>`+
		`<h3>Setup <a href="#setup" title="Permalink">¶</a></h3>`+
		`<h4>Read <a href="https://example.com/docs">Docs</a></h4>`+
		`<h5>Note<sup id="fnref:1"><a href="#fn:1">1</a></sup><math><mi>x</mi></math></h5>`)
	removePermalinkAnchors(root)
	flattenHeadings(root)
	out := nodeHTML(t, root)

	if strings.Contains(out, "anchor-link") || strings.Contains(out, `href="#install"`) || strings.Contains(out, `href="#setup"`) {
		t.Errorf("permalink anchors were not removed:\n%s", out)
	}
	if !strings.Contains(out, ">Install</h2>") || !strings.Contains(out, ">Setup") {
		t.Errorf("heading text lost:\n%s", out)
	}
	if strings.Contains(out, "example.com/docs") || !strings.Contains(out, "Read Docs") {
		t.Errorf("non-permalink heading link should flatten to text:\n%s", out)
	}
	if !strings.Contains(out, `id="fnref:1"`) || !strings.Contains(out, "<math>") {
		t.Errorf("footnote ref or math lost while flattening heading:\n%s", out)
	}
}

func TestDefuddleContentPatterns(t *testing.T) {
	filler := strings.Repeat("This paragraph supplies enough article prose to make the body substantial and clearly longer than five hundred characters. ", 8)

	t.Run("table of contents", func(t *testing.T) {
		body := `<h2>Table of Contents</h2><ul><li><a href="#one">One</a></li><li><a href="#two">Two</a></li><li><a href="#three">Three</a></li></ul><hr>` +
			`<h2 id="one">One</h2><p>` + filler + `</p><h2 id="two">Two</h2><p>` + filler + `</p>`
		out := cleanExtractedContent(body, "Article", "", "https://example.com/article")
		if strings.Contains(out, "Table of Contents") || strings.Contains(out, `href="#one"`) {
			t.Errorf("table of contents not removed:\n%s", out)
		}
		if !strings.Contains(out, `id="one"`) || !strings.Contains(out, "This paragraph supplies") {
			t.Errorf("article content lost with TOC:\n%s", out)
		}
	})

	t.Run("related section and trailing heading", func(t *testing.T) {
		body := `<p>` + filler + `</p>` +
			`<h2>Related posts</h2><ul><li><a href="/a">First post</a></li><li><a href="/b">Second post</a></li></ul>` +
			`<h2>Discover more</h2>`
		out := cleanExtractedContent(body, "Article", "", "https://example.com/article")
		if strings.Contains(out, "Related posts") || strings.Contains(out, "First post") || strings.Contains(out, "Discover more") {
			t.Errorf("trailing related section or heading kept:\n%s", out)
		}
		if !strings.Contains(out, "This paragraph supplies") {
			t.Errorf("article prose lost:\n%s", out)
		}
	})

	t.Run("mid-article related heading keeps following prose", func(t *testing.T) {
		body := `<p>` + filler + `</p><h2>Read next</h2><p>` + filler + `</p><p>FINAL_KEEP_SENTENCE stays here.</p>`
		out := cleanExtractedContent(body, "Article", "", "https://example.com/article")
		if !strings.Contains(out, "FINAL_KEEP_SENTENCE") {
			t.Errorf("following prose was truncated after related heading:\n%s", out)
		}
	})

	t.Run("trailing external link list", func(t *testing.T) {
		body := `<p>` + filler + `</p><h2>Recommended</h2><ul><li><a href="https://other.example/a">Other A</a></li><li><a href="https://other.example/b">Other B</a></li></ul>`
		out := cleanExtractedContent(body, "Article", "", "https://example.com/article")
		if strings.Contains(out, "Recommended") || strings.Contains(out, "Other A") {
			t.Errorf("trailing external link list kept:\n%s", out)
		}
	})

	t.Run("newsletter and author bio", func(t *testing.T) {
		body := `<p>` + filler + `</p>` +
			`<pre><code>subscribe to our newsletter</code></pre>` +
			`<div><p>Subscribe to our newsletter for weekly updates</p></div>` +
			`<h2>Author</h2><div><p>Jane Doe is a writer covering software engineering topics.</p></div>`
		out := cleanExtractedContent(body, "Article", "", "https://example.com/article")
		if strings.Contains(out, "Subscribe to our newsletter for weekly") {
			t.Errorf("newsletter signup kept:\n%s", out)
		}
		if strings.Contains(out, "Jane Doe is a writer") {
			t.Errorf("author bio kept:\n%s", out)
		}
		if !strings.Contains(out, "subscribe to our newsletter</code>") {
			t.Errorf("code block containing newsletter words was removed:\n%s", out)
		}
	})

	t.Run("share widget and boilerplate", func(t *testing.T) {
		body := `<p>` + filler + `</p>` +
			`<div><span>Share</span><a href="https://social.example/share">Social</a></div>` +
			`<p>This article originally appeared in Example Magazine.</p>`
		out := cleanExtractedContent(body, "Article", "", "https://example.com/article")
		if strings.Contains(out, ">Share</span>") || strings.Contains(out, "Social") {
			t.Errorf("share widget kept:\n%s", out)
		}
		if strings.Contains(out, "originally appeared in Example Magazine") {
			t.Errorf("boilerplate kept:\n%s", out)
		}
	})

	t.Run("prose mentioning related posts is kept", func(t *testing.T) {
		body := `<p>` + filler + `</p><p>Related posts are listed in the sidebar of the site, but this sentence is prose.</p><pre><code>## Related posts</code></pre>`
		out := cleanExtractedContent(body, "Article", "", "https://example.com/article")
		if !strings.Contains(out, "Related posts are listed in the sidebar") || !strings.Contains(out, "## Related posts") {
			t.Errorf("prose or code containing related-posts text was removed:\n%s", out)
		}
	})
}

func TestGoldenPagesNoiseRemoved(t *testing.T) {
	cases := []struct {
		name          string
		file          string
		url           string
		forbidden     []string
		noHeadingAnch bool
	}{
		{
			name: "docusaurus-code-blocks", file: "docusaurus-code-blocks.html",
			url:       "https://docusaurus.io/docs/markdown-features/code-blocks",
			forbidden: []string{"Direct link to", "Copy link to this section"}, noHeadingAnch: true,
		},
		{
			name: "mdn-array-map", file: "mdn-array-map.html",
			url:       "https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/Array/map",
			forbidden: []string{"Direct link"}, noHeadingAnch: true,
		},
		{
			name: "github-docs-actions-go", file: "github-docs-actions-go.html",
			url:       "https://docs.github.com/en/actions/tutorials/build-and-test-code/go",
			forbidden: []string{"Direct link"}, noHeadingAnch: true,
		},
		{
			name: "hashnode-git-reflog", file: "hashnode-git-reflog.html",
			url:           "https://blog.zyvop.com/git-reflog-how-to-recover-from-almost-any-mistake-p2ohq",
			noHeadingAnch: true,
		},
		{
			name: "colobu-jev-compatibility", file: "colobu-jev-compatibility.html",
			url:           "https://colobu.com/2026/09/21/jev-compatibility/",
			noHeadingAnch: true,
		},
		{
			name: "kubernetes-node-swap", file: "kubernetes-node-swap.html",
			url:           "https://kubernetes.io/blog/2026/10/05/scaling-kubernetes-workloads-with-node-swap/",
			noHeadingAnch: true,
		},
		{
			name: "freecodecamp-shadcn-dark-mode", file: "freecodecamp-shadcn-dark-mode.html",
			url:       "https://www.freecodecamp.org/news/how-to-set-up-and-customize-light-and-dark-mode-in-shadcn-with-next-js/",
			forbidden: []string{"Table of Contents"},
		},
		{
			name: "segmentfault-jianying", file: "segmentfault-jianying.html",
			url:       "https://segmentfault.com/a/1190000047730941",
			forbidden: []string{"Table of Contents", "](#项目结构)"},
		},
		{
			name: "cloudflare-nginx", file: "cloudflare-nginx.html",
			url:       "https://blog.cloudflare.com/nginx2root/",
			forbidden: []string{"## Cloudflare Radar", "[Cloudflare Radar]"},
		},
		{
			name: "ms-devblogs-document-extraction", file: "ms-devblogs-document-extraction.html",
			url:       "https://devblogs.microsoft.com/dotnet/document-extraction-dotnet-preview/",
			forbidden: []string{"## Author", "Luis Quintanilla is a program manager"},
		},
		{
			name: "github-blog-agent-skills", file: "github-blog-agent-skills.html",
			url:       "https://github.blog/ai-and-ml/github-copilot/build-once-run-on-any-agent-a-practical-guide-to-agent-skills/",
			forbidden: []string{"Related posts", "Andrea is a Senior Developer Advocate at GitHub"},
		},
		{
			name: "webdev-web-platform-jun-2026", file: "webdev-web-platform-jun-2026.html",
			url:       "https://web.dev/blog/web-platform-06-2026",
			forbidden: []string{"Published: June 30, 2026"},
		},
		{
			name: "jetbrains-kmp-toolchain", file: "jetbrains-kmp-toolchain.html",
			url:       "https://blog.jetbrains.com/kotlin/2026/10/start-your-next-kmp-app-with-kotlin-toolchain-0-13/",
			forbidden: []string{"Subscribe to Kotlin Blog updates", "Discover more"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", "pages", tc.file))
			if err != nil {
				t.Fatal(err)
			}
			result, err := ProcessHTML(context.Background(), string(data), tc.url)
			if err != nil {
				t.Fatal(err)
			}
			for _, needle := range tc.forbidden {
				if strings.Contains(result.Markdown, needle) {
					t.Errorf("markdown still contains noise %q", needle)
				}
			}
			if tc.noHeadingAnch {
				for _, line := range strings.Split(result.Markdown, "\n") {
					if strings.HasPrefix(line, "#") && strings.Contains(line, "](#") {
						t.Errorf("heading still contains permalink anchor: %s", line)
					}
				}
			}
		})
	}
}
