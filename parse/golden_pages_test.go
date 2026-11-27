package parse

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// goldenPage 记录离线样本的稳定契约：代码块数量、关键代码片段、标题片段与表头提升数。
// 样本抓取方式与来源见 testdata/pages/README.md。
type goldenPage struct {
	name          string
	file          string
	url           string
	pre           int
	tables        int
	titleContains string
	codeMarker    string
}

func TestGoldenPages(t *testing.T) {
	pages := []goldenPage{
		{
			name: "aws-trusted-identity", file: "aws-trusted-identity.html",
			url:           "https://aws.amazon.com/cn/blogs/security/know-the-identity-behind-the-role-authorize-and-audit-with-trusted-identity-propagation/",
			pre:           2,
			tables:        2,
			titleContains: "Know the identity behind the role",
			codeMarker:    "UpdateFunctionCode20150331v2",
		},
		{
			name: "cloudflare-nginx", file: "cloudflare-nginx.html",
			url:           "https://blog.cloudflare.com/nginx2root/",
			pre:           6,
			tables:        4,
			titleContains: "nginx2root",
			codeMarker:    "NGX_HTTP_V2_MAX_WINDOW",
		},
		{
			name: "cnblogs-rabbitmq", file: "cnblogs-rabbitmq.html",
			url:           "https://www.cnblogs.com/youzhibing/p/23801837",
			pre:           22,
			titleContains: "RabbitMQ",
			codeMarker:    "qsl.queue",
		},
		{
			name: "colobu-jev-compatibility", file: "colobu-jev-compatibility.html",
			url:           "https://colobu.com/2026/09/21/jev-compatibility/",
			pre:           16,
			titleContains: "jev 兼容",
			codeMarker:    "Type-Safe",
		},
		{
			name: "devto-httpx", file: "devto-httpx.html",
			url:           "https://dev.to/thedevsaddam/httpx-a-small-fluent-http-client-for-go-without-the-extra-dependencies-1cbp",
			pre:           14,
			titleContains: "httpx",
			codeMarker:    "NewRequestWithContext",
		},
		{
			name: "docusaurus-code-blocks", file: "docusaurus-code-blocks.html",
			url:           "https://docusaurus.io/docs/markdown-features/code-blocks",
			pre:           59,
			titleContains: "Code blocks",
			codeMarker:    "CodeBlock",
		},
		{
			name: "github-blog-agent-skills", file: "github-blog-agent-skills.html",
			url:           "https://github.blog/ai-and-ml/github-copilot/build-once-run-on-any-agent-a-practical-guide-to-agent-skills/",
			pre:           3,
			titleContains: "Build once, run on any agent",
			codeMarker:    "proof-agent",
		},
		{
			name: "github-docs-actions-go", file: "github-docs-actions-go.html",
			url:           "https://docs.github.com/en/actions/tutorials/build-and-test-code/go",
			pre:           12,
			titleContains: "Building and testing Go",
			codeMarker:    "go-version",
		},
		{
			name: "github-repo-readme", file: "github-repo-readme.html",
			url:           "https://github.com/daidaiJ/go-webfetch",
			pre:           3,
			titleContains: "go-webfetch",
			codeMarker:    "原始 HTML",
		},
		{
			name: "google-developers-knowledge-api", file: "google-developers-knowledge-api.html",
			url:           "https://developers.googleblog.com/supercharge-your-development-with-the-google-developer-knowledge-api-ecosystem/",
			pre:           3,
			titleContains: "Google Developer Knowledge API",
			codeMarker:    "gcloud developer-knowledge answer-query",
		},
		{
			name: "infoq-postgres-workflow", file: "infoq-postgres-workflow.html",
			url:           "https://www.infoq.cn/article/ASHxIY37Q9IFf52OWmo3",
			pre:           10,
			titleContains: "Postgres",
			codeMarker:    "workflow_executions",
		},
		{
			name: "juejin-performance", file: "juejin-performance.html",
			url:           "https://juejin.cn/post/7468655596641976320",
			pre:           103,
			titleContains: "前端性能优化",
			codeMarker:    "math.js",
		},
		{
			name: "kubernetes-node-swap", file: "kubernetes-node-swap.html",
			url:           "https://kubernetes.io/blog/2026/10/05/scaling-kubernetes-workloads-with-node-swap/",
			pre:           1,
			titleContains: "Node Swap",
			codeMarker:    "KubeletConfiguration",
		},
		{
			name: "meta-tlx", file: "meta-tlx.html",
			url:           "https://engineering.fb.com/2026/11/10/open-source/tlx-a-hardware-native-gpu-compiler-for-production-ml/",
			pre:           2,
			tables:        1,
			titleContains: "TLX",
			codeMarker:    "@triton.jit",
		},
		{
			name: "ms-devblogs-document-extraction", file: "ms-devblogs-document-extraction.html",
			url:           "https://devblogs.microsoft.com/dotnet/document-extraction-dotnet-preview/",
			pre:           20,
			titleContains: "DocumentExtractionClient",
			codeMarker:    "dotnet-document-extraction-samples",
		},
		{
			name: "mslearn-async", file: "mslearn-async.html",
			url:           "https://learn.microsoft.com/en-us/dotnet/csharp/language-reference/keywords/async",
			pre:           4,
			titleContains: "async keyword",
			codeMarker:    "ExampleMethodAsync",
		},
		{
			name: "rust-blog-1-100", file: "rust-blog-1-100.html",
			url:           "https://blog.rust-lang.org/2026/11/12/Rust-1.100.0/",
			pre:           8,
			titleContains: "Announcing Rust 1.100.0",
			codeMarker:    "rustup update stable",
		},
		{
			name: "segmentfault-jianying", file: "segmentfault-jianying.html",
			url:           "https://segmentfault.com/a/1190000047730941",
			pre:           20,
			titleContains: "剪映",
			codeMarker:    "Electron Desktop Client",
		},
		{
			name: "tencent-mysql-index", file: "tencent-mysql-index.html",
			url:           "https://cloud.tencent.com/developer/article/2542515",
			pre:           18,
			titleContains: "MySQL索引",
			codeMarker:    "create table if not exists",
		},
		{
			name: "zhangxinxu-pointer-capture", file: "zhangxinxu-pointer-capture.html",
			url:           "https://www.zhangxinxu.com/wordpress/2026/11/js-drag-set-pointer-capture/",
			pre:           2,
			titleContains: "setPointerCapture",
			codeMarker:    "setPointerCapture",
		},
		{
			name: "freecodecamp-shadcn-dark-mode", file: "freecodecamp-shadcn-dark-mode.html",
			url:           "https://www.freecodecamp.org/news/how-to-set-up-and-customize-light-and-dark-mode-in-shadcn-with-next-js/",
			pre:           29,
			titleContains: "shadcn",
			codeMarker:    "shadcn@latest init",
		},
		{
			name: "gitlab-docs-ci-yaml", file: "gitlab-docs-ci-yaml.html",
			url:           "https://docs.gitlab.com/ci/yaml/",
			pre:           185,
			titleContains: "CI/CD YAML syntax reference",
			codeMarker:    "bundle exec rspec",
		},
		{
			name: "go-goroutine-leak-profiles", file: "go-goroutine-leak-profiles.html",
			url:           "https://go.dev/blog/goroutine-leak-profiles",
			pre:           28,
			titleContains: "Goroutine Leak Profiles",
			codeMarker:    "processWorkItems",
		},
		{
			name: "hashnode-git-reflog", file: "hashnode-git-reflog.html",
			url:           "https://blog.zyvop.com/git-reflog-how-to-recover-from-almost-any-mistake-p2ohq",
			pre:           17,
			titleContains: "Git Reflog",
			codeMarker:    "git reflog",
		},
		{
			name: "jetbrains-kmp-toolchain", file: "jetbrains-kmp-toolchain.html",
			url:           "https://blog.jetbrains.com/kotlin/2026/10/start-your-next-kmp-app-with-kotlin-toolchain-0-13/",
			pre:           3,
			titleContains: "KMP App With Kotlin Toolchain",
			codeMarker:    "kotlin-agent-skills",
		},
		{
			name: "mdn-array-map", file: "mdn-array-map.html",
			url:           "https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/Array/map",
			pre:           18,
			titleContains: "Array.prototype.map()",
			codeMarker:    "array.map",
		},
		{
			name: "stackoverflow-json-schema", file: "stackoverflow-json-schema.html",
			url:           "https://stackoverflow.blog/2026/10/28/a-json-schema-is-not-an-ai-governance-layer/",
			pre:           6,
			titleContains: "JSON schema",
			codeMarker:    "payments.transfer",
		},
		{
			name: "webdev-web-platform-jun-2026", file: "webdev-web-platform-jun-2026.html",
			url:           "https://web.dev/blog/web-platform-06-2026",
			pre:           4,
			titleContains: "New to the web platform in June",
			codeMarker:    "field-sizing: content",
		},
	}

	seen := make(map[string]bool, len(pages))
	for _, tc := range pages {
		seen[tc.file] = true
		t.Run(tc.name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", "pages", tc.file))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(strings.ToLower(string(data[:min(len(data), 8192)])), "<html") {
				t.Fatal("fixture is not a full HTML page dump")
			}
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(data)))
			if err != nil {
				t.Fatalf("parse fixture: %v", err)
			}
			if got := doc.Find("pre").Length(); got != tc.pre {
				t.Fatalf("fixture contains %d <pre> elements, want %d (update fixture or expectation)", got, tc.pre)
			}
			result, diag, err := ProcessHTMLWithDiag(context.Background(), string(data), tc.url)
			if err != nil {
				t.Fatalf("process: %v", err)
			}

			if diag.PreBlocksInput != tc.pre {
				t.Errorf("PreBlocksInput = %d, want %d", diag.PreBlocksInput, tc.pre)
			}
			if diag.PreBlocksRestored != tc.pre {
				t.Errorf("PreBlocksRestored = %d, want %d", diag.PreBlocksRestored, tc.pre)
			}
			if diag.PreBlocksLost != 0 {
				t.Errorf("PreBlocksLost = %d, want 0", diag.PreBlocksLost)
			}

			fences := strings.Count(result.Markdown, "```") / 2
			if fences < tc.pre {
				t.Errorf("fenced code blocks = %d, want at least %d", fences, tc.pre)
			}
			if !strings.Contains(result.Markdown, tc.codeMarker) {
				t.Errorf("markdown missing code marker %q", tc.codeMarker)
			}
			if tc.titleContains != "" && !strings.Contains(result.Title, tc.titleContains) {
				t.Errorf("title = %q, want substring %q", result.Title, tc.titleContains)
			}
			if diag.TableHeadersPromoted != tc.tables {
				t.Errorf("TableHeadersPromoted = %d, want %d", diag.TableHeadersPromoted, tc.tables)
			}
		})
	}

	entries, err := os.ReadDir(filepath.Join("testdata", "pages"))
	if err != nil {
		t.Fatal(err)
	}
	var extra []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".html") {
			continue
		}
		if !seen[entry.Name()] {
			extra = append(extra, entry.Name())
		}
	}
	sort.Strings(extra)
	if len(extra) > 0 {
		t.Errorf("fixtures missing from golden table: %v", extra)
	}
}
