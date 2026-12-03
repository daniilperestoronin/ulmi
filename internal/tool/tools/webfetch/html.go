package webfetch

import (
	"strings"

	"golang.org/x/net/html"
)

// htmlToText strips scripts/styles and returns visible text.
func htmlToText(src string) string {
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		return strings.TrimSpace(src)
	}
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch strings.ToLower(n.Data) {
			case "script", "style", "noscript", "iframe", "object", "embed", "svg":
				return
			}
		}
		if n.Type == html.TextNode {
			t := strings.TrimSpace(n.Data)
			if t != "" {
				if b.Len() > 0 {
					b.WriteByte(' ')
				}
				b.WriteString(t)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return strings.TrimSpace(b.String())
}

// htmlToMarkdown converts a subset of HTML to markdown (good-enough, not turndown).
func htmlToMarkdown(src string) string { //nolint:cyclop,funlen // HTML node kinds mapped to markdown
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		return htmlToText(src)
	}
	var b strings.Builder
	var walk func(*html.Node, int)
	walk = func(n *html.Node, listDepth int) {
		if n.Type == html.ElementNode {
			tag := strings.ToLower(n.Data)
			switch tag {
			case "script", "style", "noscript", "iframe", "object", "embed", "svg", "head", "meta", "link":
				return
			case "h1", "h2", "h3", "h4", "h5", "h6":
				level := int(tag[1] - '0')
				writeBlock(&b)
				b.WriteString(strings.Repeat("#", level))
				b.WriteByte(' ')
				writeInlineChildren(&b, n)
				b.WriteByte('\n')
				return
			case "p":
				writeBlock(&b)
				writeInlineChildren(&b, n)
				b.WriteByte('\n')
				return
			case "br":
				b.WriteByte('\n')
				return
			case "hr":
				writeBlock(&b)
				b.WriteString("---\n")
				return
			case "li":
				writeBlock(&b)
				b.WriteString(strings.Repeat("  ", listDepth))
				b.WriteString("- ")
				writeInlineChildren(&b, n)
				b.WriteByte('\n')
				return
			case "ul", "ol":
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					walk(c, listDepth+1)
				}
				return
			case "pre":
				writeBlock(&b)
				b.WriteString("```\n")
				b.WriteString(collectText(n))
				if !strings.HasSuffix(b.String(), "\n") {
					b.WriteByte('\n')
				}
				b.WriteString("```\n")
				return
			case "code":
				// Handled in inline writer when parent is not pre.
			case "a":
				// Handled in inline writer.
			case "blockquote":
				writeBlock(&b)
				text := strings.TrimSpace(collectText(n))
				for _, line := range strings.Split(text, "\n") {
					b.WriteString("> ")
					b.WriteString(strings.TrimSpace(line))
					b.WriteByte('\n')
				}
				return
			}
		}
		if n.Type == html.TextNode && n.Parent != nil {
			parent := strings.ToLower(n.Parent.Data)
			if isFlowParent(parent) {
				t := strings.TrimSpace(n.Data)
				if t != "" {
					writeBlock(&b)
					b.WriteString(t)
					b.WriteByte('\n')
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, listDepth)
		}
	}
	walk(doc, -1)
	return strings.TrimSpace(b.String())
}

func writeBlock(b *strings.Builder) {
	if b.Len() == 0 {
		return
	}
	s := b.String()
	if !strings.HasSuffix(s, "\n") {
		b.WriteByte('\n')
	}
	if !strings.HasSuffix(b.String(), "\n\n") {
		b.WriteByte('\n')
	}
}

func writeInlineChildren(b *strings.Builder, n *html.Node) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		writeInline(b, c)
	}
}

func writeInline(b *strings.Builder, n *html.Node) {
	switch n.Type {
	case html.TextNode:
		b.WriteString(strings.ReplaceAll(n.Data, "\n", " "))
	case html.ElementNode:
		tag := strings.ToLower(n.Data)
		switch tag {
		case "script", "style":
			return
		case "br":
			b.WriteByte('\n')
		case "strong", "b":
			b.WriteString("**")
			writeInlineChildren(b, n)
			b.WriteString("**")
		case "em", "i":
			b.WriteByte('*')
			writeInlineChildren(b, n)
			b.WriteByte('*')
		case "code":
			b.WriteByte('`')
			b.WriteString(collectText(n))
			b.WriteByte('`')
		case "a":
			href := attr(n, "href")
			var label strings.Builder
			writeInlineChildren(&label, n)
			text := strings.TrimSpace(label.String())
			if text == "" {
				text = href
			}
			if href != "" {
				b.WriteByte('[')
				b.WriteString(text)
				b.WriteString("](")
				b.WriteString(href)
				b.WriteByte(')')
			} else {
				b.WriteString(text)
			}
		default:
			writeInlineChildren(b, n)
		}
	}
}

func collectText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func isFlowParent(tag string) bool {
	switch tag {
	case "body", "div", "section", "article", "main":
		return true
	default:
		return false
	}
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}
