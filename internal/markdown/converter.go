package markdown

import (
	"bytes"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// Document holds the converted Markdown payload and token-efficiency telemetry.
type Document struct {
	Title          string
	Description    string
	Markdown       string
	OriginalBytes  int
	MarkdownBytes  int
	SavingsPercent float64
	EstTokensSaved int
}

var (
	multiNewlineRe = regexp.MustCompile(`\n{3,}`)
	multiSpaceRe   = regexp.MustCompile(`[ \t]{2,}`)
)

var skipTags = map[string]bool{
	"script":   true,
	"style":    true,
	"noscript": true,
	"iframe":   true,
	"svg":      true,
	"canvas":   true,
	"nav":      true,
	"footer":   true,
	"aside":    true,
	"form":     true,
	"button":   true,
	"template": true,
	"head":     true,
	"object":   true,
	"embed":    true,
}

var noiseClassTokens = []string{
	"cookie-banner",
	"cookie-consent",
	"cookie-notice",
	"onetrust",
	"consent-banner",
	"gdpr-banner",
}

// ConvertHTML transforms raw HTML5 into clean, LLM-ready Markdown while stripping
// navigation, scripts, styles, and boilerplate noise.
func ConvertHTML(htmlBytes []byte, baseURLStr string) (*Document, error) {
	docNode, err := html.Parse(bytes.NewReader(htmlBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to parse HTML: %w", err)
	}

	var baseURL *url.URL
	if strings.TrimSpace(baseURLStr) != "" {
		baseURL, _ = url.Parse(baseURLStr)
	}

	title, desc := extractMetadata(docNode)
	root := selectContentRoot(docNode)

	var sb strings.Builder
	ctx := &renderCtx{
		baseURL: baseURL,
	}
	renderNode(&sb, root, ctx)

	md := normalizeMarkdown(sb.String())

	// Prepend H1 title if metadata title exists and output lacks a top-level heading
	if title != "" && !strings.HasPrefix(md, "# ") {
		if md != "" {
			md = "# " + title + "\n\n" + md
		} else {
			md = "# " + title + "\n"
		}
	}

	if title == "" {
		title = extractFirstHeading(md)
	}

	origLen := len(htmlBytes)
	mdLen := len(md)
	var savingsPct float64
	var estTokensSaved int
	if origLen > 0 && mdLen < origLen {
		diff := origLen - mdLen
		savingsPct = (float64(diff) / float64(origLen)) * 100.0
		estTokensSaved = diff / 4
	}

	return &Document{
		Title:          strings.TrimSpace(title),
		Description:    strings.TrimSpace(desc),
		Markdown:       md,
		OriginalBytes:  origLen,
		MarkdownBytes:  mdLen,
		SavingsPercent: savingsPct,
		EstTokensSaved: estTokensSaved,
	}, nil
}

type renderCtx struct {
	baseURL    *url.URL
	inPre      bool
	listDepth  int
	orderedIdx []int
}

func extractMetadata(n *html.Node) (title string, description string) {
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode {
			tag := strings.ToLower(node.Data)
			if tag == "title" && title == "" {
				title = strings.TrimSpace(collectText(node))
			}
			if tag == "meta" && description == "" {
				name := strings.ToLower(getAttr(node, "name"))
				prop := strings.ToLower(getAttr(node, "property"))
				if name == "description" || prop == "og:description" {
					description = strings.TrimSpace(getAttr(node, "content"))
				}
			}
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return title, description
}

func selectContentRoot(doc *html.Node) *html.Node {
	if mainNode := findFirstElement(doc, "main"); mainNode != nil && len(strings.TrimSpace(collectText(mainNode))) > 40 {
		return mainNode
	}
	if articleNode := findFirstElement(doc, "article"); articleNode != nil && len(strings.TrimSpace(collectText(articleNode))) > 40 {
		return articleNode
	}
	if bodyNode := findFirstElement(doc, "body"); bodyNode != nil {
		return bodyNode
	}
	return doc
}

func findFirstElement(n *html.Node, tag string) *html.Node {
	if n.Type == html.ElementNode && strings.ToLower(n.Data) == tag {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findFirstElement(c, tag); found != nil {
			return found
		}
	}
	return nil
}

func isNoiseElement(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return false
	}
	tag := strings.ToLower(n.Data)
	if skipTags[tag] {
		return true
	}
	if strings.EqualFold(getAttr(n, "aria-hidden"), "true") {
		return true
	}
	role := strings.ToLower(getAttr(n, "role"))
	if role == "navigation" || role == "banner" || role == "contentinfo" || role == "dialog" {
		return true
	}
	idClass := strings.ToLower(getAttr(n, "id") + " " + getAttr(n, "class"))
	for _, token := range noiseClassTokens {
		if strings.Contains(idClass, token) {
			return true
		}
	}
	return false
}

func renderNode(sb *strings.Builder, n *html.Node, ctx *renderCtx) {
	if n == nil {
		return
	}

	switch n.Type {
	case html.TextNode:
		if ctx.inPre {
			sb.WriteString(n.Data)
			return
		}
		text := collapseWhitespace(n.Data)
		if text != "" {
			sb.WriteString(text)
		}
		return

	case html.ElementNode:
		if isNoiseElement(n) {
			return
		}
		tag := strings.ToLower(n.Data)
		switch tag {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			level := int(tag[1] - '0')
			headingText := strings.TrimSpace(collapseWhitespace(collectText(n)))
			if headingText != "" {
				sb.WriteString("\n\n")
				sb.WriteString(strings.Repeat("#", level))
				sb.WriteString(" ")
				sb.WriteString(headingText)
				sb.WriteString("\n\n")
			}
			return

		case "p":
			var inner strings.Builder
			renderChildren(&inner, n, ctx)
			trimmed := strings.TrimSpace(inner.String())
			if trimmed != "" {
				sb.WriteString("\n\n")
				sb.WriteString(trimmed)
				sb.WriteString("\n\n")
			}
			return

		case "br":
			sb.WriteString("\n")
			return

		case "hr":
			sb.WriteString("\n\n---\n\n")
			return

		case "strong", "b":
			var inner strings.Builder
			renderChildren(&inner, n, ctx)
			trimmed := strings.TrimSpace(inner.String())
			if trimmed != "" {
				sb.WriteString("**" + trimmed + "**")
			}
			return

		case "em", "i":
			var inner strings.Builder
			renderChildren(&inner, n, ctx)
			trimmed := strings.TrimSpace(inner.String())
			if trimmed != "" {
				sb.WriteString("*" + trimmed + "*")
			}
			return

		case "code":
			if ctx.inPre {
				renderChildren(sb, n, ctx)
				return
			}
			text := strings.TrimSpace(collectText(n))
			if text != "" {
				sb.WriteString("`" + text + "`")
			}
			return

		case "pre":
			prevPre := ctx.inPre
			ctx.inPre = true
			var codeBuf strings.Builder
			renderChildren(&codeBuf, n, ctx)
			ctx.inPre = prevPre
			codeStr := strings.Trim(codeBuf.String(), "\n")
			if codeStr != "" {
				sb.WriteString("\n\n```\n")
				sb.WriteString(codeStr)
				sb.WriteString("\n```\n\n")
			}
			return

		case "blockquote":
			var inner strings.Builder
			renderChildren(&inner, n, ctx)
			lines := strings.Split(strings.TrimSpace(inner.String()), "\n")
			if len(lines) > 0 {
				sb.WriteString("\n\n")
				for _, line := range lines {
					line = strings.TrimSpace(line)
					if line != "" {
						sb.WriteString("> " + line + "\n")
					}
				}
				sb.WriteString("\n")
			}
			return

		case "a":
			href := strings.TrimSpace(getAttr(n, "href"))
			var inner strings.Builder
			renderChildren(&inner, n, ctx)
			label := strings.TrimSpace(inner.String())
			if label == "" {
				return
			}
			resolved := resolveLink(href, ctx.baseURL)
			if resolved == "" || strings.HasPrefix(strings.ToLower(resolved), "javascript:") {
				sb.WriteString(label)
				return
			}
			sb.WriteString(fmt.Sprintf("[%s](%s)", label, resolved))
			return

		case "ul":
			ctx.listDepth++
			ctx.orderedIdx = append(ctx.orderedIdx, 0)
			sb.WriteString("\n")
			renderChildren(sb, n, ctx)
			sb.WriteString("\n")
			ctx.orderedIdx = ctx.orderedIdx[:len(ctx.orderedIdx)-1]
			ctx.listDepth--
			return

		case "ol":
			ctx.listDepth++
			ctx.orderedIdx = append(ctx.orderedIdx, 1)
			sb.WriteString("\n")
			renderChildren(sb, n, ctx)
			sb.WriteString("\n")
			ctx.orderedIdx = ctx.orderedIdx[:len(ctx.orderedIdx)-1]
			ctx.listDepth--
			return

		case "li":
			indent := ""
			if ctx.listDepth > 1 {
				indent = strings.Repeat("  ", ctx.listDepth-1)
			}
			prefix := "- "
			if len(ctx.orderedIdx) > 0 && ctx.orderedIdx[len(ctx.orderedIdx)-1] > 0 {
				idx := ctx.orderedIdx[len(ctx.orderedIdx)-1]
				prefix = fmt.Sprintf("%d. ", idx)
				ctx.orderedIdx[len(ctx.orderedIdx)-1] = idx + 1
			}
			var inner strings.Builder
			renderChildren(&inner, n, ctx)
			itemText := strings.TrimSpace(inner.String())
			if itemText != "" {
				sb.WriteString(indent + prefix + itemText + "\n")
			}
			return

		case "table":
			renderTable(sb, n, ctx)
			return

		case "div", "section", "article", "header", "main":
			sb.WriteString("\n")
			renderChildren(sb, n, ctx)
			sb.WriteString("\n")
			return
		}
	}

	renderChildren(sb, n, ctx)
}

func renderChildren(sb *strings.Builder, n *html.Node, ctx *renderCtx) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		renderNode(sb, c, ctx)
	}
}

func renderTable(sb *strings.Builder, table *html.Node, ctx *renderCtx) {
	var rows [][]string
	var collectRows func(*html.Node)
	collectRows = func(n *html.Node) {
		if n.Type == html.ElementNode && strings.ToLower(n.Data) == "tr" {
			var row []string
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == html.ElementNode {
					cellTag := strings.ToLower(c.Data)
					if cellTag == "th" || cellTag == "td" {
						var cellBuf strings.Builder
						renderChildren(&cellBuf, c, ctx)
						cellText := strings.ReplaceAll(strings.TrimSpace(collapseWhitespace(cellBuf.String())), "|", "\\|")
						row = append(row, cellText)
					}
				}
			}
			if len(row) > 0 {
				rows = append(rows, row)
			}
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			collectRows(c)
		}
	}
	collectRows(table)

	if len(rows) == 0 {
		return
	}

	colCount := 0
	for _, r := range rows {
		if len(r) > colCount {
			colCount = len(r)
		}
	}
	if colCount == 0 {
		return
	}

	sb.WriteString("\n\n")
	for i, r := range rows {
		for len(r) < colCount {
			r = append(r, "")
		}
		sb.WriteString("| " + strings.Join(r, " | ") + " |\n")
		if i == 0 {
			seps := make([]string, colCount)
			for j := range seps {
				seps[j] = "---"
			}
			sb.WriteString("| " + strings.Join(seps, " | ") + " |\n")
		}
	}
	sb.WriteString("\n")
}

func resolveLink(href string, base *url.URL) string {
	if href == "" || strings.HasPrefix(href, "#") {
		return ""
	}
	parsed, err := url.Parse(href)
	if err != nil {
		return ""
	}
	if base != nil {
		return base.ResolveReference(parsed).String()
	}
	return parsed.String()
}

func getAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

func collectText(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	if n.Type == html.ElementNode && skipTags[strings.ToLower(n.Data)] {
		return ""
	}
	var sb strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		sb.WriteString(collectText(c))
	}
	return sb.String()
}

func collapseWhitespace(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	return multiSpaceRe.ReplaceAllString(s, " ")
}

func normalizeMarkdown(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}
	cleaned := strings.Join(lines, "\n")
	cleaned = multiNewlineRe.ReplaceAllString(cleaned, "\n\n")
	cleaned = strings.TrimSpace(cleaned)
	if cleaned != "" {
		cleaned += "\n"
	}
	return cleaned
}

func extractFirstHeading(md string) string {
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
		}
	}
	return ""
}
