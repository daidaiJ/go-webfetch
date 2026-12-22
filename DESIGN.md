# go-webfetch 设计文档 v3

> Go 原生 Web 抓取 + PDF 解析引擎 — 可复用 Go 包，集成到其他项目
>
> 最后同步: 2026-12-22（对应 v0.4.0 实现）

---

## 1. 包定位

```
两个独立但互补的公共能力：
  ① Fetch    — 给定 URL，抓取网页内容转 Markdown
  ② ParsePDF — 给定 PDF 文件/URL，解析为结构化 Markdown

大内容统一卸载到本地 .md 文件，返回路径让 agent 自行探索
```

---

## 2. 选型决策（已确认）

| # | 决策点 | 最终选择 | 库 |
|---|--------|---------|-----|
| 1 | HTML→MD | 成熟高星维护库 | `github.com/JohannesKaufmann/html-to-markdown` (1.2k★, 活跃维护) |
| 2 | 正文提取 | go-readability + CSS 启发式 fallback | `github.com/go-shiori/go-readability` + goquery 启发式 |
| 3 | HTML 清理 | goquery + defuddle 规则集 | `github.com/PuerkitoBio/goquery` + [kepano/defuddle](https://github.com/kepano/defuddle) v0.19.13 规则（MIT） |
| 4 | PDF 解析 | 纯 Go PDF 文本提取库 | `github.com/ledongthuc/pdf` |
| 5 | HTTP 客户端 | TLS 指纹伪装 + 浏览器请求头 | `github.com/bogdanfinn/tls-client`（Chrome 131 指纹，强制 HTTP/1.1） |
| 6 | 文件存储 | 固定目录 + 时间哈希 | `{dir}/{YYYYMMDD}_{HHMMSS}_{title_slug}_{hash6}.md` |
| 7 | 包结构 | 对外表现多包，内部按需拆分 | 见 §3 |
| 8 | PDF 启发式 | 默认开启，可单次调用覆盖 | `WithPDFHeuristic(bool)` / `Config.PDFMaxPages` |

### 关于 goquery 的必要性

goquery 在有 go-readability 的情况下**仍然需要**，原因：

```
go-readability 的职责：从完整 HTML 中提取「正文区域」的 HTML 片段
goquery 的职责：  在 readability 提取前后做 DOM 操作

具体分工：
  提取前（goquery）：
    - 移除噪声标签：header/footer/nav/aside/form/svg/iframe 等
    - 移除隐藏元素：defuddle 隐藏扫描 + display:none / visibility:hidden / opacity:0
    - defuddle 精确/部分匹配选择器清理
    - 结构保留：去掉标题 class、单链接 div 转 p、保护关键结构标签
    - 这些噪声会干扰 readability 的评分算法，提前清除提高准确率

  提取后（goquery）：
    - 正文内容模式清理：目录、related、作者/分享/订阅块、面包屑等
    - 标题 permalink 锚点清理与标题扁平化
    - 链接绝对化：将相对 href 转为绝对 URL
    - 标题提取 fallback：og:title → <title> → <h1>
    - 启发式 fallback 路径：当 readability 失败时，用 goquery 做 CSS 选择器链选取

两者是「预处理 + 提取 + 后处理」的流水线关系，不是替代关系。
```

---

## 3. 包结构

```
go-webfetch/
├── go.mod                          # module github.com/daidaiJ/go-webfetch
│
├── webfetch.go                     # 公共门面：Engine, New(), Config, Fetch(), ParsePDF*(), PDFOption
├── result.go                       # FetchResult, PDFResult, FetchOptions
├── errors.go                       # WAFError, SSRFError, TimeoutError, EmptyContentError, NotFoundError, ...
│
├── fetch/
│   ├── client.go                   # tls-client（Chrome 131 指纹）、Chrome 请求头、重试、代理
│   ├── client_proxy_windows.go     # Windows 系统代理读取
│   ├── client_proxy_other.go       # 非 Windows 平台占位
│   ├── detector.go                 # 反爬/WAF 检测
│   └── detector_test.go            # WAF 检测单元测试
│
├── parse/
│   ├── html.go                     # HTML 预清理、结构保护、readability/启发式、html→md 管线
│   ├── protect.go                  # <pre> 代码块保护与回填
│   ├── rules_data.go               # defuddle 规则数据（来源/版本/commit/MIT）
│   ├── rules_selectors.go          # 隐藏元素扫描、精确/部分选择器、Aho-Corasick、保护逻辑
│   ├── rules_content.go            # 正文内容模式清理、标题锚点清理与扁平化
│   ├── pdf.go                      # PDF 解析管线（ledongthuc/pdf + 页码选择 + 启发式）
│   ├── router.go                   # Content-Type 分派、输出决策、StoreWriter 接口
│   └── testdata/pages/             # 28 个 golden 页面离线样本
│
├── guard/
│   └── ssrf.go                     # SSRF 防护：DNS→IP→内网校验
│
├── store/
│   └── filestore.go                # 文件写入 + TTL 清理 + 时间哈希命名 + O_EXCL 独占创建
│
├── docs/
│   ├── defuddle-rules-plan.md      # defuddle 规则取舍与实施记录
│   └── defuddle-rule-eval.md       # 收益/耗时评估
├── THIRD_PARTY_NOTICES.md          # 第三方规则来源与 MIT 许可
└── ISSUES.md                       # 反爬与解析改进记录
```

**对外暴露：**
- `import "github.com/daidaiJ/go-webfetch"` — 主包，包含 Engine 和所有公共类型
- 内部子包 `fetch/` `parse/` `guard/` `store/` 由主包编排，调用方只感知一个 import 路径
- `parse.ProcessHTML` 可用于离线 HTML 转换（测试与消费方集成使用）

---

## 4. 公共 API

### 4.1 Config

```go
type Config struct {
    // ── HTTP ──
    UserAgent       string            // 默认 Chrome 131 UA
    ExtraHeaders    map[string]string // 额外请求头
    Timeout         time.Duration     // 单次请求超时，默认 15s
    MaxRedirects    int               // 默认 5

    // ── 代理 ──
    ProxyURL        string            // HTTP 代理地址，如 "http://user:pass@host:port"
                                        // 支持 http/https/socks5；优先级高于系统代理
    UseSystemProxy  bool              // 读取 HTTP_PROXY/HTTPS_PROXY；Windows 额外读取注册表

    // ── 安全 ──
    BlockPrivateIP  bool              // SSRF 防护，默认 true
    MaxURLLength    int               // 默认 2048
    MaxBodyBytes    int64             // 下载上限，默认 5MB

    // ── 内容输出 ──
    MaxInlineLines   int              // Markdown 超过此行数则写文件，默认 100
    MaxInlineChars   int              // Markdown 超过此字符数则写文件，默认 0（不启用）
    MaxContentLength int              // 内容超过此字符数写文件，默认 100000（100KB）
    FileOutputDir    string           // 文件输出目录，默认 os.TempDir()/webfetch/
    FileTTL          time.Duration    // 文件保留时间，默认 24h
    Store            StoreWriter      // 自定义输出写入器；nil 使用内置 FileStore

    // ── 反爬 ──
    FastFailWAF      bool             // 保留字段；引擎固定快速失败，遇 WAF 返回 WAFError
    MaxRetries       int              // 最大重试次数，默认 3（429/502/503 指数退避）

    // ── PDF ──
    PDFMaxPages      int              // 最大解析页数，默认 200；0 表示不截断
    PDFHeuristic     bool             // 默认 true；单次调用用 WithPDFHeuristic(false) 覆盖
}
```

### 4.2 Result 类型

```go
type FetchResult struct {
    URL         string        `json:"url"`
    FinalURL    string        `json:"final_url"`
    Title       string        `json:"title"`
    StatusCode  int           `json:"status_code"`
    ContentType string        `json:"content_type"`
    Method      string        `json:"method"` // "tls-impersonation"
    FetchedAt   time.Time     `json:"fetched_at"`
    Elapsed     time.Duration `json:"elapsed"`

    Mode        string        `json:"mode"`            // "inline" | "saved_to_file"
    Markdown    string        `json:"markdown,omitempty"`
    FilePath    string        `json:"file_path,omitempty"`

    TotalLines  int           `json:"total_lines,omitempty"`
    TotalChars  int           `json:"total_chars,omitempty"`
    Summary     string        `json:"summary,omitempty"`
    AgentHint   string        `json:"agent_hint,omitempty"`

    // PDF 内容（application/pdf）时携带
    PageCount   int           `json:"page_count,omitempty"` // 文档总页数
    Pages       []int         `json:"pages,omitempty"`      // 实际提取的页码

    // 网页正文元数据与抽取诊断
    Byline               string     `json:"byline,omitempty"`
    PublishedTime        *time.Time `json:"published_time,omitempty"`
    PreBlocksInput       int        `json:"pre_blocks_input,omitempty"`
    PreBlocksRestored    int        `json:"pre_blocks_restored,omitempty"`
    PreBlocksLost        int        `json:"pre_blocks_lost,omitempty"`
    TableHeadersPromoted int        `json:"table_headers_promoted,omitempty"`
    TitleInjected        bool       `json:"title_injected,omitempty"`

    Error       string        `json:"error,omitempty"`
    ErrorType   string        `json:"error_type,omitempty"`
}

type PDFResult struct {
    SourcePath  string        `json:"source_path"`
    Title       string        `json:"title"`
    PageCount   int           `json:"page_count"`      // 文档总页数（不受 Pages/MaxPages 影响）
    Pages       []int         `json:"pages,omitempty"` // 实际提取的页码
    Method      string        `json:"method"`          // "ledongthuc/pdf"

    Mode        string        `json:"mode"`
    Markdown    string        `json:"markdown,omitempty"`
    FilePath    string        `json:"file_path,omitempty"`

    TotalLines  int           `json:"total_lines,omitempty"`
    TotalChars  int           `json:"total_chars,omitempty"`
    Summary     string        `json:"summary,omitempty"`
    AgentHint   string        `json:"agent_hint,omitempty"`

    Error       string        `json:"error,omitempty"`
    ErrorType   string        `json:"error_type,omitempty"`
}

type FetchOptions struct {
    MaxInlineLines *int
    MaxInlineChars *int
    Store          StoreWriter // 覆盖本次调用的输出写入器；nil 沿用 Config.Store
    PDFPages       []int       // 抓取 PDF 时按指定页解析（1-based）
    PDFMaxPages    *int
}
```

### 4.3 AgentHint 生成规则

```go
// 当 Mode="saved_to_file" 时自动生成 AgentHint
// 模板：
//   "内容已写入 {FilePath}，共 {TotalLines} 行（{TotalChars} 字符），内容较长。
//    建议不要一次性读取，可用以下方式探索：
//    - read_file(path, offset=0, limit=100) 分段读取
//    - grep_search('关键字', path) 搜索定位目标段落
//    预览（前 5 行有效内容，跳过空行与分隔线）：
//    {Summary}"
```

### 4.4 引擎 API

```go
func New(cfg Config) (*Engine, error)

// ── 网页抓取 ──
func (e *Engine) Fetch(ctx context.Context, url string) (*FetchResult, error)
func (e *Engine) FetchWithOpts(ctx context.Context, url string, opts FetchOptions) (*FetchResult, error)

// ── PDF 解析（可选 PDFOption 覆盖 Config 默认值）──
func (e *Engine) ParsePDFFile(ctx context.Context, filePath string, opts ...PDFOption) (*PDFResult, error)
func (e *Engine) ParsePDFBytes(ctx context.Context, data []byte, name string, opts ...PDFOption) (*PDFResult, error)
func (e *Engine) ParsePDFURL(ctx context.Context, url string, opts ...PDFOption) (*PDFResult, error)

func WithPDFPages(pages []int) PDFOption     // 1-based，自动去重升序、过滤越界页；优先于 MaxPages
func WithPDFMaxPages(n int) PDFOption        // 0 表示不截断
func WithPDFHeuristic(b bool) PDFOption

// ── 自定义输出 ──
type StoreWriter = parse.StoreWriter // WriteMarkdown / WriteMarkdownFromReader
type Cleaner interface { Clean() (int, error) }

// ── 维护 ──
func (e *Engine) CleanFiles() (int, error) // 自定义存储未实现 Cleaner 时返回 (0, nil)
func (e *Engine) Close() error
```

---

## 5. 处理管线

### 5.1 Fetch 管线

```
URL
 │
 ▼
┌──────────────────┐
│ 1. URL 规范化     │  trim；GitHub blob URL → raw URL
│    + 校验         │  格式/长度/协议白名单
└───────┬──────────┘
        ▼
┌──────────────────┐
│ 2. SSRF 防护      │  DNS → IP → 内网/保留地址校验
└───────┬──────────┘
        ▼
┌──────────────────┐
│ 3. HTTP GET       │  tls-client Chrome 131 指纹 + Chrome 请求头
│                   │  HTTP/1.1；429/502/503 指数退避重试（默认 3 次）
│                   │  代理：ProxyURL > 系统代理 > 无代理
└───────┬──────────┘
        ▼
┌──────────────────┐
│ 4. 状态码快速失败  │  404/410 → NotFoundError；其他 4xx/5xx → 错误
└───────┬──────────┘
        ▼
┌──────────────────┐
│ 5. WAF 检测       │  状态码/响应头/响应体前 8KB 扫描（见 §7）
└───────┬──────────┘
        │ 命中 → WAFError（快速失败，无无头浏览器降级）
        ▼
┌──────────────────┐
│ 6. Content-Type   │
│    分派            │
└───────┬──────────┘
        │
   ┌────┼──────────┬──────────┬──────────┐
   ▼    ▼          ▼          ▼          ▼
  HTML  text/md   PDF        JSON    text/*
   │    │          │          │        │
   ▼    ▼          ▼          ▼        ▼
  ⑥    直通      调用内部    JSON     原样
              ParsePDF管线  格式化    返回
   │               │
   └───────┬───────┘
           ▼
┌──────────────────┐
│ 7. 空内容检测     │  title 为空且正文 < 50 字符 → EmptyContentError
└───────┬──────────┘
        ▼
┌──────────────────┐
│ 8. 输出决策       │  lines > MaxInlineLines || chars > MaxInlineChars
│                   │  || chars > MaxContentLength ?
└───────┬──────────┘
   ┌────┴────┐
   ▼         ▼
  inline    saved_to_file
  返回文本   写入文件（StoreWriter），返回路径+行数+AgentHint
             写文件失败时 fallback 到 inline
```

`FetchResult.Method` 当前固定为 `tls-impersonation`。

### 5.2 HTML 处理子管线（步骤⑥详细展开）

```
原始 HTML
 │
 ▼
┌─────────────────────────────────┐
│ ⑥-0 代码块保护（先于所有清理）    │
│  提取全部 <pre> 原始 HTML         │
│  替换为长文本占位符               │
│  清占位符 div/section 祖先        │
│  class/id（不依赖具体 class 名）  │
│  单代码块工具栏容器压成占位段落    │
└───────┬─────────────────────────┘
        ▼
┌─────────────────────────────────┐
│ ⑥-a goquery 预清理              │
│  移除噪声标签：                   │
│    script, style, noscript,      │
│    template, header, footer,     │
│    nav, aside, form, input,      │
│    button, textarea, select,     │
│    svg, iframe, embed, object,   │
│    applet, dialog, menu          │
│  defuddle 噪声清理：              │
│    - 隐藏元素扫描（hidden class、 │
│      style display/visibility/   │
│      opacity、aria-hidden 等）    │
│    - 166 条精确选择器             │
│    - 547 条部分匹配（539 字面量  │
│      走 Aho-Corasick + 8 正则）   │
│  class 按 token 匹配，保留        │
│  has-sidebar / sidebar-visible   │
│  等布局名；不删 html/body         │
│  跳过含代码块占位符的容器         │
│  保护响应式显示 class、脚注列表、  │
│  表头表格、inline/level section  │
│  id、math/paywall 等              │
└───────┬─────────────────────────┘
        ▼
┌─────────────────────────────────┐
│ ⑥-a2 结构保留（retainStructure） │
│  - 去掉 h1–h6 的 class           │
│  - 只含一个链接的 div 转 p        │
└───────┬─────────────────────────┘
        ▼
┌─────────────────────────────────┐
│ ⑥-b 结构锚定（anchorStructure）  │
│  给标题/列表/表格/代码块/引用等   │
│  加 data-wf-struct 标记           │
└───────┬─────────────────────────┘
        ▼
┌─────────────────────────────────┐
│ ⑥-c go-readability 正文提取      │
│  输入：预清理后的完整 HTML         │
│  输出：正文区域的 HTML 片段        │
│  附带：标题、作者、发布日期        │
└───────┬─────────────────────────┘
        │
   ┌────┴──────────────┐
   │ 提取成功?           │
   │ (正文 ≥ 200 字符)   │
   ├─ 是 → 使用 readability 结果
   └─ 否 → CSS 启发式 fallback
              main > article > [role=main]
              > .post-content > .article-content
              > .entry-content > .post-body
              > [class*="content"] > [class*="article"]
              > [id*="content"] > [id*="article"] > body
        │
        ▼
┌─────────────────────────────────┐
│ ⑥-d 正文清理与后处理             │
│  回填 <pre> 占位符（丢失计数）     │
│  defuddle 内容模式清理：          │
│    - 目录 / TOC 列表              │
│    - related / 推荐区块           │
│    - 作者简介 / CTA / 分享订阅块   │
│    - boilerplate / 元数据列表     │
│    - 面包屑 / 卡片网格 / 尾部孤立标题│
│  标题 permalink 锚点清理与扁平化   │
│  正文缺标题时补 H1                │
│  无 <th> 表格按保守规则提升表头    │
│  链接绝对化：相对 href → 绝对 URL  │
│  （跳过 <pre> 内的代码示例）       │
│  标题提取：og:title > <title> > h1│
│  标题校正：正文 H1 去站点后缀/摘要 │
│  og:title 误填站点名时改用文章标题  │
│  byline/published 回退到 meta 提取 │
└───────┬─────────────────────────┘
        ▼
┌─────────────────────────────────┐
│ ⑥-e html-to-markdown 转换        │
│  GFM 插件（表格、代码块、列表）    │
│  heading_style: ATX              │
│  保留：表格、代码块、链接、列表    │
└───────┬─────────────────────────┘
        ▼
     Markdown 文本（cleanMarkdown 折叠多余空行）
```

规则来源与许可见 `THIRD_PARTY_NOTICES.md`，规则取舍与收益/耗时见 `docs/defuddle-rules-plan.md`、`docs/defuddle-rule-eval.md`。

### 5.3 ParsePDF 管线

```
输入：文件路径 / []byte / URL
 │
 ▼
┌──────────────────┐
│ 1. 输入归一化      │  URL → 下载字节；bytes → 写临时文件
└───────┬──────────┘
        ▼
┌──────────────────┐
│ 2. 页码选择        │  Pages 非空 → 去重升序并过滤越界页
│                   │  否则按 MaxPages 截前 N 页（<=0 全部）
│                   │  无有效页 → PDFParseError
└───────┬──────────┘
        ▼
┌──────────────────┐
│ 3. ledongthuc/pdf │  逐页提取纯文本；跳过空页
│    逐页提取        │  页间以 --- 分隔
└───────┬──────────┘
        ▼
┌──────────────────┐
│ 4. 文本清理        │  合并 CJK/数字/标点单字行与短 CJK 行
│    cleanPDFText   │  折叠多余空行
└───────┬──────────┘
        ▼
┌──────────────────┐
│ 5. 是否启用启发式? │  WithPDFHeuristic / 默认 true
└───────┬──────────┘
        │
   ┌────┴────┐
   │         │
   ▼ off     ▼ on
 直接拼接    ┌──────────────────────────┐
 页间 ---    │ 段落/标题/列表/代码块识别  │
             │  • 全大写行 + 后跟空行 → # │
             │  • 章节编号行 → #         │
             │  • 短行(<60) + 后跟空行   │
             │    且不以句号结尾 → ##    │
             │  • •/-/*/→/· → 无序列表   │
             │  • 数字. → 有序列表       │
             │  • 连续缩进 ≥4 空格 → 代码│
             │  • 移除纯页码行           │
             └──────────────────────────┘
        │
        ▼
┌──────────────────┐
│ 6. 拼装结果        │  标题取首个非空且 <200 字符的行
│                   │  返回 PageCount（总页数）与 Pages（提取页码）
└───────┬──────────┘
        ▼
┌──────────────────┐
│ 7. 输出决策        │  同 Fetch：行数/字符数/内容上限判断
└──────────────────┘
```

**启发式可配置的意义：**

```go
// 场景 A：学术论文/技术文档 → 启用启发式（结构信息有价值）
engine, _ := webfetch.New(webfetch.Config{})

// 场景 B：纯文本型 PDF（发票/表格/表单）→ 单次调用关闭启发式
p, _ := engine.ParsePDFFile(ctx, "/path/invoice.pdf", webfetch.WithPDFHeuristic(false))

// 指定页码（1-based）
p, _ = engine.ParsePDFFile(ctx, "/path/report.pdf", webfetch.WithPDFPages([]int{1, 3, 5}))
```

启发式基于 ledongthuc/pdf 提取的**纯文本**做模式匹配，不依赖 HTML 信息。

---

## 6. 文件命名策略

```
{FileOutputDir}/{YYYYMMDD}_{HHMMSS}_{title_slug}_{hash6}.md

示例：
  /tmp/webfetch/20260528_143052_go-webfetch-design_a3f2b1.md
  /tmp/webfetch/20260528_143200_annual-report-2025_f8c912.md

组成：
  YYYYMMDD_HHMMSS  — 抓取时间，agent 一眼能看出文件新旧
  title_slug       — 标题的 URL-safe slug（Unicode 字母/数字转小写，其他转 -，截断到 40 字符）
  hash6            — sha256(sourceURL)[:6]，防同名冲突

写入规则：
  - 以 O_CREATE|O_EXCL 独占创建；同秒内同名时更换 hash 种子重试（最多 100 次），绝不覆盖已有结果
  - source URL 由 parse.ProcessResponse 透传；不同 URL 即使标题相同也会得到不同 hash
  - 写入失败时删除半成品文件，不留下不可读的 .md 残片

设计取舍：
  - 不开放完整文件名参数。调用方传固定名会把唯一性、路径穿越校验与 TTL 清理模式推给下游；
    库内生成 + O_EXCL 重试能对所有调用方生效。
  - 若后续确有命名空间需求，只增加经 slug 清洗的前缀选项，文件名主体仍由库内补时间戳/hash 并保证不覆盖。

自定义输出：
  - Config.Store 替换引擎默认写入器；FetchOptions.Store 按单次调用覆盖。
  - 实现 StoreWriter 即可把内容流式写到网络端点/对象存储，命名与唯一性由该写入器负责。
  - 可选实现 Cleaner（Clean() (int, error)）；实现后 CleanFiles 委托清理，否则对该存储不执行清理。

agent 友好性：
  - 文件名自带时间和标题含义，不需要打开文件就能判断内容
  - 相同 URL 不同时间抓取会产生不同文件名（时间戳区分）
  - 固定目录，agent 可以 ls/glob 列出所有缓存文件
```

---

## 7. 反爬 WAF 检测

```go
// 检测维度（全部基于单次响应，< 5ms 开销）

// 1. HTTP 状态码 + 响应头
403/429 + Server 含 cloudflare 或存在 CF-RAY → waf_blocked:cloudflare
存在 X-DD-B / X-Datadome 头                   → waf_blocked:datadome
403                                          → waf_blocked:forbidden
429                                          → waf_blocked:rate_limited

// 2. 响应体前 8KB 关键词扫描
challenge-platform, jschl, cf-chl-bypass,
checking your browser, just a moment, attention required,
安全验证, 验证码, 人机验证, 访问异常, unusual traffic,
are you a human, verify you are human
turnstile 仅在 Cloudflare 环境或响应体 < 2000 字节时参与匹配，避免误判

// 3. JS 渲染依赖检测
enable javascript, requires javascript, 请启用 javascript, 请启用js
  → js_render_required

// 快速失败策略：
//   检测到 WAF → 立即返回 WAFError
//   当前版本未集成无头浏览器降级
```

HTTP 客户端层（`fetch/client.go`）：

```
- tls-client Chrome 131 TLS 指纹，强制 HTTP/1.1
- 完整 Chrome 请求头（含 UA 共 13 项），按浏览器顺序发送
- 429/502/503 指数退避重试，默认 3 次（1s 起、5s 封顶 + 0–500ms 抖动）
- 代理优先级：显式 ProxyURL > 系统代理（环境变量 / Windows 注册表）> 无代理
- GitHub blob URL 自动转为 raw.githubusercontent.com
```

---

## 8. 错误体系

```go
// 调用方可 errors.As 判断错误类型

type WAFError struct {
    Reason string   // "waf_blocked:cloudflare" | "challenge_detected:..." | "js_render_required" 等
    URL    string
}

type SSRFError struct {
    Host string
    IP   string
}

type TimeoutError struct {
    URL string
}

type UnsupportedContentTypeError struct {
    ContentType string
}

type PDFParseError struct {
    Source string   // 文件路径或 "bytes:{name}"
    Reason string
}

type EmptyContentError struct {
    URL       string
    Title     string
    CharCount int
}

type NotFoundError struct {
    URL        string
    StatusCode int
}
```

---

## 9. 抓取客户端与反反爬细节

```
编译/运行形态：
  纯 Go HTTP 客户端，无 CGO、无无头浏览器运行时依赖
  go build 即可得到完整抓取能力

请求特征：
  tls-client Chrome 131 指纹 + Chrome 131 UA + 完整浏览器请求头
  HTTP/1.1（规避 HTTP/2 SETTINGS 帧指纹与连接挂死）

重试与退避：
  仅重试网络错误与 429/502/503；404/410 快速失败
  MaxRetries 默认 3，退避时间 1s/2s/4s（封顶 5s）+ 随机抖动

代理：
  ProxyURL 优先；UseSystemProxy 时先读 HTTP_PROXY/HTTPS_PROXY，
  Windows 平台再读注册表 IE 代理设置

边界：
  Turnstile / JS 挑战页面需要浏览器执行 JS，纯 HTTP 客户端无法完成；
  此类页面会返回 WAFError，由调用方决定代理或换源
```

---

## 10. 使用示例

```go
// ── 基本用法（默认按行数判断）──
engine, _ := webfetch.New(webfetch.Config{
    MaxInlineLines: 100,
    FileOutputDir:  "/tmp/webfetch-cache",
})

// ── 也可以按字符数判断，或两者同时设置 ──
engine, _ = webfetch.New(webfetch.Config{
    MaxInlineLines: 200,             // 超过 200 行写文件
    MaxInlineChars: 50_000,          // 或超过 50000 字符写文件（任一触发）
    FileOutputDir:  "/tmp/webfetch-cache",
})

// ── 只按字符数，不按行数（Config 中 0 会回落默认 100，用 FetchOptions 覆盖）──
noLineLimit := 0
charLimit := 30_000
r, _ := engine.FetchWithOpts(ctx, "https://example.com/article", webfetch.FetchOptions{
    MaxInlineLines: &noLineLimit,
    MaxInlineChars: &charLimit,
})

// 网页抓取
r, _ := engine.Fetch(ctx, "https://example.com/article")
switch r.Mode {
case "inline":
    fmt.Println(r.Markdown)
case "saved_to_file":
    fmt.Printf("内容已保存: %s (%d 行)\n", r.FilePath, r.TotalLines)
    fmt.Printf("预览: %s\n", r.Summary)
    // → agent 用 read_file(r.FilePath, offset=0, limit=100) 逐段读取
}

// PDF 解析
p, _ := engine.ParsePDFFile(ctx, "/path/to/report.pdf")
fmt.Printf("PDF: %d 页 → %s (%d 行)\n", p.PageCount, p.FilePath, p.TotalLines)

// 远程 PDF（自动下载+解析，指定页码）
p, _ = engine.ParsePDFURL(ctx, "https://example.com/whitepaper.pdf", webfetch.WithPDFPages([]int{1, 2}))
fmt.Printf("PDF: total=%d extracted=%v\n", p.PageCount, p.Pages)

// 抓取 PDF 并指定页码
r, _ = engine.FetchWithOpts(ctx, "https://example.com/report.pdf",
    webfetch.FetchOptions{PDFPages: []int{1, 3}})
```

---

## 11. 优化与变更记录

| 版本 | 内容 |
|------|------|
| v0.1.0 | 初始版本：Fetch / ParsePDF、SSRF、WAF 检测、输出落盘 |
| v0.2.0 | TLS 指纹伪装（Chrome 131）、Chrome 请求头、HTTP/1.1、429/502/503 重试、系统代理 |
| v0.3.0 | 代码块保护与正文元数据、标题校正、`«` 标题分隔符、28 页离线 golden 语料、PDF 页码选择与页元数据 |
| v0.3.1 | 保留 header class 标题、单链接块文字 |
| v0.3.2 | 输出文件 `O_EXCL` 独占创建、source URL 透传、自定义 `StoreWriter`/`Cleaner` |
| v0.4.0 | 吸收 defuddle v0.19.13 内容清理规则：隐藏元素/精确/部分选择器、正文内容模式、标题 permalink 清理与扁平化 |

详细修复记录见 [ISSUES.md](ISSUES.md)；v0.4.0 规则评估与实施见 [docs/defuddle-rules-plan.md](docs/defuddle-rules-plan.md)、[docs/defuddle-rule-eval.md](docs/defuddle-rule-eval.md)。
