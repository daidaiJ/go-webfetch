package webfetch

import "time"

// FetchResult 网页抓取结果
type FetchResult struct {
	URL         string        `json:"url"`
	FinalURL    string        `json:"final_url"`
	Title       string        `json:"title"`
	StatusCode  int           `json:"status_code"`
	ContentType string        `json:"content_type"`
	Method      string        `json:"method"` // "native-http" | "headless" | "direct"
	FetchedAt   time.Time     `json:"fetched_at"`
	Elapsed     time.Duration `json:"elapsed"`

	// 输出二选一
	Mode     string `json:"mode"` // "inline" | "saved_to_file"
	Markdown string `json:"markdown,omitempty"`
	FilePath string `json:"file_path,omitempty"`

	// saved_to_file 时的元数据
	TotalLines int    `json:"total_lines,omitempty"`
	TotalChars int    `json:"total_chars,omitempty"`
	Summary    string `json:"summary,omitempty"`
	AgentHint  string `json:"agent_hint,omitempty"`

	// PDF 内容（application/pdf）时携带
	PageCount int   `json:"page_count,omitempty"` // 文档总页数
	Pages     []int `json:"pages,omitempty"`      // 实际提取的页码

	// 网页正文元数据与抽取诊断
	Byline               string     `json:"byline,omitempty"`
	PublishedTime        *time.Time `json:"published_time,omitempty"`
	PreBlocksInput       int        `json:"pre_blocks_input,omitempty"`
	PreBlocksRestored    int        `json:"pre_blocks_restored,omitempty"`
	PreBlocksLost        int        `json:"pre_blocks_lost,omitempty"`
	TableHeadersPromoted int        `json:"table_headers_promoted,omitempty"`
	TitleInjected        bool       `json:"title_injected,omitempty"`

	Error     string `json:"error,omitempty"`
	ErrorType string `json:"error_type,omitempty"`
}

// PDFResult PDF 解析结果
type PDFResult struct {
	SourcePath string `json:"source_path"`
	Title      string `json:"title"`
	PageCount  int    `json:"page_count"`      // 文档总页数（不受 Pages/MaxPages 影响）
	Pages      []int  `json:"pages,omitempty"` // 实际提取的页码
	Method     string `json:"method"`          // "go-fitz"

	Mode     string `json:"mode"`
	Markdown string `json:"markdown,omitempty"`
	FilePath string `json:"file_path,omitempty"`

	TotalLines int    `json:"total_lines,omitempty"`
	TotalChars int    `json:"total_chars,omitempty"`
	Summary    string `json:"summary,omitempty"`
	AgentHint  string `json:"agent_hint,omitempty"`

	Error     string `json:"error,omitempty"`
	ErrorType string `json:"error_type,omitempty"`
}

// FetchOptions 抓取选项（FetchWithOpts 使用）
type FetchOptions struct {
	MaxInlineLines *int
	MaxInlineChars *int

	// Store 覆盖本次调用的输出写入器；nil 时沿用 Config.Store。
	Store StoreWriter

	// PDF 内容（application/pdf）解析选项，nil 字段用默认值
	// （MaxPages 200 + Heuristic）。PDFPages 非空时按指定页解析，
	// 优先于 PDFMaxPages。
	PDFPages    []int
	PDFMaxPages *int
}
