// Rule implementations adapted from https://github.com/kepano/defuddle
// (v0.19.13, commit aabdc3156a69a45a14fce20b9e4d6c6f571dfb0d, MIT License).
// See src/removals/selectors.ts, src/removals/hidden.ts, src/constants.ts.

package parse

import (
	"regexp"
	"strings"
	"sync"
	"unicode"

	"github.com/PuerkitoBio/goquery"
	"github.com/andybalholm/cascadia"
	"golang.org/x/net/html"
)

type defuddleRuleSet struct {
	exact                cascadia.SelectorGroup
	hiddenExact          cascadia.SelectorGroup
	footnoteList         cascadia.SelectorGroup
	testAttributes       cascadia.SelectorGroup
	screenReaderLinkText cascadia.SelectorGroup
	exactHeadingAnchors  cascadia.SelectorGroup

	responsiveShow *regexp.Regexp
	linkAnnotation *regexp.Regexp
	levelSectionID *regexp.Regexp
	arbitraryClass *regexp.Regexp

	literalSet    map[string]struct{}
	anchoredSet   map[string]struct{}
	ac            *ahoCorasick
	regexMatchers []func(string) bool
	anchoredRegex []*regexp.Regexp
}

var (
	defuddleRulesOnce sync.Once
	defuddleRules     *defuddleRuleSet
)

func getDefuddleRules() *defuddleRuleSet {
	defuddleRulesOnce.Do(func() {
		r := &defuddleRuleSet{}
		r.exact = mustParseGroup(strings.Join(defuddleExactSelectors, ","))
		r.hiddenExact = mustParseGroup(defuddleHiddenExactSelector)
		r.footnoteList = mustParseGroup(defuddleFootnoteListSelectors)
		r.testAttributes = mustParseGroup(defuddleTestAttributesSelector)
		r.screenReaderLinkText = mustParseGroup(defuddleScreenReaderLinkTextSelector)
		r.exactHeadingAnchors = mustParseGroup("h1 a, h2 a, h3 a, h4 a, h5 a, h6 a, a.permalink, a.anchor-link, a.heading-anchor")

		r.responsiveShow = regexp.MustCompile(defuddleResponsiveShowPattern)
		r.linkAnnotation = regexp.MustCompile("(?i)" + defuddleLinkAnnotationPattern)
		r.levelSectionID = regexp.MustCompile(`(?i)\blevel\d+\b`)
		r.arbitraryClass = regexp.MustCompile(`\[[^\]]*\]`)

		r.literalSet = make(map[string]struct{}, len(defuddlePartialLiteralSelectors))
		for _, p := range defuddlePartialLiteralSelectors {
			r.literalSet[p] = struct{}{}
		}
		r.ac = newAhoCorasick(defuddlePartialLiteralSelectors)

		r.anchoredSet = make(map[string]struct{}, len(defuddlePartialLiteralSelectors)+4)
		for p := range r.literalSet {
			r.anchoredSet[p] = struct{}{}
		}
		// Anchored forms of the lookaround patterns reduce to exact tokens.
		for _, p := range []string{"access-wall", "jumpto", "logo", "related"} {
			r.anchoredSet[p] = struct{}{}
		}

		for _, p := range defuddlePartialRegexPatterns {
			switch p {
			case `(?<!main-)access-wall`:
				r.regexMatchers = append(r.regexMatchers, func(s string) bool {
					return matchOccurrence(s, "access-wall", func(s string, idx int) bool {
						return idx < 5 || s[idx-5:idx] != "main-"
					})
				})
			case `(?<![a-z0-9])jumpto(?![a-z0-9])`:
				r.regexMatchers = append(r.regexMatchers, func(s string) bool {
					return matchOccurrence(s, "jumpto", func(s string, idx int) bool {
						beforeOK := idx == 0 || !isASCIIAlnum(s[idx-1])
						after := idx + len("jumpto")
						afterOK := after >= len(s) || !isASCIIAlnum(s[after])
						return beforeOK && afterOK
					})
				})
			case `(?:(?<![\w-])logo|logo(?![\w-]))`:
				r.regexMatchers = append(r.regexMatchers, func(s string) bool {
					return matchOccurrence(s, "logo", func(s string, idx int) bool {
						beforeOK := idx == 0 || !isWordOrHyphen(s[idx-1])
						after := idx + len("logo")
						afterOK := after >= len(s) || !isWordOrHyphen(s[after])
						return beforeOK || afterOK
					})
				})
			case `(?<!h[1-6]-)related`:
				r.regexMatchers = append(r.regexMatchers, func(s string) bool {
					return matchOccurrence(s, "related", func(s string, idx int) bool {
						if idx >= 3 && s[idx-3] == 'h' && s[idx-2] >= '1' && s[idx-2] <= '6' && s[idx-1] == '-' {
							return false
						}
						return true
					})
				})
			default:
				re := regexp.MustCompile("(?i)" + p)
				r.regexMatchers = append(r.regexMatchers, re.MatchString)
				r.anchoredRegex = append(r.anchoredRegex, regexp.MustCompile("(?i)^(?:"+p+")$"))
			}
		}
		defuddleRules = r
	})
	return defuddleRules
}

func mustParseGroup(sel string) cascadia.SelectorGroup {
	g, err := cascadia.ParseGroup(sel)
	if err != nil {
		panic("parse defuddle selector group: " + err.Error())
	}
	return g
}

func matchOccurrence(s, needle string, valid func(s string, idx int) bool) bool {
	for start := 0; ; {
		idx := strings.Index(s[start:], needle)
		if idx < 0 {
			return false
		}
		idx += start
		if valid(s, idx) {
			return true
		}
		start = idx + 1
	}
}

func isASCIIAlnum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func isWordOrHyphen(b byte) bool {
	return isASCIIAlnum(b) || b == '_' || b == '-'
}

// ahoCorasick is a byte-oriented Aho-Corasick automaton used for the 539
// literal defuddle partial-match tokens. A single Go regexp over all tokens
// is orders of magnitude slower on large DOMs.
type ahoCorasick struct {
	next []map[byte]int32
	fail []int32
	out  []bool
}

func newAhoCorasick(patterns []string) *ahoCorasick {
	ac := &ahoCorasick{
		next: []map[byte]int32{{}},
		fail: []int32{0},
		out:  []bool{false},
	}
	for _, p := range patterns {
		if p == "" {
			continue
		}
		state := int32(0)
		for i := 0; i < len(p); i++ {
			b := p[i]
			edges := ac.next[state]
			nextState, ok := edges[b]
			if !ok {
				nextState = int32(len(ac.next))
				edges[b] = nextState
				ac.next = append(ac.next, map[byte]int32{})
				ac.fail = append(ac.fail, 0)
				ac.out = append(ac.out, false)
			}
			state = nextState
		}
		ac.out[state] = true
	}
	// BFS to build failure links.
	queue := make([]int32, 0, len(ac.next))
	for _, child := range ac.next[0] {
		ac.fail[child] = 0
		queue = append(queue, child)
	}
	for len(queue) > 0 {
		state := queue[0]
		queue = queue[1:]
		for b, child := range ac.next[state] {
			f := ac.fail[state]
			for f != 0 {
				if _, ok := ac.next[f][b]; ok {
					break
				}
				f = ac.fail[f]
			}
			if next, ok := ac.next[f][b]; ok && next != child {
				ac.fail[child] = next
			} else {
				ac.fail[child] = 0
			}
			ac.out[child] = ac.out[child] || ac.out[ac.fail[child]]
			queue = append(queue, child)
		}
	}
	return ac
}

func (ac *ahoCorasick) Match(s string) bool {
	state := int32(0)
	for i := 0; i < len(s); i++ {
		b := s[i]
		for state != 0 {
			if _, ok := ac.next[state][b]; ok {
				break
			}
			state = ac.fail[state]
		}
		if next, ok := ac.next[state][b]; ok {
			state = next
		} else {
			state = 0
		}
		if ac.out[state] {
			return true
		}
	}
	return false
}

// removeDefuddleNoise applies the hidden-element scan and the exact and
// partial defuddle selector rules to doc. Elements containing protected pre
// placeholders are left intact so code blocks can be restored later.
func removeDefuddleNoise(doc *goquery.Document) {
	if len(doc.Nodes) == 0 {
		return
	}
	root := doc.Nodes[0]
	rules := getDefuddleRules()

	protectedAncestors := collectProtectedPreAncestors(root)
	mathAncestors := collectAncestorSet(root, func(n *html.Node) bool {
		if n.Type != html.ElementNode {
			return false
		}
		if n.Data == "math" {
			return true
		}
		if attrValue(n, "data-mathml") != "" {
			return true
		}
		cls := attrValue(n, "class")
		return cls != "" && (hasClassToken(cls, "katex-mathml") || strings.Contains(cls, "katex-mathml"))
	})

	removeHiddenNodes(root, rules, protectedAncestors, mathAncestors)
	footnoteProtected := collectFootnoteProtected(root, rules)
	removeExactNodes(root, rules, protectedAncestors, footnoteProtected)
	removePartialNodes(root, rules, protectedAncestors, footnoteProtected)
}

// collectFootnoteProtected marks footnote lists, their ancestors (containers
// holding a footnote list) and their immediate children. Defuddle skips these
// during selector removal; computing the set once avoids a subtree query per
// candidate element.
func collectFootnoteProtected(root *html.Node, rules *defuddleRuleSet) map[*html.Node]bool {
	set := make(map[*html.Node]bool)
	for _, f := range cascadia.QueryAll(root, rules.footnoteList) {
		for p := f; p != nil; p = p.Parent {
			set[p] = true
		}
		for _, c := range elementChildren(f) {
			set[c] = true
		}
	}
	return set
}

func removeHiddenNodes(root *html.Node, rules *defuddleRuleSet, protectedAncestors, mathAncestors map[*html.Node]bool) {
	var hidden []*html.Node
	for _, n := range allElements(root) {
		if n.Parent == nil {
			continue
		}
		switch n.Data {
		case "html", "body", "head":
			continue
		}
		if protectedAncestors[n] || mathAncestors[n] || n.Data == "math" {
			continue
		}
		if style := attrValue(n, "style"); style != "" {
			if defuddleHiddenStylePattern.MatchString(style) {
				hidden = append(hidden, n)
				continue
			}
		}
		className := attrValue(n, "class")
		if className == "" {
			continue
		}
		if hasResponsiveShowClass(rules, className) {
			continue
		}
		for _, token := range strings.Fields(className) {
			if strings.HasSuffix(token, ":hidden") && strings.Contains(token, "empty") {
				// empty:hidden only hides elements that match :empty.
				if n.FirstChild != nil {
					continue
				}
			}
			isExact := token == "hidden" || token == "invisible"
			isVariant := !strings.Contains(token, "[") &&
				(strings.HasSuffix(token, ":hidden") || strings.HasSuffix(token, ":invisible"))
			if isExact || isVariant {
				hidden = append(hidden, n)
				break
			}
		}
	}
	for _, n := range hidden {
		removeNode(n)
	}
}

var defuddleHiddenStylePattern = regexp.MustCompile(`(?i)(?:^|;\s*)(?:display\s*:\s*none|visibility\s*:\s*hidden|opacity\s*:\s*0)(?:\s*;|\s*$)`)

func hasResponsiveShowClass(rules *defuddleRuleSet, className string) bool {
	for _, token := range strings.Fields(className) {
		if rules.responsiveShow.MatchString(token) {
			return true
		}
	}
	return false
}

func hasElementChildren(n *html.Node) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			return true
		}
	}
	return false
}

func removeExactNodes(root *html.Node, rules *defuddleRuleSet, protectedAncestors, footnoteProtected map[*html.Node]bool) {
	nodes := cascadia.QueryAll(root, rules.exact)
	for _, n := range nodes {
		if n.Parent == nil || n.Data == "html" || n.Data == "body" {
			continue
		}
		if protectedAncestors[n] {
			continue
		}
		if closestTag(n, "pre", "code") != nil {
			continue
		}
		isHidden := rules.hiddenExact.Match(n)
		if isTableCellOrRow(n) && !isHidden && !isInsideCodeTable(n) {
			continue
		}
		if isHidden && hasResponsiveShowClass(rules, attrValue(n, "class")) {
			continue
		}
		if n.Data == "a" && closestHeading(n) != nil {
			continue
		}
		if footnoteProtected[n] {
			continue
		}
		removeNode(n)
	}
}

func removePartialNodes(root *html.Node, rules *defuddleRuleSet, protectedAncestors, footnoteProtected map[*html.Node]bool) {
	candidates := cascadia.QueryAll(root, rules.testAttributes)
	marked := make(map[*html.Node]bool)
	var order []*html.Node

	for _, n := range candidates {
		if n.Parent == nil || marked[n] {
			continue
		}
		if protectedAncestors[n] {
			continue
		}
		tag := n.Data
		if tag == "code" || tag == "pre" || closestTag(n, "code", "pre") != nil {
			continue
		}
		if isTableCellOrRow(n) && !isInsideCodeTable(n) {
			continue
		}
		isHeading := len(tag) == 2 && tag[0] == 'h' && tag[1] >= '1' && tag[1] <= '6'
		className := rules.arbitraryClass.ReplaceAllString(attrValue(n, "class"), "")
		className = filterLayoutClassTokens(className)
		attrs := className
		if !isHeading {
			for _, attr := range defuddleTestAttributes {
				if attr == "class" || attr == "id" {
					continue
				}
				attrs += " " + attrValue(n, attr)
			}
		}
		attrs = strings.ToLower(strings.TrimSpace(attrs))

		skipID := isHeading
		if !skipID && isInlineElement(tag) && closestTag(n, "p") != nil {
			skipID = true
		}
		rawID := ""
		if !skipID {
			rawID = strings.ToLower(attrValue(n, "id"))
		}
		id := rawID
		if id != "" && isLevelSectionHeadingID(n, id) {
			id = ""
		}
		if attrs == "" && id == "" {
			continue
		}

		attrsMatch := attrs != "" && rules.matchSubstring(attrs)
		idHasDelimiter := id != "" && strings.ContainsAny(id, " \t\n\r_-:.")
		idMatch := false
		if id != "" {
			if idHasDelimiter {
				idMatch = rules.matchSubstring(id)
			} else {
				idMatch = rules.matchAnchored(id)
			}
		}
		if attrsMatch || idMatch {
			marked[n] = true
			order = append(order, n)
		}
	}

	// Screen-reader text is content, except known link annotations.
	annotations := cascadia.QueryAll(root, rules.screenReaderLinkText)
	annotationSet := make(map[*html.Node]bool, len(annotations))
	for _, a := range annotations {
		annotationSet[a] = true
	}
	for _, n := range annotations {
		if n.Parent == nil || marked[n] {
			continue
		}
		link := closestTag(n, "a")
		if link == nil || closestTag(n, "code", "pre") != nil {
			continue
		}
		if !rules.linkAnnotation.MatchString(strings.TrimSpace(nodeText(n))) {
			continue
		}
		if !hasVisibleText(link, annotationSet, marked) {
			continue
		}
		marked[n] = true
		order = append(order, n)
	}

	for _, n := range order {
		if n.Parent == nil {
			continue
		}
		if n.Data == "a" && closestHeading(n) != nil {
			continue
		}
		if footnoteProtected[n] {
			continue
		}
		if n.Data == "a" && hasClassToken(attrValue(n, "class"), "footnote-backref") && closestID(n, "footnotes") != nil {
			continue
		}
		if n.Data == "button" && (hasDescendantTag(n, "img") || hasDescendantTag(n, "picture") || hasDescendantTag(n, "video")) {
			parent := n.Parent
			for c := n.FirstChild; c != nil; {
				next := c.NextSibling
				if c.Type == html.ElementNode && (c.Data == "img" || c.Data == "picture" || c.Data == "video") {
					n.RemoveChild(c)
					parent.InsertBefore(c, n)
				}
				c = next
			}
			removeNode(n)
			continue
		}
		if n.Data == "button" && closestTag(n, "p", "li", "td", "th", "span", "h1", "h2", "h3", "h4", "h5", "h6") != nil {
			unwrapNode(n)
			continue
		}
		removeNode(n)
	}
}

// filterLayoutClassTokens drops framework layout utility tokens such as
// "grid-cols-sidebar-content" that describe page geometry rather than a
// noise widget; matching them would delete the main content wrapper.
func filterLayoutClassTokens(className string) string {
	fields := strings.Fields(className)
	if len(fields) == 0 {
		return className
	}
	kept := fields[:0]
	for _, token := range fields {
		lower := strings.ToLower(token)
		if strings.HasPrefix(lower, "grid-cols-") || strings.HasPrefix(lower, "grid-rows-") ||
			strings.HasPrefix(lower, "col-span-") || strings.HasPrefix(lower, "row-span-") ||
			strings.Contains(lower, ":grid-cols-") || strings.Contains(lower, ":col-span-") {
			continue
		}
		kept = append(kept, token)
	}
	return strings.Join(kept, " ")
}

func (r *defuddleRuleSet) matchSubstring(s string) bool {
	if r.ac.Match(s) {
		return true
	}
	for _, m := range r.regexMatchers {
		if m(s) {
			return true
		}
	}
	return false
}

func (r *defuddleRuleSet) matchAnchored(s string) bool {
	if _, ok := r.anchoredSet[s]; ok {
		return true
	}
	for _, re := range r.anchoredRegex {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

func hasVisibleText(n *html.Node, annotations, marked map[*html.Node]bool) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			if strings.TrimSpace(c.Data) != "" {
				return true
			}
			continue
		}
		if c.Type == html.ElementNode && !annotations[c] && !marked[c] && hasVisibleText(c, annotations, marked) {
			return true
		}
	}
	return false
}

func isTableCellOrRow(n *html.Node) bool {
	if n.Data != "tr" && n.Data != "td" && n.Data != "th" {
		return false
	}
	table := closestTag(n, "table")
	if table == nil {
		return false
	}
	for c := table.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode {
			continue
		}
		switch c.Data {
		case "caption", "thead":
			return true
		case "tr":
			if hasDirectChildTag(c, "th") {
				return true
			}
		case "tbody":
			for tr := c.FirstChild; tr != nil; tr = tr.NextSibling {
				if tr.Type == html.ElementNode && tr.Data == "tr" && hasDirectChildTag(tr, "th") {
					return true
				}
			}
		}
	}
	return false
}

func hasDirectChildTag(n *html.Node, tag string) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Data == tag {
			return true
		}
	}
	return false
}

func isInsideCodeTable(n *html.Node) bool {
	table := closestTag(n, "table")
	if table == nil {
		return false
	}
	return hasDescendantTag(table, "pre") || hasDescendantAttr(table, "data-wf-pre")
}

func isLevelSectionHeadingID(n *html.Node, id string) bool {
	if n.Data != "section" || id == "" {
		return false
	}
	if !getDefuddleRules().levelSectionID.MatchString(attrValue(n, "class")) {
		return false
	}
	if strings.HasPrefix(id, "sec-") {
		return true
	}
	var heading *html.Node
	for _, el := range allElements(n) {
		if len(el.Data) == 2 && el.Data[0] == 'h' && el.Data[1] >= '1' && el.Data[1] <= '6' {
			heading = el
			break
		}
	}
	if heading == nil {
		return false
	}
	text := strings.ToLower(nodeText(heading))
	var b strings.Builder
	prevDash := true
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	slug := strings.Trim(b.String(), "-")
	return slug != "" && (id == slug || strings.HasSuffix(slug, "-"+id))
}

func isInlineElement(tag string) bool {
	for _, t := range defuddleInlineElements {
		if t == tag {
			return true
		}
	}
	return false
}

func closestTag(n *html.Node, tags ...string) *html.Node {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Type != html.ElementNode {
			continue
		}
		for _, tag := range tags {
			if p.Data == tag {
				return p
			}
		}
	}
	return nil
}

func closestHeading(n *html.Node) *html.Node {
	for p := n; p != nil; p = p.Parent {
		if p.Type == html.ElementNode && len(p.Data) == 2 && p.Data[0] == 'h' && p.Data[1] >= '1' && p.Data[1] <= '6' {
			return p
		}
	}
	return nil
}

func closestID(n *html.Node, id string) *html.Node {
	for p := n; p != nil; p = p.Parent {
		if p.Type == html.ElementNode && attrValue(p, "id") == id {
			return p
		}
	}
	return nil
}

func attrValue(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func hasClassToken(className, token string) bool {
	for _, t := range strings.Fields(className) {
		if t == token {
			return true
		}
	}
	return false
}

func hasDescendantTag(n *html.Node, tag string) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			if c.Data == tag || hasDescendantTag(c, tag) {
				return true
			}
		}
	}
	return false
}

func hasDescendantAttr(n *html.Node, attr string) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			if attrValue(c, attr) != "" || hasDescendantAttr(c, attr) {
				return true
			}
		}
	}
	return false
}

func allElements(root *html.Node) []*html.Node {
	var out []*html.Node
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode {
				out = append(out, c)
			}
			walk(c)
		}
	}
	walk(root)
	return out
}

func collectProtectedPreAncestors(root *html.Node) map[*html.Node]bool {
	set := make(map[*html.Node]bool)
	for _, n := range allElements(root) {
		if attrValue(n, "data-wf-pre") == "" && n.Data != "pre" {
			continue
		}
		for p := n; p != nil; p = p.Parent {
			set[p] = true
		}
	}
	return set
}

func collectAncestorSet(root *html.Node, match func(*html.Node) bool) map[*html.Node]bool {
	set := make(map[*html.Node]bool)
	for _, n := range allElements(root) {
		if !match(n) {
			continue
		}
		for p := n; p != nil; p = p.Parent {
			set[p] = true
		}
	}
	return set
}

func removeNode(n *html.Node) {
	if n.Parent != nil {
		n.Parent.RemoveChild(n)
	}
}

func unwrapNode(n *html.Node) {
	if n.Parent == nil {
		return
	}
	parent := n.Parent
	for n.FirstChild != nil {
		c := n.FirstChild
		n.RemoveChild(c)
		parent.InsertBefore(c, n)
	}
	parent.RemoveChild(n)
}

func nodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			b.WriteString(node.Data)
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}
