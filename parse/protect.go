package parse

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"html"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html/atom"
)

// protectedPre 保存一个被占位符替换的 <pre> 原始 HTML。
type protectedPre struct {
	token string
	raw   string
}

// protectPreBlocks 在任何清理之前提取 <pre>，用带长中性文本的占位符替换。
// 占位符文本必须足够长，避免 readability 的 contentLength < 25 规则删掉父节点；
// 同时清掉占位符 div 祖先的 class/id，避免 readability 的 class 权重误删。
func protectPreBlocks(htmlContent string) (string, []protectedPre, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlContent))
	if err != nil {
		return htmlContent, nil, err
	}

	var blocks []protectedPre
	doc.Find("pre").Each(func(i int, s *goquery.Selection) {
		raw, err := goquery.OuterHtml(s)
		if err != nil {
			return
		}
		token := newPreToken(i)
		blocks = append(blocks, protectedPre{token: token, raw: raw})
		// 句末句点让 readability 把占位符当作普通段落纳入正文。
		s.ReplaceWithHtml(`<p data-wf-pre="` + token + `">` + token + `.</p>`)
	})
	if len(blocks) == 0 {
		return htmlContent, nil, nil
	}

	doc.Find("p[data-wf-pre]").Each(func(_ int, s *goquery.Selection) {
		s.Parents().Each(func(_ int, parent *goquery.Selection) {
			switch goquery.NodeName(parent) {
			case "html", "body":
				return
			case "div", "section", "ul", "ol":
				parent.RemoveAttr("class")
				parent.RemoveAttr("id")
			}
		})
	})

	collapseCodeWrappers(doc)

	out, err := doc.Html()
	if err != nil {
		return htmlContent, nil, err
	}
	return out, blocks, nil
}

// collapseCodeWrappers 把只包住一个代码块的工具栏式容器压成占位段落。
// readability 只把正文候选的 <p> 兄弟节点或高分 <div> 纳入结果；代码容器
// 通常只有语言标签和复制按钮，分数很低，会连同占位符一起被丢掉。
func collapseCodeWrappers(doc *goquery.Document) {
	doc.Find("p[data-wf-pre]").Each(func(_ int, marker *goquery.Selection) {
		token, _ := marker.Attr("data-wf-pre")
		if token == "" {
			return
		}
		markerText := strings.TrimSpace(marker.Text())
		target := marker
		for {
			parent := target.Parent()
			if parent.Length() == 0 {
				break
			}
			switch goquery.NodeName(parent) {
			case "div", "section", "figure":
			default:
				parent = nil
			}
			if parent == nil {
				break
			}
			if parent.Find("p[data-wf-pre]").Length() != 1 {
				break
			}
			if parent.Find("p").Length() != 1 {
				break
			}
			if parent.Find("img, h1, h2, h3, h4, h5, h6, table, ul, ol, blockquote, figcaption, pre").Length() > 0 {
				break
			}
			extra := strings.TrimSpace(parent.Text())
			extra = strings.ReplaceAll(extra, markerText, "")
			if utf8.RuneCountInString(strings.TrimSpace(extra)) > 80 {
				break
			}
			target = parent
		}
		if target.Get(0) == marker.Get(0) {
			return
		}
		target.ReplaceWithHtml(`<p data-wf-pre="` + token + `">` + token + `.</p>`)
	})
}

// restorePreBlocks 把占位符回填成原始 <pre>；返回回填后的 HTML 和丢失数量。
func restorePreBlocks(contentHTML string, blocks []protectedPre) (string, int) {
	lost := 0
	for _, b := range blocks {
		var ok bool
		contentHTML, ok = replacePreMarker(contentHTML, b)
		if !ok {
			lost++
		}
	}
	return contentHTML, lost
}

// replacePreMarker 兼容 readability 保留/剥离占位符属性的两种情况：
// 优先整段替换占位段落，保留属性但丢了句点时退回文本匹配，最后只替换 token。
func replacePreMarker(contentHTML string, b protectedPre) (string, bool) {
	for _, marker := range []string{
		`<p data-wf-pre="` + b.token + `">` + b.token + `.</p>`,
		`<p data-wf-pre="` + b.token + `">` + b.token + `</p>`,
	} {
		if strings.Contains(contentHTML, marker) {
			return strings.ReplaceAll(contentHTML, marker, b.raw), true
		}
	}

	idx := strings.Index(contentHTML, b.token)
	if idx < 0 {
		return contentHTML, false
	}
	// readability 可能只保留段落文本、清掉自定义属性；连同外层 <p> 一起回填。
	if start := strings.LastIndex(contentHTML[:idx], "<p"); start >= 0 &&
		!strings.Contains(contentHTML[start:idx], "</p>") {
		if next := contentHTML[start+2]; next == '>' || next == ' ' || next == '\t' || next == '\n' || next == '\r' {
			if endRel := strings.Index(contentHTML[idx:], "</p>"); endRel >= 0 {
				end := idx + endRel + len("</p>")
				return contentHTML[:start] + b.raw + contentHTML[end:], true
			}
		}
	}
	return strings.ReplaceAll(contentHTML, b.token, b.raw), true
}

func newPreToken(i int) string {
	var buf [6]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("WF_PRE_%03d_%s", i, strings.Repeat("X", 32))
	}
	token := fmt.Sprintf("WF_PRE_%03d_%s", i, strings.ToUpper(hex.EncodeToString(buf[:])))
	if len(token) < 40 {
		token += strings.Repeat("X", 40-len(token))
	}
	return token
}

// promoteTableHeaders 对没有 <th> 的表格做保守的表头提升：
// 首行两行列数一致、无 colspan/rowspan，且首行所有单元格有背景色或加粗。
func promoteTableHeaders(contentHTML string) (string, int) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(contentHTML))
	if err != nil {
		return contentHTML, 0
	}

	promoted := 0
	doc.Find("table").Each(func(_ int, table *goquery.Selection) {
		if table.ParentsFiltered("pre").Length() > 0 {
			return
		}
		if table.Find("th").Length() > 0 {
			return
		}
		rows := table.Find("tr")
		if rows.Length() < 2 {
			return
		}
		first := rows.Eq(0).ChildrenFiltered("td")
		second := rows.Eq(1).ChildrenFiltered("td")
		if first.Length() == 0 || first.Length() != second.Length() {
			return
		}
		if hasSpan(first) || hasSpan(second) {
			return
		}
		if !looksLikeHeaderRow(first) {
			return
		}
		first.Each(func(_ int, cell *goquery.Selection) {
			if len(cell.Nodes) == 0 || cell.Nodes[0].Data != "td" {
				return
			}
			cell.Nodes[0].Data = "th"
			cell.Nodes[0].DataAtom = atom.Th
		})
		promoted++
	})
	if promoted == 0 {
		return contentHTML, 0
	}
	out, err := doc.Find("body").Html()
	if err != nil {
		return contentHTML, 0
	}
	return out, promoted
}

func hasSpan(cells *goquery.Selection) bool {
	span := false
	cells.Each(func(_ int, cell *goquery.Selection) {
		if v, ok := cell.Attr("colspan"); ok && v != "" && v != "1" {
			span = true
		}
		if v, ok := cell.Attr("rowspan"); ok && v != "" && v != "1" {
			span = true
		}
	})
	return span
}

func looksLikeHeaderRow(cells *goquery.Selection) bool {
	allBackground := true
	allBold := true
	cells.Each(func(_ int, cell *goquery.Selection) {
		style, _ := cell.Attr("style")
		if !strings.Contains(strings.ToLower(style), "background") {
			allBackground = false
		}
		if cell.Find("b, strong").Length() == 0 {
			allBold = false
		}
	})
	return allBackground || allBold
}

// injectTitleH1 在正文没有同名标题时补一个 H1，供落盘/分段读取保留标题。
func injectTitleH1(contentHTML, title string) (string, bool) {
	title = strings.TrimSpace(title)
	if title == "" {
		return contentHTML, false
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(contentHTML))
	if err == nil {
		hasTitle := false
		doc.Find("h1, h2").EachWithBreak(func(_ int, heading *goquery.Selection) bool {
			if heading.ParentsFiltered("pre").Length() > 0 {
				return true
			}
			if strings.TrimSpace(heading.Text()) == title {
				hasTitle = true
			}
			return false
		})
		if hasTitle {
			return contentHTML, false
		}
	}
	return "<h1>" + html.EscapeString(title) + "</h1>" + contentHTML, true
}

// extractArticleMeta 从原始 HTML 的 meta/time 标签补充作者与发布时间。
func extractArticleMeta(htmlContent string) (string, *time.Time) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlContent))
	if err != nil {
		return "", nil
	}

	byline := firstAttr(doc, "meta[name='author']", "content")
	if byline == "" {
		byline = firstAttr(doc, "meta[property='article:author']", "content")
	}
	if byline == "" {
		byline = strings.TrimSpace(doc.Find("[rel='author']").First().Text())
	}

	var published *time.Time
	for _, sel := range []string{
		"meta[property='article:published_time']",
		"meta[name='pubdate']",
		"meta[name='date']",
		"meta[itemprop='datePublished']",
		"time[datetime]",
	} {
		value := firstAttr(doc, sel, "content")
		if value == "" && strings.HasPrefix(sel, "time") {
			value = firstAttr(doc, sel, "datetime")
		}
		if value == "" {
			value = strings.TrimSpace(doc.Find(sel).First().Text())
		}
		if t, ok := parseArticleTime(value); ok {
			published = &t
			break
		}
	}
	return strings.TrimSpace(byline), published
}

func firstAttr(doc *goquery.Document, selector, attr string) string {
	value, ok := doc.Find(selector).First().Attr(attr)
	if !ok {
		return ""
	}
	return strings.TrimSpace(value)
}

func parseArticleTime(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{
		time.RFC3339,
		"2006-01-02T15:04:05Z0700",
		"2006-01-02 15:04:05",
		"2006-01-02",
		"2006/01/02",
	} {
		if t, err := time.Parse(layout, value); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
