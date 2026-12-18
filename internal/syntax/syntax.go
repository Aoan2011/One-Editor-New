// Package syntax highlights lines with the TextMate grammars bundled in
// textmate-go and exposes coarse semantic categories the theme maps to colors.
package syntax

import (
	"path/filepath"
	"strings"
	"time"

	textmate "github.com/eugenioenko/textmate-go"
	"github.com/eugenioenko/textmate-go/grammars"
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
	doc     *textmate.Document
	version int
	cache   map[int]cachedLine
}

type cachedLine struct {
	text  string
	spans []Span
}

var registry = textmate.NewRegistry(textmate.RegistryOptions{
	LoadGrammar: grammars.Load,
	HasGrammar:  grammars.Has,
})

var tokenizeOptions = textmate.TokenizeOptions{
	TimeLimit:    100 * time.Millisecond,
	MaxLineRunes: 20_000,
}

// ForPath selects the grammar registered for a file name, or nil when the
// format has no bundled grammar.
func ForPath(path string) *Highlighter {
	scope := grammars.ScopeForFilename(path)
	if scope == "" {
		return nil
	}
	return New(scope)
}

// ForLanguage selects a grammar by canonical language id or alias (for example
// "go" or "typescript").
func ForLanguage(lang string) *Highlighter {
	if info, ok := grammars.InfoForID(strings.ToLower(lang)); ok {
		return New(info.ScopeName)
	}
	if info, ok := grammars.InfoForAlias(strings.ToLower(lang)); ok {
		return New(info.ScopeName)
	}
	if info, ok := grammars.InfoForFilename("x." + strings.ToLower(lang)); ok {
		return New(info.ScopeName)
	}
	return nil
}

// New loads the grammar for a TextMate scope name.
func New(scope string) *Highlighter {
	if scope == "" {
		return nil
	}
	g, err := registry.LoadGrammar(scope)
	if err != nil || g == nil {
		return nil
	}
	lang := "text"
	if info, ok := grammars.InfoForScope(scope); ok {
		if info.ID != "" {
			lang = info.ID
		} else if info.DisplayName != "" {
			lang = strings.ToLower(info.DisplayName)
		}
	}
	return &Highlighter{
		scope: scope,
		lang:  lang,
		doc:   textmate.NewDocument(g, textmate.DocumentOptions{TokenizeOptions: tokenizeOptions}),
		cache: map[int]cachedLine{},
	}
}

// Language returns the short language id shown in the status line.
func (h *Highlighter) Language() string {
	if h == nil {
		return "text"
	}
	return h.lang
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
	if h == nil || h.version == version {
		return
	}
	h.doc.SetLines(lines)
	h.version = version
}

// LanguageForPath returns a display language for the status line even when no
// grammar is available.
func LanguageForPath(path string) string {
	if h := ForPath(path); h != nil {
		return h.Language()
	}
	ext := strings.TrimPrefix(filepath.Ext(path), ".")
	if len(ext) > 0 && len(ext) <= 8 {
		return strings.ToLower(ext)
	}
	return "text"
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
