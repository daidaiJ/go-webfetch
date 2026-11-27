# 离线网页样本

这些 HTML 是真实文章正文容器的快照，供 `TestGoldenPages` 离线回归使用，运行测试不访问网络。

## 抓取约定

- 只保留文章正文容器，以及 `<head>` 中的标题/描述/作者/发布时间等元数据。
- 移除 `script`、`style`、`noscript`、`template`、`iframe`，保留图片与链接。
- 文件开头记录来源 URL、抓取日期和容器选择器，例如：

  ```html
  <!-- source: https://example.com/post | captured: 2026-11-27 | selector: article -->
  ```

- 抓取时优先使用正文容器，不用 `body`，避免导航与推荐流影响样本体积。
- 新增样本后必须同步 `parse/golden_pages_test.go` 的期望值；测试会检查样本目录中是否存在未登记的 `.html` 文件。

## 样本清单

| 文件 | 来源 | 选择器 | `<pre>` | 备注 |
|---|---|---|---:|---|
| `aws-trusted-identity.html` | https://aws.amazon.com/cn/blogs/security/know-the-identity-behind-the-role-authorize-and-audit-with-trusted-identity-propagation/ | `article` | 2 | 表头提升 2 |
| `cloudflare-nginx.html` | https://blog.cloudflare.com/nginx2root/ | `article` | 6 | 表头提升 4 |
| `cnblogs-rabbitmq.html` | https://www.cnblogs.com/youzhibing/p/23801837 | `#cnblogs_post_body` | 22 | 标题带作者后缀 |
| `colobu-jev-compatibility.html` | https://colobu.com/2026/09/21/jev-compatibility/ | `article` | 16 | `og:title` 是站点名「鸟窝」 |
| `devto-httpx.html` | https://dev.to/thedevsaddam/httpx-a-small-fluent-http-client-for-go-without-the-extra-dependencies-1cbp | `#article-body` | 14 | Dev.to 渲染后的代码块 |
| `docusaurus-code-blocks.html` | https://docusaurus.io/docs/markdown-features/code-blocks | `article` | 59 | 代码示例中含字面量 ```，围栏数多于 `<pre>` 数 |
| `freecodecamp-shadcn-dark-mode.html` | https://www.freecodecamp.org/news/how-to-set-up-and-customize-light-and-dark-mode-in-shadcn-with-next-js/ | `section.post-content` | 29 | Next.js/shadcn 主题代码 |
| `github-blog-agent-skills.html` | https://github.blog/ai-and-ml/github-copilot/build-once-run-on-any-agent-a-practical-guide-to-agent-skills/ | `.post__content` | 3 | GitHub Blog |
| `github-docs-actions-go.html` | https://docs.github.com/en/actions/tutorials/build-and-test-code/go | `.markdown-body` | 12 | GitHub Docs |
| `github-repo-readme.html` | https://github.com/daidaiJ/go-webfetch | `.markdown-body` | 3 | GitHub 仓库 README；页面标题为 `GitHub - owner/repo: ...` |
| `gitlab-docs-ci-yaml.html` | https://docs.gitlab.com/ci/yaml/ | `.docs-content` | 185 | GitLab Docs；约 720 KB 的大样本 |
| `go-goroutine-leak-profiles.html` | https://go.dev/blog/goroutine-leak-profiles | `div.Article` | 28 | Go Blog |
| `google-developers-knowledge-api.html` | https://developers.googleblog.com/supercharge-your-development-with-the-google-developer-knowledge-api-ecosystem/ | `section.blocks-container` | 3 | Google Developers Blog |
| `hashnode-git-reflog.html` | https://blog.zyvop.com/git-reflog-how-to-recover-from-almost-any-mistake-p2ohq | `.prose` | 17 | Hashnode 自定义域文章 |
| `infoq-postgres-workflow.html` | https://www.infoq.cn/article/ASHxIY37Q9IFf52OWmo3 | `article` | 10 | InfoQ 中文 |
| `jetbrains-kmp-toolchain.html` | https://blog.jetbrains.com/kotlin/2026/10/start-your-next-kmp-app-with-kotlin-toolchain-0-13/ | `div.content` | 3 | JetBrains Kotlin Blog |
| `juejin-performance.html` | https://juejin.cn/post/7468655596641976320 | `article` | 103 | 大体量代码样本 |
| `kubernetes-node-swap.html` | https://kubernetes.io/blog/2026/10/05/scaling-kubernetes-workloads-with-node-swap/ | `.td-content` | 1 | 只有 1 个 YAML 代码块 |
| `mdn-array-map.html` | https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/Array/map | `main` | 18 | MDN 文档页 |
| `meta-tlx.html` | https://engineering.fb.com/2026/11/10/open-source/tlx-a-hardware-native-gpu-compiler-for-production-ml/ | `article` | 2 | 表头提升 1 |
| `ms-devblogs-document-extraction.html` | https://devblogs.microsoft.com/dotnet/document-extraction-dotnet-preview/ | `article` | 20 | 原始页面 21 个 `<pre>`，正文容器 20 个 |
| `mslearn-async.html` | https://learn.microsoft.com/en-us/dotnet/csharp/language-reference/keywords/async | `main` | 4 | Microsoft Learn |
| `rust-blog-1-100.html` | https://blog.rust-lang.org/2026/11/12/Rust-1.100.0/ | `div.post` | 8 | 标题保留 `| Rust Blog` 后缀 |
| `segmentfault-jianying.html` | https://segmentfault.com/a/1190000047730941 | `article` | 20 | 标题保留分类前缀与作者后缀 |
| `stackoverflow-json-schema.html` | https://stackoverflow.blog/2026/10/28/a-json-schema-is-not-an-ai-governance-layer/ | `article` | 6 | Stack Overflow Blog |
| `tencent-mysql-index.html` | https://cloud.tencent.com/developer/article/2542515 | `.rno-markdown` | 18 | 标题带腾讯云站点后缀 |
| `webdev-web-platform-jun-2026.html` | https://web.dev/blog/web-platform-06-2026 | `article.devsite-article` | 4 | 标题保留 `| Blog` 后缀 |
| `zhangxinxu-pointer-capture.html` | https://www.zhangxinxu.com/wordpress/2026/11/js-drag-set-pointer-capture/ | `#content` | 2 | 标题带站点后缀 |

## 已知标题问题

以下样本的标题仍带站点噪音，当前只断言标题片段，不锁定完整标题：

- 博客园：`... - 青石路`
- Colobu：`og:title` 只有站点名「鸟窝」
- GitHub 仓库页：`GitHub - owner/repo: ...`
- Rust Blog：`... | Rust Blog`
- SegmentFault：`python - ... - Hommy`
- 腾讯云：`...-腾讯云开发者社区-腾讯云`
- web.dev：`... | Blog`
- 张鑫旭：`... « 张鑫旭-鑫空间-鑫生活`

这些属于标题清洗的独立改进点，不应影响代码块回归的判定。

## 已验证来源

以下站点在 2026-11-27 的抓取中可直接取得带代码块的正文，已加入样本：

- GitHub Blog、GitHub Docs、GitHub 仓库 README
- Microsoft .NET Blog、Microsoft Learn
- Dev.to、Hashnode、freeCodeCamp News、Stack Overflow Blog
- Go Blog、Rust Blog、Kubernetes Blog、JetBrains Kotlin Blog
- GitLab Docs、web.dev、MDN 文档
- SegmentFault
- AWS、Cloudflare、Meta、Google Developers、Docusaurus

GitLab Blog 的文章页抽测 3 篇只有行内 `<code>`、没有 `<pre>`，因此 GitLab 用 Docs 的 CI YAML 参考页覆盖。

## 候选来源与反爬观察

以下来源暂不适合作为代码块回归样本：

| 来源 | 观察 |
|---|---|
| DigitalOcean Community | 文章正文以 JSON 转义 Markdown 内嵌，静态 HTML 没有 `<pre>`；需要额外解析 JSON |
| GitLab Blog | 抽测文章无 `<pre>`，代码以行内 `<code>` 呈现；已用 GitLab Docs 覆盖 |
| OSChina | `/blog` 和文章页只返回约 3.7 KB 壳页面 |
| 51CTO | 首页和文章页只返回约 1 KB，疑似验证页 |
| V2EX | curl 连接被重置，TLS 客户端返回 403 |
| MDN Blog | RSS 内容异常（混入无关赞助文章），已改用 MDN 文档页 |

不建议纳入常规回归的站点：

- CSDN：登录/滑块与跳转频繁，页面结构不稳定。
- 知乎：登录墙与反爬跳转，正文不可稳定获取。
- 阿里云开发者社区：静态 HTML 的正文容器为空，正文在 JS 数据中，属于解析限制而非代码块问题。
- 微信公众号：链接时效与反爬限制强。

## 复测命令

```bash
go test ./parse -run TestGoldenPages -v
```

新增样本时，先抓取正文容器到本目录，再在 `parse/golden_pages_test.go` 中登记文件、URL、`<pre>` 数、标题片段、代码标记和表头提升数。
