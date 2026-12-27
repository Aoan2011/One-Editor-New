package syntax

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	textmate "github.com/eugenioenko/textmate-go"
	"github.com/eugenioenko/textmate-go/grammars"
)

// justGrammar is a small supplementary TextMate grammar bundled on top of the
// textmate-go set so Justfiles get highlighting out of the box.
//
//go:embed grammars/just.tmLanguage.json
var justGrammar []byte

// Grammar describes one language grammar known to a Registry. ID is the
// canonical language id used by the language mode picker and LSP clients.
type Grammar struct {
	ID        string
	Name      string
	Scope     string
	Aliases   []string
	FileTypes []string
	// External is true for grammars loaded from editor.grammars or a plugin.
	External bool
	// Plugin names the plugin that contributed the grammar, if any.
	Plugin string
}

// ExternalGrammar declares a TextMate grammar JSON file loaded from settings
// (editor.grammars) or installed by a plugin. Path may be absolute or relative
// to the workspace root; Scope is optional and must match the grammar's own
// scopeName when set.
type ExternalGrammar struct {
	Path      string
	Language  string
	Scope     string
	FileTypes []string
	Aliases   []string
	Plugin    string
}

// Registry resolves languages and grammars from the bundled TextMate set plus
// optional external grammar files. External grammars override bundled ones
// with the same language id or scope name; later entries win over earlier
// ones. A Registry is safe for concurrent use after NewRegistry returns.
type Registry struct {
	tm *textmate.Registry

	langs   []Grammar
	byID    map[string]*Grammar
	byAlias map[string]*Grammar
	byScope map[string]*Grammar
	byName  map[string]*Grammar
	byExt   map[string]*Grammar

	externalRaw map[string]*textmate.RawGrammar
	supp        map[string]*textmate.RawGrammar
	warnings    []string
}

var (
	suppOnce sync.Once
	suppRaw  map[string]*textmate.RawGrammar
	suppList []Grammar
)

func supplementary() (map[string]*textmate.RawGrammar, []Grammar) {
	suppOnce.Do(func() {
		suppRaw = map[string]*textmate.RawGrammar{}
		raw, err := textmate.ParseRawGrammar(justGrammar)
		if err != nil || raw == nil || raw.ScopeName == "" {
			return
		}
		suppRaw[raw.ScopeName] = raw
		suppList = []Grammar{{
			ID:        "just",
			Name:      "Just",
			Scope:     raw.ScopeName,
			Aliases:   []string{"justfile"},
			FileTypes: append([]string(nil), raw.FileTypes...),
		}}
	})
	return suppRaw, suppList
}

// NewRegistry builds a registry from the bundled grammars plus externals.
// Invalid external entries are skipped and recorded in Warnings instead of
// failing the whole registry.
func NewRegistry(externals []ExternalGrammar) *Registry {
	r := &Registry{
		externalRaw: map[string]*textmate.RawGrammar{},
	}
	suppMap, suppGrammars := supplementary()
	r.supp = suppMap
	for _, info := range grammars.Infos() {
		r.langs = append(r.langs, Grammar{
			ID:        info.ID,
			Name:      info.DisplayName,
			Scope:     info.ScopeName,
			Aliases:   append([]string(nil), info.Aliases...),
			FileTypes: append([]string(nil), info.FileTypes...),
		})
	}
	for _, g := range suppGrammars {
		r.replaceLanguage(g)
	}
	for i, spec := range externals {
		r.addExternal(i, spec)
	}
	r.rebuild()
	r.tm = textmate.NewRegistry(textmate.RegistryOptions{
		LoadGrammar: r.loadRaw,
		HasGrammar:  r.hasRaw,
	})
	return r
}

func (r *Registry) addExternal(idx int, spec ExternalGrammar) {
	label := strings.TrimSpace(spec.Path)
	if label == "" {
		label = fmt.Sprintf("entry %d", idx+1)
	}
	warn := func(format string, args ...any) {
		r.warnings = append(r.warnings, fmt.Sprintf("grammar %s: %s", label, fmt.Sprintf(format, args...)))
	}
	if strings.TrimSpace(spec.Path) == "" {
		warn("missing path")
		return
	}
	data, err := os.ReadFile(spec.Path)
	if err != nil {
		warn("cannot read file: %v", err)
		return
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		warn("unsupported grammar format (only JSON TextMate grammars are supported)")
		return
	}
	raw, err := textmate.ParseRawGrammar(trimmed)
	if err != nil {
		warn("invalid grammar: %v", err)
		return
	}
	if raw.ScopeName == "" {
		warn("grammar has no scopeName")
		return
	}
	if spec.Scope != "" && spec.Scope != raw.ScopeName {
		warn("scope %q ignored, using grammar scope %q", spec.Scope, raw.ScopeName)
	}
	scope := raw.ScopeName
	id := strings.ToLower(strings.TrimSpace(spec.Language))
	if id == "" {
		id = languageIDFromPath(spec.Path, scope)
	}
	name := strings.TrimSpace(raw.Name)
	if name == "" {
		name = displayNameForID(id)
	}
	fileTypes := spec.FileTypes
	if len(fileTypes) == 0 {
		fileTypes = raw.FileTypes
	}
	g := Grammar{
		ID:        id,
		Name:      name,
		Scope:     scope,
		Aliases:   append([]string(nil), spec.Aliases...),
		FileTypes: append([]string(nil), fileTypes...),
		External:  true,
		Plugin:    spec.Plugin,
	}
	r.externalRaw[scope] = raw
	r.replaceLanguage(g)
}

// replaceLanguage removes any bundled or earlier external grammar sharing g's
// id or scope and appends g. Missing file types and aliases are inherited from
// the replaced grammar with the same id so overrides keep file detection.
func (r *Registry) replaceLanguage(g Grammar) {
	var old *Grammar
	for i := range r.langs {
		if r.langs[i].ID == g.ID || r.langs[i].Scope == g.Scope {
			cp := r.langs[i]
			old = &cp
			if cp.ID == g.ID {
				break
			}
		}
	}
	if old != nil {
		if len(g.FileTypes) == 0 {
			g.FileTypes = append([]string(nil), old.FileTypes...)
		}
		if len(g.Aliases) == 0 {
			g.Aliases = append([]string(nil), old.Aliases...)
		}
	}
	if len(g.FileTypes) == 0 && g.ID != "" {
		// A grammar without declared file types still matches its language id
		// as a bare extension (for example "good" -> notes.good).
		g.FileTypes = []string{g.ID}
	}
	out := r.langs[:0]
	for _, x := range r.langs {
		if x.ID == g.ID || x.Scope == g.Scope {
			continue
		}
		out = append(out, x)
	}
	r.langs = append(out, g)
}

func (r *Registry) rebuild() {
	sort.SliceStable(r.langs, func(i, j int) bool {
		return strings.ToLower(r.langs[i].ID) < strings.ToLower(r.langs[j].ID)
	})
	r.byID = map[string]*Grammar{}
	r.byAlias = map[string]*Grammar{}
	r.byScope = map[string]*Grammar{}
	r.byName = map[string]*Grammar{}
	r.byExt = map[string]*Grammar{}
	for i := range r.langs {
		g := &r.langs[i]
		r.byID[strings.ToLower(g.ID)] = g
		r.byScope[g.Scope] = g
		for _, a := range g.Aliases {
			if a = strings.ToLower(strings.TrimSpace(a)); a != "" {
				setGrammar(r.byAlias, a, g)
			}
		}
		for _, ft := range g.FileTypes {
			r.indexFileType(g, ft)
		}
	}
}

// setGrammar records g under key, letting external grammars override bundled
// ones.
func setGrammar(m map[string]*Grammar, key string, g *Grammar) {
	if cur := m[key]; cur == nil || g.External {
		m[key] = g
	}
}

func (r *Registry) indexFileType(g *Grammar, ft string) {
	ft = strings.TrimSpace(ft)
	if ft == "" {
		return
	}
	low := strings.ToLower(ft)
	if strings.HasPrefix(low, "*.") {
		ext := strings.TrimPrefix(low, "*.")
		if ext != "" && !strings.Contains(ext, "*") {
			setGrammar(r.byExt, ext, g)
		}
		return
	}
	setGrammar(r.byName, low, g)
	ext := strings.TrimPrefix(low, ".")
	if ext != "" && !strings.ContainsAny(ext, "*/\\") {
		setGrammar(r.byExt, ext, g)
	}
}

func (r *Registry) loadRaw(scope string) (*textmate.RawGrammar, error) {
	if raw, ok := r.externalRaw[scope]; ok {
		return raw, nil
	}
	if raw, ok := r.supp[scope]; ok {
		return raw, nil
	}
	return grammars.Load(scope)
}

func (r *Registry) hasRaw(scope string) bool {
	if _, ok := r.externalRaw[scope]; ok {
		return true
	}
	if _, ok := r.supp[scope]; ok {
		return true
	}
	return grammars.Has(scope)
}

// Languages returns every known language sorted by id (bundled first, external
// grammars merged in).
func (r *Registry) Languages() []Grammar {
	out := make([]Grammar, len(r.langs))
	for i, g := range r.langs {
		out[i] = cloneGrammar(g)
	}
	return out
}

// Warnings returns human readable problems found while loading external
// grammars, in configuration order.
func (r *Registry) Warnings() []string {
	return append([]string(nil), r.warnings...)
}

func cloneGrammar(g Grammar) Grammar {
	g.Aliases = append([]string(nil), g.Aliases...)
	g.FileTypes = append([]string(nil), g.FileTypes...)
	return g
}

// GrammarForLanguage finds a grammar by canonical id, alias, or bare file
// extension. "plaintext" and "text" select no grammar.
func (r *Registry) GrammarForLanguage(lang string) (Grammar, bool) {
	key := strings.ToLower(strings.TrimSpace(lang))
	if key == "" || key == "plaintext" || key == "text" || key == "plain" {
		return Grammar{}, false
	}
	if g := r.byID[key]; g != nil {
		return cloneGrammar(*g), true
	}
	if g := r.byAlias[key]; g != nil {
		return cloneGrammar(*g), true
	}
	if g := r.byExt[strings.TrimPrefix(key, ".")]; g != nil {
		return cloneGrammar(*g), true
	}
	return Grammar{}, false
}

// GrammarForPath detects the grammar for a file name: exact conventional
// names first, then extensions (including compound suffixes), then the
// textmate-go filename table.
func (r *Registry) GrammarForPath(path string) (Grammar, bool) {
	base := strings.ToLower(filepath.Base(path))
	if base == "" || base == "." || base == string(filepath.Separator) {
		return Grammar{}, false
	}
	if g := r.byName[base]; g != nil {
		return cloneGrammar(*g), true
	}
	trimmed := strings.TrimPrefix(base, ".")
	for trimmed != "" {
		if g := r.byExt[trimmed]; g != nil {
			return cloneGrammar(*g), true
		}
		dot := strings.IndexByte(trimmed, '.')
		if dot < 0 {
			break
		}
		trimmed = trimmed[dot+1:]
	}
	if scope := grammars.ScopeForFilename(path); scope != "" {
		if g := r.byScope[scope]; g != nil {
			return cloneGrammar(*g), true
		}
	}
	return Grammar{}, false
}

// ForPath selects a highlighter for path, or nil when no grammar matches.
func (r *Registry) ForPath(path string) *Highlighter {
	g, ok := r.GrammarForPath(path)
	if !ok {
		return nil
	}
	return r.newHighlighter(g.Scope, g.ID, g.Name)
}

// ForLanguage selects a highlighter by language id, alias or extension, or nil
// when the language has no grammar.
func (r *Registry) ForLanguage(lang string) *Highlighter {
	g, ok := r.GrammarForLanguage(lang)
	if !ok {
		return nil
	}
	return r.newHighlighter(g.Scope, g.ID, g.Name)
}

// ForScope selects a highlighter by TextMate scope name.
func (r *Registry) ForScope(scope string) *Highlighter {
	if scope == "" {
		return nil
	}
	if g := r.byScope[scope]; g != nil {
		return r.newHighlighter(g.Scope, g.ID, g.Name)
	}
	return nil
}

// LanguageForPath returns a display language id for the status line even when
// no grammar is available.
func (r *Registry) LanguageForPath(path string) string {
	if g, ok := r.GrammarForPath(path); ok {
		return g.ID
	}
	ext := strings.TrimPrefix(filepath.Ext(path), ".")
	if len(ext) > 0 && len(ext) <= 8 {
		return strings.ToLower(ext)
	}
	return "text"
}

func (r *Registry) newHighlighter(scope, id, name string) *Highlighter {
	if scope == "" {
		return nil
	}
	g, err := r.tm.LoadGrammar(scope)
	if err != nil || g == nil {
		return nil
	}
	if id == "" {
		if info, ok := grammars.InfoForScope(scope); ok {
			id = info.ID
		}
	}
	if id == "" {
		id = "text"
	}
	return &Highlighter{
		scope: scope,
		lang:  id,
		name:  name,
		doc:   textmate.NewDocument(g, textmate.DocumentOptions{TokenizeOptions: tokenizeOptions}),
		cache: map[int]cachedLine{},
	}
}

func languageIDFromPath(path, scope string) string {
	base := strings.ToLower(filepath.Base(path))
	for _, suffix := range []string{".tmlanguage.json", ".tmlanguage", ".json"} {
		if strings.HasSuffix(base, suffix) {
			base = strings.TrimSuffix(base, suffix)
			break
		}
	}
	base = strings.TrimSpace(base)
	if base != "" {
		return base
	}
	if i := strings.LastIndex(scope, "."); i >= 0 && i+1 < len(scope) {
		return strings.ToLower(scope[i+1:])
	}
	return strings.ToLower(scope)
}

func displayNameForID(id string) string {
	if id == "" {
		return "Text"
	}
	return strings.ToUpper(id[:1]) + id[1:]
}

var (
	defaultRegistryOnce sync.Once
	defaultRegistry     *Registry
)

// DefaultRegistry returns the bundled grammar registry (no external grammars).
func DefaultRegistry() *Registry {
	defaultRegistryOnce.Do(func() {
		defaultRegistry = NewRegistry(nil)
	})
	return defaultRegistry
}
