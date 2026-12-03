package parse

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	md "github.com/JohannesKaufmann/html-to-markdown"
	"github.com/JohannesKaufmann/html-to-markdown/plugin"
	"github.com/PuerkitoBio/goquery"
	readability "github.com/go-shiori/go-readability"
)

// noiseTags 需要移除的噪声标签
var noiseTags = []string{
	"script", "style", "noscript", "template",
	"header", "footer", "nav", "aside",
	"form", "input", "button", "textarea", "select",
	"svg", "iframe", "embed", "object",
	"applet", "dialog", "menu",
}

// heuristicSelectors 启发式正文选择器（按优先级）
var heuristicSelectors = []string{
	"main",
	"article",
	"[role='main']",
	".post-content",
	".article-content",
	".entry-content",
	".post-body",
	"[class*='content']",
	"[class*='article']",
	"[id*='content']",
	"[id*='article']",
	"body",
}

// HTMLResult HTML 处理结果
type HTMLResult struct {
	Title    string
	Markdown string

	Byline        string
	PublishedTime *time.Time

	PreBlocksInput       int
	PreBlocksRestored    int
	PreBlocksLost        int
	TableHeadersPromoted int
	TitleInjected        bool
}

// ProcessHTML 完整的 HTML → Markdown 管线
// 管线：代码块保护 → 预清理 → 结构保护 → readability 提取 → 回填/后处理 → html→md
func ProcessHTML(ctx context.Context, htmlContent string, baseURL string) (*HTMLResult, error) {
	return processHTML(ctx, htmlContent, baseURL, nil)
}

func processHTML(ctx context.Context, htmlContent string, baseURL string, diag *DiagnosticInfo) (*HTMLResult, error) {
	// 0. 代码块必须在任何清理之前提取：preCleanHTML 或 readability 都可能
	// 删除 <pre> 的祖先容器，内容一旦丢失就无法在 Markdown 阶段恢复。
	protectedHTML, blocks, perr := protectPreBlocks(htmlContent)
	if perr != nil {
		protectedHTML = htmlContent
		blocks = nil
	}

	// 1. goquery 预清理：移除噪声标签（不动正文内的结构）
	cleaned := preCleanHTML(protectedHTML)
	if diag != nil {
		diag.StagePreCleanLen = len(cleaned)
	}

	// 1.1 结构保留：readability 会按 class 名删除标题、按链接密度删除
	// 只包一个链接的 div；在提取前修正这两类 guaranteed-loss 模式。
	cleaned = retainStructure(cleaned)

	// 2. 结构保护：在 readability 提取前，确保关键结构标签不被误删
	anchored := anchorStructure(cleaned)
	if diag != nil {
		diag.StageAnchoredLen = len(anchored)
	}

	// 3. go-readability 正文提取
	var contentHTML string
	var title, byline string
	var published *time.Time

	parsedURL, err := url.Parse(baseURL)
	if err == nil && parsedURL.Host != "" {
		article, rerr := readability.FromReader(strings.NewReader(anchored), parsedURL)
		if rerr == nil && len(strings.TrimSpace(article.TextContent)) >= 200 {
			contentHTML = article.Content
			title = article.Title
			byline = article.Byline
			published = article.PublishedTime
			if diag != nil {
				diag.ReadabilityOK = true
				diag.ReadabilityTitle = title
				diag.StageExtractSrc = "readability"
			}
		}
	}

	// 4. CSS 启发式 fallback（readability 失败或内容太短）
	if contentHTML == "" {
		contentHTML = heuristicExtract(cleaned)
		if diag != nil {
			diag.StageExtractSrc = "heuristic"
		}
	}
	if title == "" {
		title = extractTitle(htmlContent)
	}
	title = refineTitle(htmlContent, title)
	if byline == "" || published == nil {
		fbByline, fbPublished := extractArticleMeta(htmlContent)
		if byline == "" {
			byline = fbByline
		}
		if published == nil {
			published = fbPublished
		}
	}

	// 5. 回填代码块；丢失的只计数，不静默当成成功。
	contentHTML, lost := restorePreBlocks(contentHTML, blocks)
	restored := len(blocks) - lost

	// 6. 标题补 H1（readability 常把正文 H1 丢掉或改成 H2）
	contentHTML, titleInjected := injectTitleH1(contentHTML, title)

	// 7. 无 <th> 的表格按保守规则提升表头
	contentHTML, promoted := promoteTableHeaders(contentHTML)

	// 8. 后处理：链接绝对化
	contentHTML = absolutizeLinks(contentHTML, baseURL)
	if diag != nil {
		diag.StageExtractLen = len(contentHTML)
	}

	// 9. HTML → Markdown
	converter := md.NewConverter("", true, &md.Options{EscapeMode: "disabled"})
	converter.Use(plugin.GitHubFlavored())
	registerCustomRules(converter)

	markdown, merr := converter.ConvertString(contentHTML)
	if merr != nil {
		markdown = extractPlainText(contentHTML)
	}
	if diag != nil {
		diag.StageConvertLen = len(markdown)
	}

	markdown = cleanMarkdown(markdown)

	if diag != nil {
		diag.StageFinalLen = len(markdown)
		diag.ContentLength = len(contentHTML)
		diag.PreBlocksInput = len(blocks)
		diag.PreBlocksRestored = restored
		diag.PreBlocksLost = lost
		diag.TableHeadersPromoted = promoted
		diag.TitleInjected = titleInjected
		doc, _ := goquery.NewDocumentFromReader(strings.NewReader(anchored))
		for _, tag := range []string{"h1", "h2", "h3", "h4", "h5", "h6", "table", "ul", "ol", "blockquote"} {
			diag.StructureTags[tag] = doc.Find(tag).Length()
		}
		diag.StructureTags["pre"] = len(blocks)
	}

	return &HTMLResult{
		Title:                title,
		Markdown:             markdown,
		Byline:               byline,
		PublishedTime:        published,
		PreBlocksInput:       len(blocks),
		PreBlocksRestored:    restored,
		PreBlocksLost:        lost,
		TableHeadersPromoted: promoted,
		TitleInjected:        titleInjected,
	}, nil
}

// retainStructure 修正 readability 的两条可预期误删规则：
//  1. 标题 class 命中 unlikely-candidate 正则（如 longform-header-two 含
//     header）会被整块删除。标题的 class 只影响样式，提取前直接去掉。
//  2. 只包一个链接的 div 链接密度为 1，会被 cleanConditionally 整块删除。
//     将这类 div 改成 p，保留链接文字；p 不参与该规则。
//
// 两项都只作用于结构语义，不影响正文容器判定。
func retainStructure(htmlContent string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlContent))
	if err != nil {
		return htmlContent
	}

	doc.Find("h1, h2, h3, h4, h5, h6").RemoveAttr("class")

	doc.Find("div").Each(func(_ int, s *goquery.Selection) {
		if !isLoneLinkBlock(s) {
			return
		}
		s.RemoveAttr("class")
		s.Nodes[0].Data = "p"
	})

	out, _ := doc.Html()
	return out
}

// isLoneLinkBlock reports whether s is a div whose only element child is a
// text link and whose own text is exactly that link's text. Nested blocks,
// mixed text and multi-link containers are left untouched.
func isLoneLinkBlock(s *goquery.Selection) bool {
	if len(s.Nodes) == 0 || s.ParentsFiltered("p").Length() > 0 {
		return false
	}
	children := s.Children()
	if children.Length() != 1 {
		return false
	}
	link := children.First()
	if goquery.NodeName(link) != "a" {
		return false
	}
	href, _ := link.Attr("href")
	text := strings.TrimSpace(link.Text())
	return href != "" && text != "" && strings.TrimSpace(s.Text()) == text
}

// anchorStructure 在 readability 提取前保护关键结构信息
// readability 可能会移除它认为不重要的标签（如 article 内的 header、table 等）
// 这里通过给关键结构标签添加 data-wf-anchor 属性来标记它们
func anchorStructure(htmlContent string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlContent))
	if err != nil {
		return htmlContent
	}

	// 保护 article 内的结构标签：标题、列表、表格、代码块、引用
	structureSelectors := []string{
		"h1", "h2", "h3", "h4", "h5", "h6",
		"ul", "ol", "li",
		"table", "thead", "tbody", "tr", "th", "td",
		"pre", "code", "blockquote",
		"figure", "figcaption",
		"dl", "dt", "dd",
	}
	for _, sel := range structureSelectors {
		doc.Find(sel).Each(func(_ int, s *goquery.Selection) {
			s.SetAttr("data-wf-struct", "true")
		})
	}

	html, _ := doc.Html()
	return html
}

// registerCustomRules 注册 html-to-markdown 自定义转换规则
func registerCustomRules(converter *md.Converter) {
}

// preCleanHTML 预清理：移除噪声标签和隐藏元素
func preCleanHTML(htmlContent string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlContent))
	if err != nil {
		return htmlContent
	}

	for _, tag := range noiseTags {
		doc.Find(tag).Each(func(_ int, s *goquery.Selection) {
			if !containsProtectedPre(s) {
				s.Remove()
			}
		})
	}

	// 移除隐藏元素（含代码块的容器保留，交给后续回填/计数）
	doc.Find("[style]").Each(func(_ int, s *goquery.Selection) {
		if containsProtectedPre(s) {
			return
		}
		style, _ := s.Attr("style")
		lower := strings.ToLower(style)
		if strings.Contains(lower, "display:none") || strings.Contains(lower, "display: none") ||
			strings.Contains(lower, "visibility:hidden") || strings.Contains(lower, "visibility: hidden") {
			s.Remove()
		}
	})

	// 移除广告相关的 class。class 按 token 匹配，避免 has-sidebar、
	// sidebar-visible、grid-cols-sidebar-content 这类布局名被当成侧栏整块删除。
	doc.Find("[class]").Each(func(_ int, s *goquery.Selection) {
		switch goquery.NodeName(s) {
		case "html", "body":
			return
		}
		if containsProtectedPre(s) {
			return
		}
		cls, _ := s.Attr("class")
		if hasNoiseClass(cls) {
			s.Remove()
		}
	})

	out, _ := doc.Html()
	return out
}

func containsProtectedPre(s *goquery.Selection) bool {
	return s.Find("[data-wf-pre]").Length() > 0
}

// hasNoiseClass 只匹配独立的 class token，避免子串误伤布局容器。
func hasNoiseClass(classAttr string) bool {
	for _, token := range strings.Fields(strings.ToLower(classAttr)) {
		switch token {
		case "sidebar", "widget", "banner", "ad", "advert", "sponsor", "promo":
			return true
		}
		if strings.HasPrefix(token, "ad-") || strings.HasSuffix(token, "-ad") ||
			strings.HasPrefix(token, "advert") || strings.HasPrefix(token, "sponsor") ||
			strings.HasPrefix(token, "promo") {
			return true
		}
	}
	return false
}

// heuristicExtract CSS 启发式正文提取
func heuristicExtract(htmlContent string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlContent))
	if err != nil {
		return htmlContent
	}

	for _, sel := range heuristicSelectors {
		node := doc.Find(sel)
		if node.Length() > 0 {
			html, _ := node.First().Html()
			if len(strings.TrimSpace(html)) > 200 {
				return html
			}
		}
	}

	html, _ := doc.Find("body").Html()
	if html == "" {
		return htmlContent
	}
	return html
}

// extractTitle 提取标题：og:title > <title> > <h1>
func extractTitle(htmlContent string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlContent))
	if err != nil {
		return ""
	}

	if og, exists := doc.Find("meta[property='og:title']").Attr("content"); exists && strings.TrimSpace(og) != "" {
		return strings.TrimSpace(og)
	}

	if title := strings.TrimSpace(doc.Find("title").Text()); title != "" {
		return title
	}

	if h1 := strings.TrimSpace(doc.Find("h1").First().Text()); h1 != "" {
		return h1
	}

	return ""
}

// refineTitle 用正文 H1 修正站点标题：去掉标题里的站点后缀/摘要，并在
// og:title 误填站点名时改用文章标题。
func refineTitle(htmlContent, title string) string {
	title = normalizeTitleText(title)
	if title == "" {
		return title
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlContent))
	if err != nil {
		return title
	}

	siteName := normalizeTitleText(firstAttr(doc, "meta[property='og:site_name']", "content"))
	docTitle := stripSiteNameSuffix(normalizeTitleText(doc.Find("title").First().Text()), siteName)
	description := normalizeTitleText(firstAttr(doc, "meta[name='description']", "content"))
	title = stripSiteNameSuffix(title, siteName)

	var headings []string
	doc.Find("h1").Each(func(_ int, s *goquery.Selection) {
		if h := normalizeTitleText(s.Text()); h != "" && utf8.RuneCountInString(h) <= 200 {
			headings = append(headings, h)
		}
	})

	if stripped := stripTitleSuffix(title, headings, description); stripped != title {
		return stripped
	}

	// og:title 常见两种误用：填成站点名，或填成站点名所在的 logo H1。
	siteTitle := siteName != "" && title == siteName
	if !siteTitle {
		for _, h := range headings {
			if h != title && strings.Contains(h, title) {
				siteTitle = true
				break
			}
		}
	}
	if !siteTitle {
		return title
	}

	if docTitle != "" && docTitle != title {
		if stripped := stripTitleSuffix(docTitle, headings, description); stripped != docTitle {
			return stripped
		}
	}
	for i := len(headings) - 1; i >= 0; i-- {
		h := headings[i]
		if h != title && !strings.Contains(h, title) {
			return h
		}
	}
	if docTitle != "" && docTitle != title {
		return docTitle
	}
	return title
}

func stripTitleSuffix(title string, headings []string, description string) string {
	for _, h := range headings {
		if h == "" || utf8.RuneCountInString(h) < 4 || !strings.HasPrefix(title, h) {
			continue
		}
		rest := strings.TrimSpace(title[len(h):])
		if rest == "" || startsWithTitleSeparator(rest) || startsWithDescription(rest, description) {
			return h
		}
	}
	return title
}

func stripSiteNameSuffix(title, siteName string) string {
	if siteName == "" || title == siteName {
		return title
	}
	for _, sep := range []string{" | ", " - ", " – ", " — ", " · ", " :: ", " » "} {
		suffix := sep + siteName
		if strings.HasSuffix(title, suffix) {
			return strings.TrimSpace(strings.TrimSuffix(title, suffix))
		}
	}
	return title
}

func startsWithTitleSeparator(s string) bool {
	for _, sep := range []string{"|", "-", "–", "—", "·", "_", "::", "»", "«"} {
		if strings.HasPrefix(s, sep) {
			return true
		}
	}
	return false
}

func startsWithDescription(rest, description string) bool {
	if description == "" {
		return false
	}
	r := []rune(rest)
	d := []rune(description)
	n := 12
	if len(d) < n {
		n = len(d)
	}
	if n < 6 || len(r) < n {
		return false
	}
	return string(r[:n]) == string(d[:n])
}

func normalizeTitleText(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// absolutizeLinks 将相对链接转为绝对 URL
func absolutizeLinks(htmlContent string, baseURL string) string {
	if baseURL == "" {
		return htmlContent
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlContent))
	if err != nil {
		return htmlContent
	}

	base, berr := url.Parse(baseURL)
	if berr != nil {
		return htmlContent
	}

	doc.Find("a[href]").Each(func(_ int, s *goquery.Selection) {
		if s.ParentsFiltered("pre").Length() > 0 {
			return
		}
		href, _ := s.Attr("href")
		if href == "" || strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") ||
			strings.HasPrefix(href, "#") || strings.HasPrefix(href, "mailto:") {
			return
		}
		ref, rerr := url.Parse(href)
		if rerr != nil {
			return
		}
		abs := base.ResolveReference(ref)
		s.SetAttr("href", abs.String())
	})

	html, _ := doc.Html()
	return html
}

// extractPlainText 从 HTML 提取纯文本（fallback）
func extractPlainText(htmlContent string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlContent))
	if err != nil {
		return htmlContent
	}
	return strings.TrimSpace(doc.Text())
}

// cleanMarkdown 清理 Markdown 输出
func cleanMarkdown(input string) string {
	re := regexp.MustCompile(`\n{3,}`)
	input = re.ReplaceAllString(input, "\n\n")
	return strings.TrimSpace(input)
}

// DiagnosticInfo 诊断信息（用于测试和调试）
type DiagnosticInfo struct {
	ReadabilityOK    bool
	ReadabilityTitle string
	ContentLength    int
	StructureTags    map[string]int // 标签名 → 数量

	// 各阶段快照
	StagePreCleanLen int    // 预清理后 HTML 长度
	StageAnchoredLen int    // 结构锚定后 HTML 长度
	StageExtractSrc  string // 提取来源: "readability" | "heuristic"
	StageExtractLen  int    // 提取后内容 HTML 长度
	StageConvertLen  int    // markdown 转换后长度
	StageFinalLen    int    // 最终 markdown 长度

	PreBlocksInput       int // 保护前 <pre> 数
	PreBlocksRestored    int // 回填成功数
	PreBlocksLost        int // 回填失败数
	TableHeadersPromoted int // 提升表头数
	TitleInjected        bool
}

// ProcessHTMLWithDiag 带诊断的 HTML 处理（用于测试）
func ProcessHTMLWithDiag(ctx context.Context, htmlContent string, baseURL string) (*HTMLResult, *DiagnosticInfo, error) {
	diag := &DiagnosticInfo{
		StructureTags: make(map[string]int),
	}
	result, err := processHTML(ctx, htmlContent, baseURL, diag)
	return result, diag, err
}
