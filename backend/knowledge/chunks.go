package knowledge

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

type Chunk struct {
	Heading, Body, Hash string
}

// A storage bound, independent of the tokenizer chosen for embeddings.
const maxRunes = 800

var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM))

// Split extracts one passage per top-level Markdown block. Headings supply
// context for subsequent blocks. Image labels survive, destinations do not.
func Split(title, summary, content string) []Chunk {
	var chunks []Chunk
	var headings [6]string
	emit := func(body string) {
		body = strings.TrimSpace(body)
		if body == "" {
			return
		}
		var path []string
		for _, h := range headings {
			if h != "" {
				path = append(path, h)
			}
		}
		heading := strings.Join(path, " / ")
		runes := []rune(body)
		for len(runes) > 0 {
			n := min(maxRunes, len(runes))
			if n < len(runes) {
				for i := n; i > n/2; i-- {
					if unicode.IsSpace(runes[i]) {
						n = i
						break
					}
				}
			}
			part := strings.TrimSpace(string(runes[:n]))
			runes = runes[n:]
			if part != "" {
				// Stable across reordering and edits to neighboring paragraphs.
				hash := sha256.Sum256([]byte(heading + "\x00" + part))
				chunks = append(chunks, Chunk{heading, part, fmt.Sprintf("%x", hash)})
			}
		}
	}
	emit(summary)
	source := []byte(content)
	doc := markdown.Parser().Parse(text.NewReader(source))
	pending := 0
	for node := doc.FirstChild(); node != nil; node = node.NextSibling() {
		body := blockText(node, source)
		if h, ok := node.(*ast.Heading); ok {
			if pending > 0 && h.Level <= pending {
				emit(headings[pending-1])
			}
			clear(headings[h.Level-1:])
			headings[h.Level-1] = body
			pending = h.Level
		} else if body != "" {
			emit(body)
			pending = 0
		}
	}
	if pending > 0 {
		emit(headings[pending-1])
	}
	if len(chunks) == 0 {
		emit(title)
	}
	return chunks
}

func blockText(node ast.Node, source []byte) string {
	var buf strings.Builder
	_ = ast.Walk(node, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			if n.Type() == ast.TypeBlock && (n.FirstChild() == nil || n.FirstChild().Type() == ast.TypeInline) {
				buf.WriteByte('\n')
			}
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.Text:
			buf.Write(v.Value(source))
			if v.SoftLineBreak() || v.HardLineBreak() {
				buf.WriteByte('\n')
			}
		case *ast.String:
			buf.Write(v.Value)
		case *ast.CodeBlock, *ast.FencedCodeBlock:
			buf.Write(n.Lines().Value(source))
		}
		return ast.WalkContinue, nil
	})
	return strings.TrimSpace(buf.String())
}
