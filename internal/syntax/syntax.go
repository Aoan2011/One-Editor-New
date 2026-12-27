// Package syntax highlights lines with the TextMate grammars bundled in
// textmate-go and exposes coarse semantic categories the theme maps to colors.
package syntax

import (
	"time"

	textmate "github.com/eugenioenko/textmate-go"
)

// Span is a rune range [Start, End) on one line carrying a token category.
type Span struct {
	Start, End int
	Cat        textmate.TokenCategory
}

// Highlighter tokenizes the lines of one buffer with one grammar.
type Highlighter struct {
	scope   string
	lang    string
	name    string
	doc     *textmate.Document
	version int
	synced  bool
	cache   map[int]cachedLine
}

type cachedLine struct {
	text  string
	spans []Span
}

var tokenizeOptions = textmate.TokenizeOptions{
	TimeLimit:    100 * time.Millisecond,
	MaxLineRunes: 20_000,
}

// ForPath selects the grammar registered for a file name, or nil when the
// format has no bundled grammar.
func ForPath(path string) *Highlighter {
	return DefaultRegistry().ForPath(path)
}

// ForLanguage selects a grammar by canonical language id or alias (for example
// "go" or "typescript").
func ForLanguage(lang string) *Highlighter {
	return DefaultRegistry().ForLanguage(lang)
}

// New loads the grammar for a TextMate scope name.
func New(scope string) *Highlighter {
	return DefaultRegistry().ForScope(scope)
}

// Language returns the short language id shown in the status line.
func (h *Highlighter) Language() string {
	if h == nil {
		return "text"
	}
	return h.lang
}

// ID returns the canonical language id of the grammar (same as Language).
func (h *Highlighter) ID() string { return h.Language() }

// Name returns the grammar's display name (for example "Go" or "Just").
func (h *Highlighter) Name() string {
	if h == nil {
		return "Plain Text"
	}
	if h.name != "" {
		return h.name
	}
	return displayNameForID(h.lang)
}

// Scope returns the TextMate scope name.
func (h *Highlighter) Scope() string {
	if h == nil {
		return ""
	}
	return h.scope
}

// Sync hands the current buffer lines to the tokenizer when version changed.
func (h *Highlighter) Sync(lines []string, version int) {
	if h == nil || (h.synced && h.version == version) {
		return
	}
	h.doc.SetLines(lines)
	h.version = version
	h.synced = true
}

// LanguageForPath returns a display language for the status line even when no
// grammar is available.
func LanguageForPath(path string) string {
	return DefaultRegistry().LanguageForPath(path)
}

// Spans returns the highlighted spans of line index. line must be the text of
// that line; unchanged lines reuse the previous result.
func (h *Highlighter) Spans(index int, line string) []Span {
	if h == nil {
		return nil
	}
	if c, ok := h.cache[index]; ok && c.text == line {
		return c.spans
	}
	res, ok := h.doc.Line(index)
	if !ok || len(res.Tokens) == 0 {
		h.cache[index] = cachedLine{text: line}
		return nil
	}
	spans := make([]Span, 0, len(res.Tokens))
	for _, tok := range res.Tokens {
		cat := textmate.ClassifyScopes(tok.Scopes)
		if cat == textmate.TokenCategoryPlain || tok.End <= tok.Start {
			continue
		}
		if n := len(spans); n > 0 && spans[n-1].End == tok.Start && spans[n-1].Cat == cat {
			spans[n-1].End = tok.End
			continue
		}
		spans = append(spans, Span{Start: tok.Start, End: tok.End, Cat: cat})
	}
	h.cache[index] = cachedLine{text: line, spans: spans}
	return spans
}
