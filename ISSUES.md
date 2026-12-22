# go-webfetch 反反爬改进记录

> 最后更新: 2026-12-22
> 版本: v0.4.0（defuddle 内容清理规则；累积 v0.2.0–v0.3.2 改进）

## 已修复问题

### ✅ 正文噪声清理规则吸收（v0.4.0，2026-12-22）

**改动**: `parse/rules_data.go`、`parse/rules_selectors.go`、`parse/rules_content.go`、`parse/html.go`

- 吸收 [kepano/defuddle](https://github.com/kepano/defuddle) v0.19.13 内容清理规则（MIT，来源与许可见 `THIRD_PARTY_NOTICES.md`）：隐藏元素扫描、166 条精确选择器、547 条部分匹配（539 字面量走 Aho-Corasick + 8 条正则）、正文内容模式清理、标题 permalink 锚点清理与标题扁平化。
- 内容模式覆盖目录、related/推荐、作者/分享/订阅块、boilerplate、元数据列表、面包屑、卡片网格、尾部孤立标题；在 defuddle 基础上补充 `Author` 标题识别。
- 保护代码块、表格、脚注、标题锚点、响应式显示 class、布局工具类、math/paywall 等；`empty:hidden` 仅移除真正无子节点的元素。
- 覆盖：`parse/defuddle_rules_test.go` 单测/反例护栏与 13 页 golden 噪声契约；28 个 golden 页面输出经消费方 `AssessContent` / `HasPageBody` 校验全部通过。
- 评估与耗时：gitlab-docs +约 6%，kubernetes 约 47ms，juejin +约 18%；详见 `docs/defuddle-rules-plan.md`、`docs/defuddle-rule-eval.md`。

### ✅ PDF 页码选择与页元数据（v0.3.0，2026-09-13）

**改动**: `parse/pdf.go`、`parse/router.go`、`result.go`、`webfetch.go`

- `ParsePDFFile` / `ParsePDFBytes` / `ParsePDFURL` 支持 `WithPDFPages`（1-based，自动去重升序、过滤越界页）、`WithPDFMaxPages`、`WithPDFHeuristic`。
- `FetchOptions.PDFPages` / `PDFMaxPages` 支持抓取 PDF 时指定页码；`FetchResult` 与 `PDFResult` 增加 `PageCount`（总页数）与 `Pages`（实际提取页码），`ProcessResponse` 按 Content-Type 回填。
- 覆盖：`parse/pdf_pages_test.go`。

### ✅ 离线 golden 回归语料（v0.3.0，2026-11-27）

**改动**: `parse/testdata/pages/`、`parse/golden_pages_test.go`

- 固化 28 个完整网页 HTML 样本，覆盖代码块、标题、表格、目录/related 噪声等形状；契约测试锁定 `pre` 数量、代码标记、标题片段与表头提升数。

### ✅ 输出文件碰撞与 source URL 透传（2026-12-14）

**改动**: `parse/router.go`、`store/filestore.go`

- `buildOutput` 接收并转发 `baseURL`，`WriteMarkdownFromReader` 不再把 sourceURL 写成空串；`sha256("")` 固定得到 `e3b0c4`，同秒同标题的多个结果会落到同一文件名。
- 文件改为 `O_CREATE|O_EXCL` 独占创建；同秒同名时更换 hash 种子重试（最多 100 次），仍保持 `{YYYYMMDD}_{HHMMSS}_{slug}_{hash6}.md` 命名，TTL 清理与本地清理正则无需变更。
- 写入失败时删除半成品文件。
- 覆盖：`store/filestore_collision_test.go` 并发同 URL/同标题写入得到互不覆盖的独立文件，且不同 source URL 进入文件名 hash；`parse/router_test.go` 校验落盘路径拿到调用方 baseURL。对应 websearch-mcpserver Issue #38。

### ✅ 标题 class 与单链接块保留（2026-12-03）

**改动**: `parse/html.go` — 新增 `retainStructure`，在 readability 提取前做两项结构修正：

- 去掉 `h1`–`h6` 的 class。go-readability 的 unlikely-candidate 正则包含 `header`，`longform-header-two` 这类标题 class 会导致整个标题被删除。
- 只包含一个文本链接的 `div` 转成 `p`。readability 对 `div` 的 `weight < 25 && linkDensity > 0.2` 规则会删掉整块，链接文字随之消失；`p` 不参与该规则。
- 页面导航用的 `div.header` 等容器仍按原规则剔除，没有全局豁免 `header` class。
- 覆盖：`parse/structure_retention_test.go` 固定标题保留、链接文字保留、header-like div 仍被剔除三条契约；修复前两条用例分别复现标题与链接丢失。

### ✅ 代码块保留与正文元数据（2026-11-27）

**改动**: `parse/html.go`、`parse/protect.go`

- 在任何清理前提取 `<pre>` 原始 HTML，替换为长文本占位符；清掉占位符 `div`/`section` 祖先的 `class`/`id`，避免 readability 的 class 权重误删。只包住一个代码块的工具栏容器（语言标签、复制按钮）压成占位段落，防止低分 `<div>` 兄弟节点被 readability 排除在正文之外。
- `preCleanHTML` 不再删除 `html`/`body`；噪声 class 改为 token 匹配，`has-sidebar`、`sidebar-visible`、`grid-cols-sidebar-content`、`vp-adaptive-theme` 等布局名不会再误删正文。含代码占位符的容器跳过噪声清理。
- 回填占位符后补 H1、提升无 `<th>` 表格的表头；标题用正文 H1 校正，去掉站点后缀/摘要，并处理 `og:title` 误填站点名的情况。`HTMLResult`/`Output`/`FetchResult` 暴露 `Byline`、`PublishedTime` 和 `PreBlocksInput/Restored/Lost` 等计数。
- 覆盖 AWS `code-toolbar`、VitePress `has-sidebar`、React `grid-cols-sidebar-content`、MDN `sidebars`、Rust Book `sidebar-visible`、Docusaurus `thin-scrollbar`、Google Developers `inner-block-content code-block`、Hexo/colobu 行号表等形状。
- 实测：AWS、VitePress、React、MDN、Rust Book、Docusaurus、go.dev、Kubernetes、Google Developers、Juejin、colobu 代码块零丢失；Docusaurus 59/59 恢复。剩余边界是正文由 JS 渲染、静态 HTML 只有空容器的站点（如阿里云开发者社区），这类页面没有 `<pre>` 可提取，不是代码块保护能解决的。

### ✅ P0：TLS 指纹伪装（已修复）

**改动**: `fetch/client.go` — 用 `github.com/bogdanfinn/tls-client`（Chrome 131 指纹）替换 Go 标准库 `net/http`。

**效果**: GitHub Raw CDN 从 WAFError → HTTP 200（30,927 chars）。Cloudflare TLS 层拦截已被突破。

### ✅ P0：请求头补全（已修复）

**改动**: `fetch/client.go` — 新增完整的 Chrome 131 请求头集合（13 个）：`Sec-Ch-Ua`, `Sec-Fetch-*`, `Upgrade-Insecure-Requests`, `Cache-Control`, `Priority` 等，按真实浏览器顺序发送。

### ✅ P1：重试/退避策略（已修复）

**改动**: `fetch/client.go:Get()` — 内置指数退避重试（默认 3 次，429/503/502 自动重试）。`Config.MaxRetries` 可配置。

### ✅ P2：HTTP/2 可控（已修复）

**改动**: 强制 HTTP/1.1，避免 HTTP/2 SETTINGS 帧指纹被检测，同时解决 HTTP/2 连接挂死问题。

### ✅ P2：GitHub URL raw 转换（保留）

`normalizeURL` 的 GitHub blob→raw 转换**保留**。TLS 修复后 `raw.githubusercontent.com` 可直接访问，raw 内容（30KB 纯文本）比 blob 页面（498KB HTML）更适合 AI 消费。

### ✅ 新增：UseSystemProxy

**改动**: `Config.UseSystemProxy` + `fetch/client_proxy_windows.go` — 自动读取 `HTTP_PROXY`/`HTTPS_PROXY` 环境变量，Windows 额外从注册表读取 IE 代理设置。

---

## 仍存在的问题

### ⚠️ Turnstile JS 挑战（需代理/浏览器）

**影响站点**: `www.capsolver.com` 等 Cloudflare Turnstile 保护站点。

**原因**: Turnstile 是 JavaScript 挑战，TLS 指纹只能过第一关。Turnstile 要求浏览器执行 JS 计算 proof-of-work，纯 HTTP 客户端无法完成。

**当前测试结果**:

| URL | 状态 | 内容量 |
|-----|------|--------|
| `raw.githubusercontent.com/D4Vinci/Scrapling/main/README.md` | ✅ HTTP 200 | 30,927 chars |
| `github.com/D4Vinci/Scrapling/blob/main/README.md` (→ raw) | ✅ HTTP 200 | 30,927 chars |
| `www.capsolver.com/blog/web-scraping/scrapling-capsolver` | ⚠️ Turnstile | challenge 页面 |

**修复方向**:
- 配置代理（`UseSystemProxy` + 住宅/数据中心代理）
- 未来可选：headless browser fallback（chromedp/rod）

### ⚠️ JS 渲染页面（长期）

纯 HTTP 客户端无法执行 JavaScript。Google 搜索等 SPA 页面返回空壳。需要 headless browser fallback。

---

## 架构变更

| 文件 | 变更 |
|------|------|
| `fetch/client.go` | tls-client + Chrome 131 指纹 + HTTP/1.1 + 重试 + 系统代理 |
| `fetch/client_proxy_windows.go` | Windows 注册表代理读取 |
| `fetch/client_proxy_other.go` | 非 Windows 平台占位 |
| `fetch/detector.go` | turnstile 误判修复（仅在 Cloudflare 环境或短内容时触发） |
| `fetch/detector_test.go` | fhttp 类型适配 |
| `parse/router.go` | fhttp.Response 类型适配 |
| `parse/html_test.go` | fhttp 类型适配 |
| `webfetch.go` | `UseSystemProxy` + `MaxRetries` + method: `tls-impersonation`；PDFOption 与 FetchOptions |
| `webfetch_test.go` | 新增 WAF 绕过验证测试 |
| `parse/pdf.go` | 页码选择、页元数据、ledongthuc/pdf 文本清理与启发式结构化 |
| `parse/rules_data.go` | defuddle v0.19.13 规则数据（来源/版本/commit/MIT） |
| `parse/rules_selectors.go` | 隐藏元素扫描、精确/部分选择器、Aho-Corasick、保护逻辑 |
| `parse/rules_content.go` | 正文内容模式清理、标题锚点清理与扁平化 |
| `parse/defuddle_rules_test.go` | 规则单测、反例护栏与 golden 噪声契约 |
| `parse/testdata/pages/` | 28 个 golden 页面离线样本 |

---

## 参考

- [bogdanfinn/tls-client](https://github.com/bogdanfinn/tls-client) — Go TLS 指纹伪装（uTLS 封装）
- [go-rod/rod](https://github.com/go-rod/rod) — Go headless browser（未来 JS 渲染方案）
- [Scrapling (Python)](https://github.com/D4Vinci/Scrapling) — 反反爬设计参考（curl_cffi TLS 伪装）
