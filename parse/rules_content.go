// Content-pattern cleanup adapted from https://github.com/kepano/defuddle
// (v0.19.13, commit aabdc3156a69a45a14fce20b9e4d6c6f571dfb0d, MIT License).
// See src/removals/content-patterns.ts and src/content-boundary.ts.

package parse

import (
	"net/url"
	"regexp"
	"strings"
	"sync"
	"unicode"

	"github.com/PuerkitoBio/goquery"
	"github.com/andybalholm/cascadia"
	"golang.org/x/net/html"
)

type contentRuleSet struct {
	contentDate          *regexp.Regexp
	relativeTime         *regexp.Regexp
	readTime             *regexp.Regexp
	metadataLabel        *regexp.Regexp
	newsletter           *regexp.Regexp
	socialCounter        *regexp.Regexp
	authorContactLabel   *regexp.Regexp
	shareAuthorLabel     *regexp.Regexp
	relatedHeading       *regexp.Regexp
	metadataHeading      *regexp.Regexp
	ctaHeading           *regexp.Regexp
	relatedIntro         *regexp.Regexp
	email                *regexp.Regexp
	phone                *regexp.Regexp
	promoLinkPunct       *regexp.Regexp
	shallowPath          *regexp.Regexp
	listenWidget         *regexp.Regexp
	tocHeading           *regexp.Regexp
	camelCase            *regexp.Regexp
	boilerplate          []*regexp.Regexp
	metadataStripBase    []*regexp.Regexp
	readTimeStrip        []*regexp.Regexp
	bylineStrip          []*regexp.Regexp
	contentElements      cascadia.SelectorGroup
	contentElementsNoImg cascadia.SelectorGroup
	eyebrowExclude       cascadia.SelectorGroup
	hiddenClass          *regexp.Regexp
	indexFile            *regexp.Regexp
	bylineUppercase      *regexp.Regexp
}

var (
	contentRulesOnce sync.Once
	contentRulesInst *contentRuleSet
)

func getContentRules() *contentRuleSet {
	contentRulesOnce.Do(func() {
		r := &contentRuleSet{}
		r.contentDate = regexp.MustCompile(`(?i)(?:(?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)[a-z]*\s+\d{1,2}|\d{1,2}(?:st|nd|rd|th)?\s+(?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)[a-z]*|\d{4}[-/]\d{1,2}[-/]\d{1,2})`)
		r.relativeTime = regexp.MustCompile(`(?i)\b\d+\s+(?:second|minute|hour|day|week|month|year)s?\s+ago\b`)
		r.readTime = regexp.MustCompile(`(?i)\d+\s*min(?:ute)?s?\s*read\b|(?:read(?:ing)?\s+time)\s*:?\s*\d+\s*min(?:ute)?s?\b`)
		r.metadataLabel = regexp.MustCompile(`(?i)^(?:date|published|updated|posted|from|to|subject)\s*:`)
		r.newsletter = regexp.MustCompile(`(?i)\bsubscribe\b[\s\S]{0,40}\bnewsletter\b|\bnewsletter\b[\s\S]{0,40}\bsubscribe\b|\bsign[- ]up\b[\s\S]{0,80}\b(?:newsletter|email alert)|\b(?:don['’]?t (?:want to )?miss|never miss)\b[\s\S]{0,80}\b(?:latest|best|exclusive|reports?|updates?|source)`)
		r.socialCounter = regexp.MustCompile(`(?i)^\d+\s+(?:Likes?|Comments?|Shares?|Retweets?|Reposts?|Restacks?)$`)
		r.authorContactLabel = regexp.MustCompile(`(?i)^(?:written by|(?:author|contact|reporter|correspondent)s?)$`)
		r.shareAuthorLabel = regexp.MustCompile(`(?i)^(?:share|follow|authors?|written\s+by)$`)
		r.relatedHeading = regexp.MustCompile(`(?i)^(?:related (?:posts?|articles?|content|stories|reads?|reading)|you (?:might|may|could) (?:also )?(?:like|enjoy|be interested in)|read (?:next|more|also)|further reading|see also|more (?:from .*|from|articles?|posts?|like this)|more to (?:read|explore)|explore more|about (?:the )?author|latest (?:news|events?|posts?|articles?|stories)(?:\s*[&+]\s*(?:news|events?|posts?|articles?|stories))?)$`)
		r.metadataHeading = regexp.MustCompile(`(?i)^(?:about\s+)?(?:the\s+)?author(?:\s+bio(?:graphy)?)?$`)
		r.ctaHeading = regexp.MustCompile(`(?i)^(?:subscribe|sign up|follow us|share this|stay (?:updated|connected)|join (?:us|our)|search (?:the |our )?(?:site|blog|archives?|newsroom|website|catalog|store|shop|database))$`)
		r.relatedIntro = regexp.MustCompile(`(?i)^for more (?:on|about)\b`)
		r.email = regexp.MustCompile(`[\w.-]+@[\w.-]+\.\w+`)
		r.phone = regexp.MustCompile(`\(?\d{3}\)?[\s.‑–-]?\d{3}[\s.‑–-]?\d{4}`)
		r.promoLinkPunct = regexp.MustCompile(`[.!?]\s`)
		r.shallowPath = regexp.MustCompile(`^/[a-zA-Z0-9_-]+/?$`)
		r.listenWidget = regexp.MustCompile(`(?i)\blisten\s+to\s+(?:this\s+)?(?:article|story|post|episode|podcast)\b`)
		r.tocHeading = regexp.MustCompile(`(?i)^(?:table of )?contents$|^on this page$|^in this (?:article|guide|post)$`)
		r.camelCase = regexp.MustCompile(`([a-z])([A-Z])`)
		r.hiddenClass = regexp.MustCompile(`\b(?:isHidden(?:-[A-Za-z0-9_]+)?|is-hidden)\b`)
		r.indexFile = regexp.MustCompile(`(?i)^index\.(html?|php)$`)
		r.bylineUppercase = regexp.MustCompile(`^\p{Lu}`)

		r.boilerplate = []*regexp.Regexp{
			regexp.MustCompile(`(?i)^This (?:article|story|piece) (?:appeared|was published|originally appeared) in\b`),
			regexp.MustCompile(`(?i)^A version of this (?:article|story) (?:appeared|was published) in\b`),
			regexp.MustCompile(`(?i)^Originally (?:published|appeared) (?:in|on|at)\b`),
			regexp.MustCompile(`(?i)^Any re-?use permitted\b`),
			regexp.MustCompile(`(?i)^©\s*(?:Copyright\s+)?\d{4}`),
			regexp.MustCompile(`(?i)^Comments$`),
			regexp.MustCompile(`(?i)^Leave a (?:comment|reply)$`),
			regexp.MustCompile(`(?i)^Loading\.{3}$`),
			regexp.MustCompile(`(?i)^Affiliate links\b.*\b(?:earn|commission)`),
			regexp.MustCompile(`(?i)\bRead our Comment Policy\b`),
			regexp.MustCompile(`(?i)^Thank you for (?:being part of|joining) our community\b`),
		}
		r.metadataStripBase = []*regexp.Regexp{
			regexp.MustCompile(`(?i)\b(?:Jan(?:uary)?|Feb(?:ruary)?|Mar(?:ch)?|Apr(?:il)?|May|Jun(?:e)?|Jul(?:y)?|Aug(?:ust)?|Sep(?:t(?:ember)?)?|Oct(?:ober)?|Nov(?:ember)?|Dec(?:ember)?)\b`),
			regexp.MustCompile(`(?i)\b(?:Mon(?:day)?|Tue(?:s(?:day)?)?|Wed(?:nesday)?|Thu(?:rs(?:day)?)?|Fri(?:day)?|Sat(?:urday)?|Sun(?:day)?)\b`),
			regexp.MustCompile(`(?i)\b\d+(?:st|nd|rd|th)?\b`),
			regexp.MustCompile(`\d{4}[-/]\d{1,2}[-/]\d{1,2}`),
		}
		r.readTimeStrip = append(append([]*regexp.Regexp{}, r.metadataStripBase...),
			regexp.MustCompile(`(?i)\bmin(?:ute)?s?\b`),
			regexp.MustCompile(`(?i)\bread(?:ing)?\b`),
			regexp.MustCompile(`(?i)\btime\b`),
			regexp.MustCompile(`(?i)\bestimated\b`),
			regexp.MustCompile(`[/|·•—–\-,:.\s]+`),
		)
		r.bylineStrip = append(append([]*regexp.Regexp{}, r.metadataStripBase...),
			regexp.MustCompile(`(?i)\bby\b`),
			regexp.MustCompile(`[/|·•—–\-,]+`),
		)

		r.contentElements = mustParseGroup(`math, [data-mathml], .katex, .katex-mathml, .katex-display, .MathJax, .MathJax_Display, .MathJax_SVG, mjx-container, pre, code, table, img, picture, video, blockquote, figure`)
		r.contentElementsNoImg = mustParseGroup(`math, [data-mathml], .katex, .katex-mathml, .katex-display, .MathJax, .MathJax_Display, .MathJax_SVG, mjx-container, pre, code, table, video, blockquote, figure`)
		r.eyebrowExclude = mustParseGroup(`img, picture, video, iframe, figure, table, pre, code, time, [datetime], h1, h2, h3, h4, h5, h6, ul, ol, blockquote`)
		contentRulesInst = r
	})
	return contentRulesInst
}

func extractDescription(htmlContent string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlContent))
	if err != nil {
		return ""
	}
	return firstAttr(doc, "meta[name='description']", "content")
}

// cleanExtractedContent runs defuddle's content-pattern removals and heading
// permalink cleanup on the extracted body HTML.
func cleanExtractedContent(contentHTML, title, description, pageURL string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(contentHTML))
	if err != nil {
		return contentHTML
	}
	if len(doc.Nodes) == 0 {
		return contentHTML
	}
	body := doc.Find("body")
	if body.Length() == 0 || len(body.Nodes) == 0 {
		return contentHTML
	}
	root := body.Nodes[0]
	rules := getContentRules()

	removeEyebrowLabel(root, rules)
	removeByContentPattern(root, pageURL, title, description, rules)
	removePermalinkAnchors(root)
	flattenHeadings(root)
	removeTrailingHeadings(root)

	out, err := body.Html()
	if err != nil {
		return contentHTML
	}
	return out
}

// removeTrailingHeadings drops headings at the very end of the content that
// have no content after them (adapted from standardize.ts).
func removeTrailingHeadings(root *html.Node) {
	var headings []*html.Node
	for _, el := range allElements(root) {
		if len(el.Data) == 2 && el.Data[0] == 'h' && el.Data[1] >= '1' && el.Data[1] <= '6' {
			headings = append(headings, el)
		}
	}
	for i := len(headings) - 1; i >= 0; i-- {
		h := headings[i]
		if h.Parent == nil {
			continue
		}
		if !hasContentAfter(h, root) {
			removeNode(h)
		} else {
			break
		}
	}
}

func hasContentAfter(el, root *html.Node) bool {
	nextContent := ""
	for s := el.NextSibling; s != nil; s = s.NextSibling {
		if s.Type == html.TextNode {
			nextContent += s.Data
		} else if s.Type == html.ElementNode {
			nextContent += nodeText(s)
		}
	}
	if strings.TrimSpace(nextContent) != "" {
		return true
	}
	if el.Parent != nil && el.Parent != root {
		return hasContentAfter(el.Parent, root)
	}
	return false
}

func removePermalinkAnchors(root *html.Node) {
	rules := getDefuddleRules()
	links := cascadia.QueryAll(root, rules.exactHeadingAnchors)
	for _, a := range links {
		if a.Parent == nil {
			continue
		}
		if isPermalinkAnchor(a) {
			removeNode(a)
		}
	}
}

func isPermalinkAnchor(a *html.Node) bool {
	if a.Data != "a" {
		return false
	}
	// Footnote references are not permalinks.
	if sup := closestTag(a, "sup"); sup != nil && strings.HasPrefix(attrValue(sup, "id"), "fnref:") {
		if strings.HasPrefix(attrValue(a, "href"), "#fn:") {
			return false
		}
	}
	href := attrValue(a, "href")
	if strings.HasPrefix(href, "#") {
		return true
	}
	if strings.Contains(strings.ToLower(attrValue(a, "title")), "permalink") {
		return true
	}
	cls := strings.ToLower(attrValue(a, "class"))
	if strings.Contains(cls, "permalink") || strings.Contains(cls, "heading-anchor") || strings.Contains(cls, "anchor-link") {
		return true
	}
	switch strings.TrimSpace(nodeText(a)) {
	case "#", "¶", "§", "🔗", "\uFEFF":
		return true
	}
	return false
}

func isHeadingNavElement(n *html.Node) bool {
	tag := n.Data
	if tag == "button" {
		return true
	}
	if tag == "a" && isPermalinkAnchor(n) {
		return true
	}
	cls := attrValue(n, "class")
	if hasClassToken(cls, "anchor") || hasClassToken(cls, "permalink-widget") {
		return true
	}
	if tag == "span" || tag == "div" {
		for _, a := range cascadia.QueryAll(n, mustParseGroupCached("a")) {
			if isPermalinkAnchor(a) {
				return true
			}
		}
	}
	return false
}

func flattenHeadings(root *html.Node) {
	for _, h := range allElements(root) {
		if h.Type != html.ElementNode || len(h.Data) != 2 || h.Data[0] != 'h' || h.Data[1] < '1' || h.Data[1] > '6' {
			continue
		}
		flattenHeading(h)
	}
}

func flattenHeading(h *html.Node) {
	var navEls []*html.Node
	for _, el := range allElements(h) {
		if isHeadingNavElement(el) {
			navEls = append(navEls, el)
		}
	}
	fallbackText := ""
	if len(navEls) > 0 {
		fallbackText = strings.TrimSpace(visibleTextWithoutPermalinks(navEls[0]))
	}
	for _, el := range navEls {
		if el.Parent != nil && isDescendantOf(el, h) {
			removeNode(el)
		}
	}
	if strings.TrimSpace(nodeText(h)) == "" && fallbackText != "" {
		appendTextNode(h, fallbackText)
	}
	flattenNodeChildren(h)
	trimHeadingEdges(h)
}

func flattenNodeChildren(parent *html.Node) {
	out := make([]*html.Node, 0, 8)
	for c := parent.FirstChild; c != nil; {
		next := c.NextSibling
		parent.RemoveChild(c)
		if c.Type == html.TextNode {
			out = append(out, c)
		} else if c.Type == html.ElementNode {
			if c.Data == "math" || (c.Data == "sup" && strings.HasPrefix(attrValue(c, "id"), "fnref:")) {
				out = append(out, c)
			} else {
				flattenInto(c, &out)
			}
		}
		c = next
	}
	for _, c := range out {
		parent.AppendChild(c)
	}
}

func flattenInto(el *html.Node, out *[]*html.Node) {
	for c := el.FirstChild; c != nil; {
		next := c.NextSibling
		el.RemoveChild(c)
		if c.Type == html.TextNode {
			*out = append(*out, c)
		} else if c.Type == html.ElementNode {
			if c.Data == "math" || (c.Data == "sup" && strings.HasPrefix(attrValue(c, "id"), "fnref:")) {
				*out = append(*out, c)
			} else {
				flattenInto(c, out)
			}
		}
		c = next
	}
}

func trimHeadingEdges(h *html.Node) {
	if h.FirstChild != nil && h.FirstChild.Type == html.TextNode {
		h.FirstChild.Data = strings.TrimLeftFunc(h.FirstChild.Data, unicode.IsSpace)
	}
	if h.LastChild != nil && h.LastChild.Type == html.TextNode {
		h.LastChild.Data = strings.TrimRightFunc(h.LastChild.Data, unicode.IsSpace)
	}
}

func visibleTextWithoutPermalinks(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.TextNode {
				b.WriteString(c.Data)
			} else if c.Type == html.ElementNode {
				if c.Data == "a" && isPermalinkAnchor(c) {
					continue
				}
				walk(c)
			}
		}
	}
	walk(n)
	return b.String()
}

func appendTextNode(parent *html.Node, text string) {
	if text == "" {
		return
	}
	parent.AppendChild(&html.Node{Type: html.TextNode, Data: text})
}

func isDescendantOf(n, ancestor *html.Node) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if p == ancestor {
			return true
		}
	}
	return false
}

var (
	cachedSelectorGroups = map[string]cascadia.SelectorGroup{}
	cachedSelectorMu     sync.Mutex
)

func mustParseGroupCached(sel string) cascadia.SelectorGroup {
	cachedSelectorMu.Lock()
	defer cachedSelectorMu.Unlock()
	if g, ok := cachedSelectorGroups[sel]; ok {
		return g
	}
	g := mustParseGroup(sel)
	cachedSelectorGroups[sel] = g
	return g
}

// ---- content-pattern helpers ----

type contentContext struct {
	root            *html.Node
	rules           *contentRuleSet
	pageURL         string
	parsedURL       *url.URL
	pageHost        string
	urlPath         string
	title           string
	description     string
	contentStart    *html.Node
	order           map[*html.Node]int
	textStart       map[*html.Node]int
	textEnd         map[*html.Node]int
	textLen         int
	imgCount        map[*html.Node]int
	descBlockCount  map[*html.Node]int
	normalizedTitle string
	normalizedDesc  string
}

func (c *contentContext) textLenOf(n *html.Node) int {
	if c.textStart == nil || c.textEnd == nil {
		return len(nodeText(n))
	}
	return c.textEnd[n] - c.textStart[n]
}

func (c *contentContext) isPreContent(n *html.Node) bool {
	if c.contentStart == nil {
		return false
	}
	idx, ok := c.order[n]
	if !ok {
		return false
	}
	startIdx, ok := c.order[c.contentStart]
	if !ok {
		return false
	}
	return idx < startIdx
}

func removeByContentPattern(root *html.Node, pageURL, title, description string, rules *contentRuleSet) {
	ctx := &contentContext{
		root:            root,
		rules:           rules,
		pageURL:         pageURL,
		title:           title,
		description:     description,
		normalizedTitle: normalizeText(title),
		normalizedDesc:  normalizeText(description),
	}
	ctx.order, ctx.textStart, ctx.textEnd, ctx.textLen, ctx.imgCount, ctx.descBlockCount = indexContentTree(root)
	if pageURL != "" {
		if parsed, err := url.Parse(pageURL); err == nil {
			ctx.parsedURL = parsed
			ctx.pageHost = strings.TrimPrefix(parsed.Hostname(), "www.")
			ctx.urlPath = parsed.Path
		}
	}
	ctx.contentStart = findContentStart(ctx)

	// Breadcrumb navigation list at the top of content.
	if firstList := firstDescendantTag(root, "ul", "ol"); firstList != nil && isBreadcrumbList(firstList, rules) {
		target := firstList
		for target.Parent != nil && target.Parent != root && len(elementChildren(target.Parent)) == 1 {
			target = target.Parent
		}
		removeNode(target)
	}

	// Promotional block links appearing before the first h1.
	firstH1 := firstDescendantTag(root, "h1")
	if firstH1 != nil {
		firstH1Idx := ctx.order[firstH1]
		for _, link := range cascadia.QueryAll(root, mustParseGroupCached("a[href]")) {
			if link.Parent == nil {
				continue
			}
			linkIdx, ok := ctx.order[link]
			if !ok || linkIdx >= firstH1Idx {
				continue
			}
			if !hasDescendantTag(link, "div") {
				continue
			}
			if hasDescendantTag(link, "img") || hasDescendantTag(link, "picture") || hasDescendantTag(link, "video") {
				continue
			}
			text := strings.TrimSpace(nodeText(link))
			if countWords(text) > 25 || rules.promoLinkPunct.MatchString(text) {
				continue
			}
			removeNode(link)
		}
	}

	removeHeroHeader(ctx)
	removeMediaWidgets(ctx)
	removeTableOfContents(ctx)

	candidates := cascadia.QueryAll(root, mustParseGroupCached("p, span, div, time"))
	bylineFound := false
	authorDateFound := false
	for _, el := range candidates {
		if el.Parent == nil {
			continue
		}
		if ctx.textLenOf(el) > 500 {
			continue
		}
		text := strings.TrimSpace(nodeText(el))
		words := countWords(text)
		if words > 15 || words == 0 {
			continue
		}
		if closestTag(el, "pre", "code") != nil {
			continue
		}
		tag := el.Data
		hasDate := containsDigit(text) && rules.contentDate.MatchString(text)
		if hasDate && isLabeledMetadata(el, root, rules) {
			continue
		}
		pos, hasPos := ctx.textStart[el]
		if strings.EqualFold(text, "current time in") && hasPos && pos <= 300 {
			target := el
			if target.Parent != nil && target.Parent != root {
				target = target.Parent
			}
			removeNode(target)
			continue
		}
		if words == 1 && strings.EqualFold(text, "pinned") {
			removeNode(el)
			continue
		}
		for _, pair := range []struct {
			normalized string
			reason     string
		}{
			{ctx.normalizedTitle, "duplicate title"},
			{ctx.normalizedDesc, "duplicate description"},
		} {
			if pair.normalized != "" && words >= 3 && ctx.isPreContent(el) && normalizeText(text) == pair.normalized {
				removeNode(el)
				break
			}
		}
		if el.Parent == nil {
			continue
		}
		if (tag == "div" || tag == "p") && words >= 1 && words <= 10 &&
			(hasDate || (containsDigit(text) && rules.relativeTime.MatchString(text))) &&
			!rules.metadataLabel.MatchString(text) && !strings.ContainsAny(text, ".!?") && ctx.isPreContent(el) {
			hasLongBlock := false
			for _, b := range cascadia.QueryAll(el, mustParseGroupCached("p, h1, h2, h3, h4, h5, h6")) {
				if countWords(nodeText(b)) > 8 {
					hasLongBlock = true
					break
				}
			}
			if !hasLongBlock {
				removeNode(el)
				continue
			}
		}
		if tag == "div" && words >= 1 && words <= 5 && !strings.ContainsAny(text, ".!?") && ctx.isPreContent(el) && hasDescendantTag(el, "img") {
			links := cascadia.QueryAll(el, mustParseGroupCached("a[href]"))
			if len(links) > 0 {
				linkTextLen := 0
				for _, link := range links {
					linkTextLen += len(strings.TrimSpace(nodeText(link)))
				}
				if float64(linkTextLen)/float64(len(text)) >= 0.8 {
					removeNode(el)
					continue
				}
			}
		}
		if !bylineFound && hasByPrefix(text) && words >= 2 && !strings.HasSuffix(strings.TrimSpace(text), ".") && !strings.HasSuffix(text, "!") && !strings.HasSuffix(text, "?") && ctx.isPreContent(el) {
			target := walkUpToWrapper(el, text, root)
			removeNode(target)
			bylineFound = true
			continue
		}
		if containsDigit(text) && rules.readTime.MatchString(text) &&
			((hasDate && len(cascadia.QueryAll(el, mustParseGroupCached("p, div, section, article"))) == 0) ||
				(!hasDate && words <= 5 && ctx.isPreContent(el))) {
			cleaned := stripPatterns(text, rules.readTimeStrip)
			if strings.TrimSpace(cleaned) == "" {
				target := el
				if !hasDate {
					target = walkUpToWrapper(el, text, root)
				}
				removeNode(target)
				continue
			}
		}
		if !authorDateFound && words >= 2 && words <= 10 && hasDate && !rules.metadataLabel.MatchString(text) && ctx.isPreContent(el) {
			residual := strings.TrimSpace(stripPatterns(text, rules.bylineStrip))
			if residual != "" {
				nameWords := strings.Fields(residual)
				if len(nameWords) >= 1 && len(nameWords) <= 4 {
					allUpper := true
					for _, w := range nameWords {
						if !rules.bylineUppercase.MatchString(w) {
							allUpper = false
							break
						}
					}
					if allUpper {
						target := walkUpToWrapper(el, text, root)
						removeNode(target)
						authorDateFound = true
						continue
					}
				}
			}
		}
		if hasDate && words <= 5 && ctx.isPreContent(el) {
			residual := stripPatterns(text, rules.metadataStripBase)
			residual = strings.TrimSpace(strings.Map(func(r rune) rune {
				if r == ',' || r == '/' || r == '-' || unicode.IsSpace(r) {
					return -1
				}
				return r
			}, residual))
			if residual == "" {
				target := walkUpToWrapper(el, text, root)
				removeNode(target)
				continue
			}
		}
	}

	removeBoundaryTimeElements(ctx)
	removeMetadataLists(ctx)
	removeSectionBreadcrumbs(ctx)
	removeTrailingExternalLinkLists(ctx)
	removeTrailingRelatedPostsBlock(ctx)
	removeTrailingThinSections(ctx)
	removeBoilerplate(ctx)
	removeRelatedHeadingSections(ctx)
	removeRelatedIntroParagraphs(ctx)
	removeRelatedCardGrids(ctx)
	removeNewsletterBlocks(ctx)
	removeAuthorContactBlocks(ctx)
	removeAuthorShareWidgets(ctx)
	removeSocialCounters(ctx)
	removeTrailingTagLinks(ctx)
}

var metadataListSignal = regexp.MustCompile(`(?i)(?:\b(?:author|by|share|follow|published|updated|posted|date|tags?|categor(?:y|ies)|min(?:ute)?s?\s+read|reading\s+time|written\s+by)\b|作者|发布|更新|标签|分类|阅读时间)`)

// looksLikeMetadataList keeps ordinary short content lists (for example a
// three-item bullet list in a tutorial) from matching the metadata-list shape.
func looksLikeMetadataList(text string, rules *contentRuleSet) bool {
	return rules.contentDate.MatchString(text) || rules.readTime.MatchString(text) ||
		rules.relativeTime.MatchString(text) || metadataListSignal.MatchString(text)
}

func isBreadcrumbList(list *html.Node, rules *contentRuleSet) bool {
	items := cascadia.QueryAll(list, mustParseGroupCached("li"))
	if len(items) < 2 || len(items) > 8 {
		return false
	}
	links := cascadia.QueryAll(list, mustParseGroupCached("a"))
	if len(links) < 1 || len(links) >= len(items) {
		return false
	}
	if len(cascadia.QueryAll(list, mustParseGroupCached("img, p, figure, blockquote"))) > 0 {
		return false
	}
	for _, item := range items {
		if countWords(nodeText(item)) > 8 {
			return false
		}
	}
	hasBreadcrumbLink := false
	shortLinkTexts := true
	for _, a := range links {
		href := attrValue(a, "href")
		if strings.HasPrefix(href, "http") || strings.HasPrefix(href, "//") {
			return false
		}
		if href == "/" || rules.shallowPath.MatchString(href) {
			hasBreadcrumbLink = true
		}
		if len(strings.Fields(strings.TrimSpace(nodeText(a)))) > 5 {
			shortLinkTexts = false
		}
	}
	return hasBreadcrumbLink && shortLinkTexts
}

// indexContentTree records document order, text offsets and image counts in a
// single traversal. Position checks that defuddle implements with
// contentText.indexOf(...) become O(1) map lookups on large documents.
func indexContentTree(root *html.Node) (map[*html.Node]int, map[*html.Node]int, map[*html.Node]int, int, map[*html.Node]int, map[*html.Node]int) {
	order := make(map[*html.Node]int)
	textStart := make(map[*html.Node]int)
	textEnd := make(map[*html.Node]int)
	imgCount := make(map[*html.Node]int)
	descBlockCount := make(map[*html.Node]int)
	idx := 0
	pos := 0
	var walk func(n *html.Node) (int, int)
	walk = func(n *html.Node) (int, int) {
		imgs := 0
		blocks := 0
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.TextNode {
				pos += len(c.Data)
				continue
			}
			if c.Type != html.ElementNode {
				continue
			}
			order[c] = idx
			idx++
			textStart[c] = pos
			childImgs, childBlocks := walk(c)
			textEnd[c] = pos
			if c.Data == "img" || c.Data == "picture" {
				imgs++
			}
			imgs += childImgs
			imgCount[c] = imgs
			if c.Data == "p" || c.Data == "div" || c.Data == "section" || c.Data == "article" {
				blocks++
			}
			blocks += childBlocks
			descBlockCount[c] = childBlocks
		}
		return imgs, blocks
	}
	walk(root)
	return order, textStart, textEnd, pos, imgCount, descBlockCount
}

func containsDigit(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			return true
		}
	}
	return false
}

func hasByPrefix(s string) bool {
	lower := strings.ToLower(s)
	return strings.HasPrefix(lower, "by ") || strings.HasPrefix(lower, "posted by ")
}

func stripPatterns(s string, patterns []*regexp.Regexp) string {
	for _, p := range patterns {
		s = p.ReplaceAllString(s, "")
	}
	return s
}

func firstDescendantTag(root *html.Node, tags ...string) *html.Node {
	var found *html.Node
	var walk func(*html.Node) bool
	walk = func(n *html.Node) bool {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			for _, tag := range tags {
				if c.Data == tag {
					found = c
					return true
				}
			}
			if walk(c) {
				return true
			}
		}
		return false
	}
	walk(root)
	return found
}

func elementChildren(n *html.Node) []*html.Node {
	var out []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			out = append(out, c)
		}
	}
	return out
}

func nextElementSibling(n *html.Node) *html.Node {
	for s := n.NextSibling; s != nil; s = s.NextSibling {
		if s.Type == html.ElementNode {
			return s
		}
	}
	return nil
}

func prevElementSibling(n *html.Node) *html.Node {
	for s := n.PrevSibling; s != nil; s = s.PrevSibling {
		if s.Type == html.ElementNode {
			return s
		}
	}
	return nil
}

func isOrContainsHeading(n *html.Node) bool {
	if len(n.Data) == 2 && n.Data[0] == 'h' && n.Data[1] >= '1' && n.Data[1] <= '6' {
		return true
	}
	for _, el := range allElements(n) {
		if len(el.Data) == 2 && el.Data[0] == 'h' && el.Data[1] >= '1' && el.Data[1] <= '6' {
			return true
		}
	}
	return false
}

func hasContentElement(n *html.Node, group cascadia.SelectorGroup) bool {
	if group.Match(n) {
		return true
	}
	return len(cascadia.QueryAll(n, group)) > 0
}

func normalizeText(s string) string {
	s = strings.ReplaceAll(s, "\u00A0", " ")
	s = strings.NewReplacer(
		"\u2018", "'", "\u2019", "'", "\u201A", "'", "\u201B", "'",
		"\u2012", "-", "\u2013", "-", "\u2014", "-", "\u2015", "-",
		"\u201C", "\"", "\u201D", "\"", "\u201E", "\"", "\u201F", "\"",
		"\u2026", "...",
	).Replace(s)
	s = strings.Join(strings.Fields(s), " ")
	return strings.ToLower(strings.TrimSpace(s))
}

func isCJK(r rune) bool {
	return (r >= 0x3040 && r <= 0x30ff) || (r >= 0x3400 && r <= 0x4dbf) ||
		(r >= 0x4e00 && r <= 0x9fff) || (r >= 0xf900 && r <= 0xfaff) ||
		(r >= 0xac00 && r <= 0xd7af)
}

func countWords(text string) int {
	if text == "" {
		return 0
	}
	words := 0
	inWord := false
	for _, r := range text {
		if isCJK(r) {
			words++
			inWord = false
			continue
		}
		if unicode.IsSpace(r) {
			inWord = false
			continue
		}
		if !inWord {
			words++
			inWord = true
		}
	}
	return words
}

func findContentStart(ctx *contentContext) *html.Node {
	var start *html.Node
	if normalized := normalizeText(ctx.title); normalized != "" {
		for _, h := range cascadia.QueryAll(ctx.root, mustParseGroupCached("h1, h2")) {
			if normalizeText(nodeText(h)) == normalized {
				start = h
				break
			}
		}
	}
	elements := allElements(ctx.root)
	begin := 0
	if start != nil {
		if idx, ok := ctx.order[start]; ok {
			begin = idx + 1
		}
	}
	var leafHit, containerHit *html.Node
	for _, el := range elements[begin:] {
		if isProseBlock(el, ctx.rules) {
			if el.Data == "p" || el.Data == "blockquote" || el.Data == "font" {
				leafHit = el
				break
			}
			if containerHit == nil {
				containerHit = el
			}
		}
	}
	if leafHit != nil {
		return leafHit
	}
	if containerHit != nil {
		result := containerHit
		for {
			var qualifying *html.Node
			multiple := false
			for _, child := range elementChildren(result) {
				if isProseBlock(child, ctx.rules) {
					if qualifying != nil {
						multiple = true
						break
					}
					qualifying = child
				}
			}
			if qualifying != nil && !multiple {
				result = qualifying
			} else {
				break
			}
		}
		return result
	}
	if start != nil {
		ctx.title = ""
		ctx.normalizedTitle = ""
		return findContentStart(ctx)
	}
	return nil
}

func isProseBlock(el *html.Node, rules *contentRuleSet) bool {
	switch el.Data {
	case "p", "div", "section", "article", "blockquote", "font":
	default:
		return false
	}
	if closestTag(el, "aside", "nav", "header", "footer", "form") != nil {
		return false
	}
	if role := strings.ToLower(attrValue(el, "role")); role == "dialog" || role == "alertdialog" {
		return false
	}
	if closestRole(el, "dialog") != nil || closestRole(el, "alertdialog") != nil {
		return false
	}
	if rules.hiddenClass.MatchString(attrValue(el, "class")) {
		return false
	}
	if hasDescendantTag(el, "script") || hasDescendantTag(el, "style") {
		return false
	}
	text := strings.TrimSpace(nodeText(el))
	if text == "" {
		return false
	}
	words := countWords(text)
	if words < 7 || !strings.ContainsAny(text, ".!?") {
		return false
	}
	if words < 15 && hasByPrefix(text) {
		return false
	}
	if words < 20 && containsDigit(text) && rules.contentDate.MatchString(text) {
		return false
	}
	linkTextLen := 0
	for _, a := range cascadia.QueryAll(el, mustParseGroupCached("a")) {
		linkTextLen += len(nodeText(a))
	}
	if float64(linkTextLen) > float64(len(text))*0.7 {
		return false
	}
	if el.Data == "div" && !hasDescendantTag(el, "p") {
		return false
	}
	return true
}

func closestRole(n *html.Node, role string) *html.Node {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Type == html.ElementNode && strings.EqualFold(attrValue(p, "role"), role) {
			return p
		}
	}
	return nil
}

func removeEyebrowLabel(root *html.Node, rules *contentRuleSet) {
	firstHeading := firstDescendantTag(root, "h1")
	if firstHeading == nil {
		firstHeading = firstDescendantTag(root, "h2")
	}
	if firstHeading == nil {
		return
	}
	current := firstHeading
	for current.Parent != nil && current.Parent != root && prevElementSibling(current) == nil {
		current = current.Parent
	}
	prev := prevElementSibling(current)
	if prev == nil {
		return
	}
	text := strings.TrimSpace(nodeText(prev))
	words := countWords(text)
	if words < 1 || words > 6 || len(text) > 40 {
		return
	}
	if strings.ContainsAny(text, ".!?") {
		return
	}
	if rules.contentDate.MatchString(text) {
		return
	}
	if rules.eyebrowExclude.Match(prev) || len(cascadia.QueryAll(prev, rules.eyebrowExclude)) > 0 {
		return
	}
	removeNode(prev)
}

func removeHeroHeader(ctx *contentContext) {
	root := ctx.root
	times := cascadia.QueryAll(root, mustParseGroupCached("time"))
	for _, timeEl := range times {
		if !ctx.isPreContent(timeEl) {
			continue
		}
		var bestBlock *html.Node
		current := timeEl.Parent
		for current != nil && current != root {
			hasHeading := len(cascadia.QueryAll(current, mustParseGroupCached("h1, h2"))) > 0
			hasTime := len(cascadia.QueryAll(current, mustParseGroupCached("time"))) > 0
			if hasHeading && hasTime {
				totalWords := countWords(nodeText(current))
				metadataEls := map[*html.Node]bool{}
				var metadataList []*html.Node
				for _, el := range cascadia.QueryAll(current, mustParseGroupCached("h1, h2, h3, time, [aria-label]")) {
					dominated := false
					for existing := range metadataEls {
						if isDescendantOf(el, existing) {
							dominated = true
							break
						}
					}
					if !dominated {
						metadataEls[el] = true
						metadataList = append(metadataList, el)
					}
				}
				metadataWords := 0
				for _, el := range metadataList {
					metadataWords += countWords(nodeText(el))
				}
				if totalWords-metadataWords < 30 {
					bestBlock = current
				} else {
					break
				}
			}
			current = current.Parent
		}
		if bestBlock != nil {
			removeNode(bestBlock)
			return
		}
	}
}

func removeMediaWidgets(ctx *contentContext) {
	root := ctx.root
	for _, media := range cascadia.QueryAll(root, mustParseGroupCached("audio, video")) {
		if media.Parent == nil {
			continue
		}
		if attrValue(media, "src") == "" && len(cascadia.QueryAll(media, mustParseGroupCached("source"))) == 0 {
			continue
		}
		container := media
		for container.Parent != nil && container.Parent != root {
			if countWords(strings.TrimSpace(nodeText(container.Parent))) > 25 {
				break
			}
			container = container.Parent
		}
		text := strings.TrimSpace(nodeText(container))
		isListen := ctx.rules.listenWidget.MatchString(text)
		isPreContentPlayer := !isListen && ctx.isPreContent(container) && countWords(text) <= 25
		if isListen || isPreContentPlayer {
			removeNode(container)
		}
	}
}

func removeTableOfContents(ctx *contentContext) {
	root := ctx.root
	for _, list := range cascadia.QueryAll(root, mustParseGroupCached("ul, ol")) {
		if list.Parent == nil {
			continue
		}
		if closestID(list, "footnotes") != nil {
			continue
		}
		links := cascadia.QueryAll(list, mustParseGroupCached("a[href]"))
		if len(links) < 3 {
			continue
		}
		listPos, ok := ctx.textStart[list]
		if !ok || float64(listPos) > float64(ctx.textLen)*0.3 {
			continue
		}
		if hasContentElement(list, ctx.rules.contentElements) {
			continue
		}
		anchorCount := 0
		for _, link := range links {
			href := attrValue(link, "href")
			if strings.HasPrefix(href, "#") {
				anchorCount++
			} else if ctx.parsedURL != nil && strings.Contains(href, "#") {
				if resolved, err := ctx.parsedURL.Parse(href); err == nil &&
					resolved.Path == ctx.parsedURL.Path && resolved.Hostname() == ctx.parsedURL.Hostname() {
					anchorCount++
				}
			}
		}
		if anchorCount < 3 || float64(anchorCount)/float64(len(links)) < 0.8 {
			continue
		}
		target := list
		for target.Parent != nil && target.Parent != root && len(elementChildren(target.Parent)) == 1 {
			target = target.Parent
		}
		prevEl := prevElementSibling(target)
		if prevEl != nil && len(prevEl.Data) == 2 && prevEl.Data[0] == 'h' && prevEl.Data[1] >= '1' && prevEl.Data[1] <= '6' {
			hText := strings.TrimSpace(nodeText(prevEl))
			if ctx.rules.tocHeading.MatchString(hText) {
				removeNode(prevEl)
			}
		}
		prevSib := prevElementSibling(target)
		nextSib := nextElementSibling(target)
		removeNode(target)
		if prevSib != nil && prevSib.Data == "hr" {
			removeNode(prevSib)
		}
		if nextSib != nil && nextSib.Data == "hr" {
			removeNode(nextSib)
		}
		break
	}
}

func isLabeledMetadata(el, root *html.Node, rules *contentRuleSet) bool {
	for current := el; current != nil && current != root; current = current.Parent {
		text := strings.TrimSpace(nodeText(current))
		if countWords(text) > 15 {
			break
		}
		if rules.metadataLabel.MatchString(text) {
			return true
		}
	}
	return false
}

func walkUpToWrapper(el *html.Node, text string, root *html.Node) *html.Node {
	target := el
	for target.Parent != nil && target.Parent != root {
		if strings.TrimSpace(nodeText(target.Parent)) != text {
			break
		}
		target = target.Parent
	}
	return target
}

func removeBoundaryTimeElements(ctx *contentContext) {
	root := ctx.root
	for _, timeEl := range cascadia.QueryAll(root, mustParseGroupCached("time")) {
		if timeEl.Parent == nil {
			continue
		}
		target := timeEl
		targetText := strings.TrimSpace(nodeText(target))
		for target.Parent != nil && target.Parent != root {
			parentTag := target.Parent.Data
			parentText := strings.TrimSpace(nodeText(target.Parent))
			if parentTag == "p" && parentText == targetText {
				target = target.Parent
				break
			}
			if (parentTag == "i" || parentTag == "em" || parentTag == "span" || parentTag == "b" || parentTag == "strong" || parentTag == "small") && parentText == targetText {
				target = target.Parent
				targetText = parentText
				continue
			}
			break
		}
		text := strings.TrimSpace(nodeText(target))
		if countWords(text) > 10 {
			continue
		}
		pos, ok := ctx.textStart[target]
		if !ok {
			continue
		}
		distFromEnd := ctx.textLen - ctx.textEnd[target]
		if pos > 200 && distFromEnd > 200 {
			continue
		}
		removeNode(target)
	}
}

func removeMetadataLists(ctx *contentContext) {
	root := ctx.root
	for _, list := range cascadia.QueryAll(root, mustParseGroupCached("ul, ol, dl")) {
		if list.Parent == nil || closestID(list, "footnotes") != nil {
			continue
		}
		if list.Parent != nil && closestTag(list.Parent, "li") != nil {
			continue
		}
		if closestTag(list, "td", "th") != nil {
			continue
		}
		if ctx.textLenOf(list) > 500 {
			continue
		}
		isDl := list.Data == "dl"
		var items []*html.Node
		for _, child := range elementChildren(list) {
			if isDl && child.Data == "dd" || !isDl && child.Data == "li" {
				items = append(items, child)
			}
		}
		minItems := 2
		if isDl {
			minItems = 1
		}
		if len(items) < minItems || len(items) > 8 {
			continue
		}
		listText := strings.TrimSpace(nodeText(list))
		listPos, ok := ctx.textStart[list]
		if !ok {
			continue
		}
		distFromEnd := ctx.textLen - ctx.textEnd[list]
		if listPos > 500 && distFromEnd > 500 {
			continue
		}
		if prev := prevElementSibling(list); prev != nil {
			if isOrContainsHeading(prev) {
				continue
			}
			if strings.HasSuffix(strings.TrimSpace(nodeText(prev)), ":") {
				continue
			}
		}
		isMetadata := true
		for _, item := range items {
			itemText := strings.TrimSpace(nodeText(item))
			if countWords(itemText) > 8 || strings.HasSuffix(itemText, ".") || strings.HasSuffix(itemText, "!") || strings.HasSuffix(itemText, "?") {
				isMetadata = false
				break
			}
		}
		if !isMetadata || countWords(listText) > 30 {
			continue
		}
		if !looksLikeMetadataList(listText, ctx.rules) {
			continue
		}
		removeNode(walkUpToWrapper(list, listText, root))
	}
}

func removeSectionBreadcrumbs(ctx *contentContext) {
	if ctx.urlPath == "" || ctx.parsedURL == nil {
		return
	}
	root := ctx.root
	firstHeading := firstDescendantTag(root, "h1", "h2", "h3")
	for _, el := range cascadia.QueryAll(root, mustParseGroupCached("div, span, p, a[href]")) {
		if el.Parent == nil {
			continue
		}
		if ctx.textLenOf(el) > 160 {
			continue
		}
		text := strings.TrimSpace(nodeText(el))
		words := countWords(text)
		if words > 10 {
			continue
		}
		if ctx.descBlockCount[el] > 0 {
			continue
		}
		if el.Data == "a" && el.Parent != nil && el.Parent != root {
			if closestTag(el, "p") != nil {
				continue
			}
			sameParentText := false
			if ctx.textLenOf(el.Parent) <= len(text)+8 {
				sameParentText = strings.TrimSpace(nodeText(el.Parent)) == text
			}
			if !sameParentText {
				if firstHeading == nil || !isNodeBefore(ctx, el, firstHeading) {
					continue
				}
			}
		}
		var link *html.Node
		if el.Data == "a" {
			link = el
		} else {
			link = firstDescendantTag(el, "a")
		}
		if link == nil || attrValue(link, "href") == "" {
			continue
		}
		linkURL, err := ctx.parsedURL.Parse(attrValue(link, "href"))
		if err != nil {
			continue
		}
		linkHost := strings.TrimPrefix(linkURL.Hostname(), "www.")
		if linkHost != ctx.pageHost {
			continue
		}
		linkPath := linkURL.Path
		linkDir := linkPath
		if idx := strings.LastIndex(linkPath, "/"); idx >= 0 {
			linkDir = linkPath[:idx+1]
		} else {
			linkDir = "/"
		}
		lastSeg := linkPath
		if idx := strings.LastIndex(linkPath, "/"); idx >= 0 {
			lastSeg = linkPath[idx+1:]
		}
		isParentIndex := ctx.rules.indexFile.MatchString(lastSeg) && strings.HasPrefix(ctx.urlPath, linkDir)
		parentPrefix := linkPath
		if !strings.HasSuffix(parentPrefix, "/") {
			parentPrefix += "/"
		}
		if linkPath != "/" && linkPath != ctx.urlPath && (strings.HasPrefix(ctx.urlPath, parentPrefix) || isParentIndex) {
			removeNode(el)
		}
	}
}

func removeTrailingExternalLinkLists(ctx *contentContext) {
	if ctx.pageHost == "" || ctx.parsedURL == nil {
		return
	}
	root := ctx.root
	for _, heading := range cascadia.QueryAll(root, mustParseGroupCached("h2, h3, h4, h5, h6")) {
		if heading.Parent == nil {
			continue
		}
		list := nextElementSibling(heading)
		if list == nil || (list.Data != "ul" && list.Data != "ol") {
			continue
		}
		var items []*html.Node
		for _, child := range elementChildren(list) {
			if child.Data == "li" {
				items = append(items, child)
			}
		}
		if len(items) < 2 {
			continue
		}
		trailingContent := false
		for checkEl := list; checkEl != nil && checkEl != root && !trailingContent; checkEl = checkEl.Parent {
			for sibling := nextElementSibling(checkEl); sibling != nil; sibling = nextElementSibling(sibling) {
				if strings.TrimSpace(nodeText(sibling)) != "" {
					trailingContent = true
					break
				}
			}
		}
		if trailingContent {
			continue
		}
		allExternal := true
		for _, item := range items {
			links := cascadia.QueryAll(item, mustParseGroupCached("a[href]"))
			if len(links) == 0 {
				allExternal = false
				break
			}
			itemText := strings.TrimSpace(nodeText(item))
			linkTextLen := 0
			for _, link := range links {
				linkTextLen += len(strings.TrimSpace(nodeText(link)))
				linkURL, err := ctx.parsedURL.Parse(attrValue(link, "href"))
				if err != nil {
					continue
				}
				linkHost := strings.TrimPrefix(linkURL.Hostname(), "www.")
				if linkHost == ctx.pageHost {
					allExternal = false
					break
				}
			}
			if !allExternal || float64(linkTextLen) < float64(len(itemText))*0.6 {
				allExternal = false
				break
			}
		}
		if !allExternal {
			continue
		}
		removeNode(list)
		removeNode(heading)
	}
}

func removeTrailingRelatedPostsBlock(ctx *contentContext) {
	root := ctx.root
	last := lastElementChild(root)
	for last != nil && (last.Data == "hr" || last.Data == "br") {
		last = prevElementSibling(last)
	}
	if last == nil || (last.Data != "section" && last.Data != "div" && last.Data != "aside") {
		return
	}
	var paras []*html.Node
	hasNonPara := false
	for _, child := range elementChildren(last) {
		if strings.TrimSpace(nodeText(child)) == "" {
			continue
		}
		if child.Data == "p" {
			paras = append(paras, child)
		} else if child.Data != "br" {
			hasNonPara = true
			break
		}
	}
	if len(paras) < 2 || hasNonPara {
		return
	}
	allLinkDense := true
	for _, p := range paras {
		text := strings.Join(strings.Fields(nodeText(p)), " ")
		links := cascadia.QueryAll(p, mustParseGroupCached("a[href]"))
		if len(links) == 0 {
			allLinkDense = false
			break
		}
		linkTextLen := 0
		nonLinkText := text
		for _, link := range links {
			lt := strings.TrimSpace(nodeText(link))
			linkTextLen += len(lt)
			nonLinkText = strings.ReplaceAll(nonLinkText, lt, "")
		}
		if float64(linkTextLen)/float64(max(len(text), 1)) <= 0.6 {
			allLinkDense = false
			break
		}
		if strings.ContainsAny(nonLinkText, ".!?") {
			allLinkDense = false
			break
		}
	}
	if allLinkDense {
		removeNode(last)
	}
}

func lastElementChild(n *html.Node) *html.Node {
	for c := n.LastChild; c != nil; c = c.PrevSibling {
		if c.Type == html.ElementNode {
			return c
		}
	}
	return nil
}

func removeTrailingThinSections(ctx *contentContext) {
	root := ctx.root
	totalWords := countWords(nodeText(root))
	if totalWords <= 300 {
		return
	}
	var trailingEls []*html.Node
	trailingWords := 0
	for child := lastElementChild(root); child != nil; child = prevElementSibling(child) {
		if attrValue(child, "id") == "footnotes" {
			continue
		}
		if child.Data == "hr" {
			trailingEls = append(trailingEls, child)
			break
		}
		svgWords := 0
		for _, svg := range cascadia.QueryAll(child, mustParseGroupCached("svg")) {
			svgWords += countWords(nodeText(svg))
		}
		words := countWords(strings.TrimSpace(nodeText(child))) - svgWords
		if words > 25 {
			break
		}
		trailingWords += words
		trailingEls = append(trailingEls, child)
	}
	if len(trailingEls) == 0 || float64(trailingWords) >= float64(totalWords)*0.15 {
		return
	}
	hasHeading := false
	hasContent := false
	proseParagraphs := 0
	for _, el := range trailingEls {
		if isOrContainsHeading(el) {
			hasHeading = true
		}
		if hasContentElement(el, ctx.rules.contentElements) {
			hasContent = true
		}
		if el.Data == "p" && countWords(nodeText(el)) > 5 {
			proseParagraphs++
		}
	}
	if hasHeading && !hasContent && proseParagraphs < 2 {
		for _, el := range trailingEls {
			removeNode(el)
		}
	}
}

func removeBoilerplate(ctx *contentContext) {
	root := ctx.root
	for _, el := range cascadia.QueryAll(root, mustParseGroupCached("p, div, span, section")) {
		if el.Parent == nil || closestTag(el, "pre", "code") != nil {
			continue
		}
		if ctx.textLenOf(el) > 600 {
			continue
		}
		text := strings.TrimSpace(nodeText(el))
		words := countWords(text)
		if words > 50 || words < 1 {
			continue
		}
		matched := false
		for _, pattern := range ctx.rules.boilerplate {
			if pattern.MatchString(text) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		target := el
		for target.Parent != nil && target.Parent != root {
			if nextElementSibling(target) != nil {
				break
			}
			target = target.Parent
		}
		targetText := nodeText(target)
		_ = targetText
		targetPos, ok := ctx.textStart[target]
		if !ok {
			continue
		}
		if targetPos < 200 {
			if target != el && nextElementSibling(el) == nil {
				removeNode(el)
			}
			continue
		}
		removeTrailingWithCascade(target, root)
		break
	}
}

func removeTrailingSiblings(el *html.Node, removeSelf bool) {
	for sibling := nextElementSibling(el); sibling != nil; {
		next := nextElementSibling(sibling)
		if attrValue(sibling, "id") == "footnotes" {
			sibling = next
			continue
		}
		removeNode(sibling)
		sibling = next
	}
	if removeSelf {
		removeNode(el)
	}
}

func removeTrailingWithCascade(target, root *html.Node) {
	var ancestors []*html.Node
	for anc := target.Parent; anc != nil && anc != root; anc = anc.Parent {
		ancestors = append(ancestors, anc)
	}
	removeTrailingSiblings(target, true)
	for _, anc := range ancestors {
		if anc.Parent != nil {
			removeTrailingSiblings(anc, false)
		}
	}
}

func walkUpIsolated(el, root *html.Node) *html.Node {
	target := el
	for target.Parent != nil && target.Parent != root {
		precedingWords := 0
		for sib := prevElementSibling(target); sib != nil; sib = prevElementSibling(sib) {
			precedingWords += countWords(nodeText(sib))
			if precedingWords > 10 {
				break
			}
		}
		if precedingWords > 10 {
			break
		}
		target = target.Parent
	}
	return target
}

func hasFollowingProse(el *html.Node, minWords int) bool {
	for sibling := nextElementSibling(el); sibling != nil; sibling = nextElementSibling(sibling) {
		if sibling.Data == "p" && countWords(nodeText(sibling)) >= minWords {
			return true
		}
		for _, p := range cascadia.QueryAll(sibling, mustParseGroupCached("p")) {
			if countWords(nodeText(p)) >= minWords {
				return true
			}
		}
	}
	return false
}

func precedingProseWords(el, root *html.Node) int {
	words := 0
	for node := el; node != nil && node != root; node = node.Parent {
		for sib := prevElementSibling(node); sib != nil; sib = prevElementSibling(sib) {
			if sib.Data == "p" {
				words += countWords(nodeText(sib))
			} else {
				for _, p := range cascadia.QueryAll(sib, mustParseGroupCached("p")) {
					words += countWords(nodeText(p))
				}
			}
		}
	}
	return words
}

func removeThinPrecedingSection(target, root *html.Node) {
	prevSib := prevElementSibling(target)
	if prevSib == nil {
		return
	}
	if countWords(nodeText(prevSib)) >= 50 {
		return
	}
	if hasContentElement(prevSib, getContentRules().contentElements) {
		return
	}
	if beforePrev := prevElementSibling(prevSib); beforePrev != nil && isOrContainsHeading(beforePrev) {
		return
	}
	removeNode(prevSib)
}

func removeRelatedHeadingSections(ctx *contentContext) {
	root := ctx.root
	for _, heading := range cascadia.QueryAll(root, mustParseGroupCached("h2, h3, h4, h5, h6")) {
		if heading.Parent == nil {
			continue
		}
		headingText := strings.TrimSpace(nodeText(heading))
		isCta := ctx.rules.ctaHeading.MatchString(headingText)
		isMetadataHeading := ctx.rules.metadataHeading.MatchString(headingText)
		if !isCta && !isMetadataHeading && !ctx.rules.relatedHeading.MatchString(headingText) {
			continue
		}
		if pos, ok := ctx.textStart[heading]; !ok || pos < 500 {
			continue
		}
		target := walkUpIsolated(heading, root)
		if hasFollowingProse(target, 25) {
			if target == heading {
				continue
			}
			removeNode(target)
			continue
		}
		if target == heading {
			// No prose follows: the heading introduces a trailing related,
			// CTA, or author-bio block.
			removeTrailingSiblings(heading, true)
		} else {
			removeThinPrecedingSection(target, root)
			removeTrailingWithCascade(target, root)
		}
		break
	}
}

func removeRelatedIntroParagraphs(ctx *contentContext) {
	root := ctx.root
	for _, p := range cascadia.QueryAll(root, mustParseGroupCached("p")) {
		if p.Parent == nil {
			continue
		}
		text := strings.TrimSpace(nodeText(p))
		if !ctx.rules.relatedIntro.MatchString(text) || countWords(text) > 20 {
			continue
		}
		if hasContentElement(p, ctx.rules.contentElements) {
			continue
		}
		removeNode(p)
	}
}

func removeRelatedCardGrids(ctx *contentContext) {
	root := ctx.root
	contentWordCount := countWords(nodeText(root))
	for _, el := range cascadia.QueryAll(root, mustParseGroupCached("div, ul, ol")) {
		if el.Parent == nil {
			continue
		}
		children := elementChildren(el)
		if len(children) < 2 {
			continue
		}
		if ctx.imgCount[el] < 2 {
			continue
		}
		cardCount := 0
		for _, child := range children {
			hasImg := len(cascadia.QueryAll(child, mustParseGroupCached("img, picture"))) > 0
			hasLinkOrHeading := len(cascadia.QueryAll(child, mustParseGroupCached("h2, h3, h4, a[href]"))) > 0
			if hasImg && hasLinkOrHeading {
				cardCount++
			}
		}
		if cardCount < 2 || float64(cardCount) < float64(len(children))*0.7 {
			continue
		}
		firstText := strings.TrimSpace(nodeText(children[0]))
		if len(firstText) > 30 {
			firstText = firstText[:30]
		}
		followsContent := false
		if len(firstText) >= 5 {
			pos, ok := ctx.textStart[children[0]]
			followsContent = !ok || pos >= 500
		} else {
			allLinks := true
			for _, child := range children {
				if len(cascadia.QueryAll(child, mustParseGroupCached("a[href]"))) == 0 {
					allLinks = false
					break
				}
			}
			followsContent = allLinks && precedingProseWords(el, root) >= 100
		}
		if !followsContent {
			continue
		}
		gridWords := countWords(nodeText(el))
		if contentWordCount > 0 && float64(gridWords)/float64(contentWordCount) > 0.3 {
			continue
		}
		target := walkUpIsolated(el, root)
		if target == el {
			continue
		}
		targetWords := countWords(nodeText(target))
		if targetWords > gridWords*2+15 {
			continue
		}
		if hasFollowingProse(target, 25) {
			continue
		}
		removeThinPrecedingSection(target, root)
		removeTrailingSiblings(target, true)
		break
	}
}

func isNewsletterElement(el *html.Node, maxWords int, rules *contentRuleSet) bool {
	text := strings.TrimSpace(nodeText(el))
	words := countWords(text)
	if words < 2 || words > maxWords {
		return false
	}
	if hasContentElement(el, rules.contentElements) {
		return false
	}
	normalized := rules.camelCase.ReplaceAllString(text, "$1 $2")
	normalized = strings.NewReplacer("\u2018", "'", "\u2019", "'").Replace(normalized)
	return rules.newsletter.MatchString(normalized)
}

func removeNewsletterBlocks(ctx *contentContext) {
	root := ctx.root
	for _, el := range cascadia.QueryAll(root, mustParseGroupCached("div, section, aside")) {
		if el.Parent == nil || closestTag(el, "pre", "code") != nil {
			continue
		}
		if ctx.textLenOf(el) > 1200 {
			continue
		}
		if !isNewsletterElement(el, 60, ctx.rules) {
			continue
		}
		elWords := countWords(strings.TrimSpace(nodeText(el)))
		target := el
		for target.Parent != nil && target.Parent != root {
			parentWords := countWords(strings.TrimSpace(nodeText(target.Parent)))
			if parentWords > elWords*2+15 {
				break
			}
			target = target.Parent
		}
		removeNode(target)
		break
	}
	for _, el := range cascadia.QueryAll(root, mustParseGroupCached("ul")) {
		if el.Parent == nil {
			continue
		}
		if ctx.textLenOf(el) > 600 {
			continue
		}
		if isNewsletterElement(el, 30, ctx.rules) {
			removeNode(el)
			break
		}
	}
}

func removeAuthorContactBlocks(ctx *contentContext) {
	root := ctx.root
	for _, el := range cascadia.QueryAll(root, mustParseGroupCached("div, section")) {
		if el.Parent == nil {
			continue
		}
		if ctx.textLenOf(el) > 600 {
			continue
		}
		text := strings.TrimSpace(nodeText(el))
		words := countWords(text)
		if words < 2 || words > 40 {
			continue
		}
		pos, ok := ctx.textStart[el]
		if !ok {
			continue
		}
		if ctx.textLen-(ctx.textEnd[el]) > 300 {
			continue
		}
		_ = pos
		hasLabel := false
		for _, child := range cascadia.QueryAll(el, mustParseGroupCached("div, span, p, dt, dd, li")) {
			if ctx.rules.authorContactLabel.MatchString(strings.TrimSpace(nodeText(child))) {
				hasLabel = true
				break
			}
		}
		if !hasLabel {
			continue
		}
		hasContact := ctx.rules.email.MatchString(text) || ctx.rules.phone.MatchString(text) ||
			len(cascadia.QueryAll(el, mustParseGroupCached(`a[href^="mailto:"]`))) > 0
		if !hasContact {
			continue
		}
		removeNode(walkUpIsolated(el, root))
		break
	}
}

func removeAuthorShareWidgets(ctx *contentContext) {
	root := ctx.root
	for _, el := range cascadia.QueryAll(root, mustParseGroupCached("p, span, div")) {
		if el.Parent == nil {
			continue
		}
		if ctx.textLenOf(el) > 40 {
			continue
		}
		text := strings.TrimSpace(nodeText(el))
		if !ctx.rules.shareAuthorLabel.MatchString(text) {
			continue
		}
		if closestTag(el, "pre", "code") != nil || hasDescendantTag(el, "pre") || hasDescendantTag(el, "code") {
			continue
		}
		container := el
		for container.Parent != nil && container.Parent != root {
			parent := container.Parent
			if countWords(strings.TrimSpace(nodeText(parent))) > 15 {
				break
			}
			container = parent
		}
		if hasContentElement(container, ctx.rules.contentElementsNoImg) {
			continue
		}
		removeNode(container)
	}
}

func removeSocialCounters(ctx *contentContext) {
	root := ctx.root
	for _, el := range cascadia.QueryAll(root, mustParseGroupCached("a, p, div, span")) {
		if el.Parent == nil {
			continue
		}
		if ctx.textLenOf(el) > 40 {
			continue
		}
		text := strings.TrimSpace(nodeText(el))
		if !ctx.rules.socialCounter.MatchString(text) {
			continue
		}
		if closestTag(el, "pre", "code") != nil || hasDescendantTag(el, "pre") || hasDescendantTag(el, "code") {
			continue
		}
		if el.Data == "a" && attrValue(el, "href") != "" {
			continue
		}
		if el.Data != "a" {
			pos, ok := ctx.textStart[el]
			if !ok || ctx.textLen-ctx.textEnd[el] > 200 {
				_ = pos
				continue
			}
		}
		removeNode(walkUpToWrapper(el, text, root))
	}
}

func removeTrailingTagLinks(ctx *contentContext) {
	root := ctx.root
	for _, el := range cascadia.QueryAll(root, mustParseGroupCached("div")) {
		if el.Parent == nil {
			continue
		}
		if ctx.textLenOf(el) > 160 {
			continue
		}
		text := strings.TrimSpace(nodeText(el))
		words := countWords(text)
		if words < 1 || words > 10 || strings.ContainsAny(text, ".!?") {
			continue
		}
		if hasContentElement(el, ctx.rules.contentElements) {
			continue
		}
		pos, ok := ctx.textStart[el]
		if !ok || ctx.textLen-ctx.textEnd[el] > 300 {
			_ = pos
			continue
		}
		links := cascadia.QueryAll(el, mustParseGroupCached("a[href]"))
		if len(links) == 0 {
			continue
		}
		linkTextLen := 0
		for _, link := range links {
			linkTextLen += len(strings.TrimSpace(nodeText(link)))
		}
		if float64(linkTextLen)/float64(max(len(text), 1)) < 0.8 {
			continue
		}
		removeNode(el)
	}
}

func isNodeBefore(ctx *contentContext, a, b *html.Node) bool {
	ia, oka := ctx.order[a]
	ib, okb := ctx.order[b]
	if !oka || !okb {
		return false
	}
	return ia < ib
}
