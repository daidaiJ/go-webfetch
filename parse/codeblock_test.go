package parse

import (
	"context"
	"strings"
	"testing"
)

const testFiller = `<p>Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore et dolore magna aliqua. Ut enim ad minim veniam, quis nostrud exercitation ullamco laboris nisi ut aliquip ex ea commodo consequat.</p>` +
	`<p>Duis aute irure dolor in reprehenderit in voluptate velit esse cillum dolore eu fugiat nulla pariatur. Excepteur sint occaecat cupidatat non proident, sunt in culpa qui officia deserunt mollit anim id est laborum.</p>` +
	`<p>Sed ut perspiciatis unde omnis iste natus error sit voluptatem accusantium doloremque laudantium, totam rem aperiam, eaque ipsa quae ab illo inventore veritatis et quasi architecto beatae vitae dicta sunt explicabo.</p>`

const testCodeJSON = `{"eventSource":"s3.amazonaws.com","eventName":"GetObject","userIdentity":{"onBehalfOf":{"userName":"alice"}},"StringEquals":"aws:OriginIdentity/Issuer"}`

func codeFixture(htmlClass, body string) string {
	root := `class="light"`
	if htmlClass != "" {
		root = `class="` + htmlClass + `"`
	}
	return `<!DOCTYPE html><html ` + root + `><head>` +
		`<meta property="og:title" content="Trusted identity propagation">` +
		`<meta name="author" content="Alice Example">` +
		`<meta property="article:published_time" content="2026-11-27T10:00:00Z">` +
		`<title>Trusted identity propagation - Example Blog</title></head><body><article>` +
		testFiller + body + testFiller +
		`</article></body></html>`
}

func TestProcessHTML_RetainsCodeBlocksAcrossSiteShapes(t *testing.T) {
	pre := `<pre class="unlimited-height-code language-text"><code class="language-JSON">` + testCodeJSON + `</code></pre>`
	cases := []struct {
		name      string
		htmlClass string
		body      string
	}{
		{"AWS code-toolbar chain", "", `<div class="Enhancement CodeBlockEnhancement"><div class="Enhancement-item"><div class="CodeBlockWP hide-language"><div class="code-toolbar">` + pre + `</div></div></div></div>`},
		{"Prism code-toolbar", "", `<div class="code-toolbar">` + pre + `<div class="toolbar"><button>Copy</button></div></div>`},
		{"VitePress has-sidebar", "", `<div class="VPDoc has-sidebar has-aside"><main class="main"><div class="content-container"><div class="vp-doc">` + pre + `</div></div></main></div>`},
		{"React sidebar grid", "", `<div class="grid grid-cols-only-content lg:grid-cols-sidebar-content 2xl:grid-cols-sidebar-content-toc">` + pre + `</div>`},
		{"MDN two sidebars", "", `<div class="layout__2-sidebars-inline reference-layout"><div class="layout__body reference-layout__body">` + pre + `</div></div>`},
		{"Rust sidebar-visible root", "light sidebar-visible", pre},
		{"Docusaurus thin-scrollbar", "", `<div class="codeBlockContainer theme-code-block"><div class="codeBlockContent"><pre class="prism-code thin-scrollbar"><code>` + testCodeJSON + `</code></pre></div></div>`},
		{"Google Developers inner-block", "", `<div class="inner-block-content code-block line-numbers">` + pre + `<div class="language-block">Shell</div><div class="copy-code-block"><span class="hidden">Copied</span><button>Copy</button></div></div>`},
		{"toolbar with filename", "", `<div class="code-block"><div class="code-header">main.go</div>` + pre + `<button>Copy</button></div>`},
		{"multi-class positive and negative", "", `<div class="article-content code-toolbar">` + pre + `</div>`},
		{"share-toolbar", "", `<div class="share-toolbar">` + pre + `</div>`},
		{"meta-toolbar", "", `<div class="meta-toolbar">` + pre + `</div>`},
		{"promo wrapper", "", `<div class="promo-box">` + pre + `</div>`},
		{"sponsor wrapper", "", `<div class="sponsor">` + pre + `</div>`},
		{"sidebar wrapper", "", `<div class="sidebar">` + pre + `</div>`},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			result, diag, err := ProcessHTMLWithDiag(context.Background(), codeFixture(tt.htmlClass, tt.body), "https://example.com/post")
			if err != nil {
				t.Fatalf("ProcessHTMLWithDiag: %v", err)
			}
			if diag.PreBlocksInput != 1 || diag.PreBlocksRestored != 1 || diag.PreBlocksLost != 0 {
				t.Fatalf("pre counts = input %d restored %d lost %d", diag.PreBlocksInput, diag.PreBlocksRestored, diag.PreBlocksLost)
			}
			if !strings.Contains(result.Markdown, "eventSource") {
				t.Errorf("code content lost:\n%s", result.Markdown)
			}
			if strings.Count(result.Markdown, "```") < 2 {
				t.Errorf("code fence missing:\n%s", result.Markdown)
			}
			if len(result.Markdown) < 500 {
				t.Errorf("article body unexpectedly short (%d chars):\n%s", len(result.Markdown), result.Markdown)
			}
		})
	}
}

func TestProcessHTML_ShortCodeBlockSurvives(t *testing.T) {
	body := `<div class="code-toolbar"><pre><code>x=1</code></pre></div>`
	result, diag, err := ProcessHTMLWithDiag(context.Background(), codeFixture("", body), "https://example.com/post")
	if err != nil {
		t.Fatal(err)
	}
	if diag.PreBlocksRestored != 1 || diag.PreBlocksLost != 0 {
		t.Fatalf("pre counts = restored %d lost %d", diag.PreBlocksRestored, diag.PreBlocksLost)
	}
	if !strings.Contains(result.Markdown, "x=1") {
		t.Errorf("short code block lost:\n%s", result.Markdown)
	}
}

func TestProcessHTML_MultipleCodeBlocksKeepOrder(t *testing.T) {
	body := `<pre><code>FIRST_BLOCK</code></pre><p>between</p><div class="code-toolbar"><pre><code>SECOND_BLOCK</code></pre></div>`
	result, diag, err := ProcessHTMLWithDiag(context.Background(), codeFixture("", body), "https://example.com/post")
	if err != nil {
		t.Fatal(err)
	}
	if diag.PreBlocksInput != 2 || diag.PreBlocksRestored != 2 || diag.PreBlocksLost != 0 {
		t.Fatalf("pre counts = input %d restored %d lost %d", diag.PreBlocksInput, diag.PreBlocksRestored, diag.PreBlocksLost)
	}
	first := strings.Index(result.Markdown, "FIRST_BLOCK")
	second := strings.Index(result.Markdown, "SECOND_BLOCK")
	if first < 0 || second < 0 || first > second {
		t.Errorf("code block order/content wrong (first=%d second=%d):\n%s", first, second, result.Markdown)
	}
}

func TestProcessHTML_PreInsideTableAndList(t *testing.T) {
	body := `<table><tr><td><pre><code>TABLE_CODE</code></pre></td></tr></table>` +
		`<ul><li><pre><code>LIST_CODE</code></pre></li></ul>`
	result, diag, err := ProcessHTMLWithDiag(context.Background(), codeFixture("", body), "https://example.com/post")
	if err != nil {
		t.Fatal(err)
	}
	if diag.PreBlocksInput != 2 || diag.PreBlocksRestored != 2 {
		t.Fatalf("pre counts = input %d restored %d", diag.PreBlocksInput, diag.PreBlocksRestored)
	}
	for _, want := range []string{"TABLE_CODE", "LIST_CODE"} {
		if !strings.Contains(result.Markdown, want) {
			t.Errorf("missing %s:\n%s", want, result.Markdown)
		}
	}
}

func TestProcessHTML_CodeSampleNotRewritten(t *testing.T) {
	body := `<pre><table><tr><td>CELL</td></tr></table><a href="/relative">link</a></pre>`
	result, diag, err := ProcessHTMLWithDiag(context.Background(), codeFixture("", body), "https://example.com/post")
	if err != nil {
		t.Fatal(err)
	}
	if diag.PreBlocksInput != 1 || diag.PreBlocksRestored != 1 {
		t.Fatalf("pre counts = input %d restored %d", diag.PreBlocksInput, diag.PreBlocksRestored)
	}
	if diag.TableHeadersPromoted != 0 {
		t.Errorf("table inside code sample was promoted")
	}
	if !strings.Contains(result.Markdown, "CELL") {
		t.Errorf("code sample lost:\n%s", result.Markdown)
	}
	if strings.Contains(result.Markdown, "https://example.com/relative") {
		t.Errorf("code sample link was absolutized:\n%s", result.Markdown)
	}
}

func TestProcessHTML_PromotesHeaderlessTable(t *testing.T) {
	body := `<table><tbody>` +
		`<tr><td style="background-color: #f2f2f2"><b>Context keys</b></td><td style="background-color: #f2f2f2"><b>Purpose</b></td></tr>` +
		`<tr><td>aws:OriginIdentity/*</td><td>Identifies the origin</td></tr>` +
		`</tbody></table>`
	result, diag, err := ProcessHTMLWithDiag(context.Background(), codeFixture("", body), "https://example.com/post")
	if err != nil {
		t.Fatal(err)
	}
	if diag.TableHeadersPromoted != 1 {
		t.Fatalf("TableHeadersPromoted = %d, want 1\n%s", diag.TableHeadersPromoted, result.Markdown)
	}
	if !strings.Contains(result.Markdown, "| **Context keys** | **Purpose** |") {
		t.Errorf("header not promoted:\n%s", result.Markdown)
	}
	if strings.Contains(result.Markdown, "|     |     |") {
		t.Errorf("empty header still present:\n%s", result.Markdown)
	}
}

func TestProcessHTML_DoesNotPromoteDataTable(t *testing.T) {
	body := `<table><tbody>` +
		`<tr><td>Context keys</td><td>Purpose</td></tr>` +
		`<tr><td>aws:OriginIdentity/*</td><td>Identifies the origin</td></tr>` +
		`</tbody></table>`
	result, diag, err := ProcessHTMLWithDiag(context.Background(), codeFixture("", body), "https://example.com/post")
	if err != nil {
		t.Fatal(err)
	}
	if diag.TableHeadersPromoted != 0 {
		t.Fatalf("data table was promoted:\n%s", result.Markdown)
	}
	if !strings.Contains(result.Markdown, "Context keys") {
		t.Errorf("table content lost:\n%s", result.Markdown)
	}
}

func TestProcessHTML_InjectsMissingH1(t *testing.T) {
	body := `<p>Body paragraph without a heading.</p><p>Another paragraph with enough text to keep the article path stable.</p>`
	result, diag, err := ProcessHTMLWithDiag(context.Background(), codeFixture("", body), "https://example.com/post")
	if err != nil {
		t.Fatal(err)
	}
	if !diag.TitleInjected {
		t.Fatal("expected H1 injection")
	}
	if !strings.HasPrefix(result.Markdown, "# Trusted identity propagation") {
		t.Errorf("markdown should start with injected H1:\n%s", result.Markdown)
	}
}

func TestProcessHTML_DoesNotDuplicateExistingTitle(t *testing.T) {
	body := `<h1>Trusted identity propagation</h1><p>Body paragraph.</p>` + testFiller
	result, diag, err := ProcessHTMLWithDiag(context.Background(), codeFixture("", body), "https://example.com/post")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(result.Markdown, "Trusted identity propagation") != 1 {
		t.Errorf("title duplicated (injected=%v):\n%s", diag.TitleInjected, result.Markdown)
	}
}

func TestProcessHTML_ExtractsBylineAndPublishedTime(t *testing.T) {
	result, _, err := ProcessHTMLWithDiag(context.Background(), codeFixture("", `<p>Body.</p>`), "https://example.com/post")
	if err != nil {
		t.Fatal(err)
	}
	if result.Byline != "Alice Example" {
		t.Errorf("Byline = %q, want Alice Example", result.Byline)
	}
	if result.PublishedTime == nil {
		t.Fatal("PublishedTime is nil")
	}
	if got := result.PublishedTime.Format("2006-01-02"); got != "2026-11-27" {
		t.Errorf("PublishedTime = %s", got)
	}
}

func TestPreCleanHTML_KeepsLayoutClassNames(t *testing.T) {
	html := `<html class="light sidebar-visible"><body>` +
		`<div class="VPDoc has-sidebar has-aside">main</div>` +
		`<div class="grid grid-cols-sidebar-content">main2</div>` +
		`<div class="vp-adaptive-theme">code wrapper</div>` +
		`<aside class="sidebar">noise</aside>` +
		`<div class="ad-slot">ad</div>` +
		`</body></html>`
	cleaned := preCleanHTML(html)

	for _, want := range []string{"sidebar-visible", "has-sidebar", "grid-cols-sidebar-content", "vp-adaptive-theme"} {
		if !strings.Contains(cleaned, want) {
			t.Errorf("preCleanHTML removed layout class %q:\n%s", want, cleaned)
		}
	}
	for _, unwanted := range []string{"noise", "ad-slot"} {
		if strings.Contains(cleaned, unwanted) {
			t.Errorf("preCleanHTML kept noise %q:\n%s", unwanted, cleaned)
		}
	}
}

func TestReplacePreMarker_StrippedAttributes(t *testing.T) {
	block := protectedPre{token: "WF_PRE_TEST_TOKEN", raw: `<pre><code>KEEP_ME</code></pre>`}
	out, ok := replacePreMarker(`<p data-wf-pre="`+block.token+`">`+block.token+`.</p>`, block)
	if !ok || out != block.raw {
		t.Fatalf("exact marker restore = %q, %v", out, ok)
	}
	out, ok = replacePreMarker(`<p>`+block.token+`.</p>`, block)
	if !ok || out != block.raw {
		t.Fatalf("paragraph restore = %q, %v", out, ok)
	}
	if strings.Contains(out, block.token) {
		t.Fatalf("token left behind: %q", out)
	}
}
