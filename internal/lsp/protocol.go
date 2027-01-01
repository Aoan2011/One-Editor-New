package lsp

import (
	"encoding/json"
	"sort"
	"strings"
	"unicode/utf16"
)

// Position is a zero-based line and UTF-16 code-unit column as used on the
// wire by the Language Server Protocol.
type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

// Range is a half-open [Start, End) span in a document.
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

// IsZero reports whether r is the zero range.
func (r Range) IsZero() bool { return r.Start == (Position{}) && r.End == (Position{}) }

// TextEdit replaces Range with NewText.
type TextEdit struct {
	Range   Range  `json:"range"`
	NewText string `json:"newText"`
}

// DocumentChange is one entry of WorkspaceEdit.documentChanges: either a text
// document edit (Kind == "") or a resource operation (create, rename, delete).
type DocumentChange struct {
	Kind    string
	Path    string
	Edits   []TextEdit
	NewPath string
}

// WorkspaceEdit is a normalized workspace edit. Changes is keyed by local file
// path rather than by file:// URI; DocumentChanges keeps its wire order.
type WorkspaceEdit struct {
	Changes         map[string][]TextEdit
	DocumentChanges []DocumentChange
}

// Empty reports whether the edit changes nothing.
func (w *WorkspaceEdit) Empty() bool {
	if w == nil {
		return true
	}
	if len(w.DocumentChanges) > 0 {
		return false
	}
	for _, edits := range w.Changes {
		if len(edits) > 0 {
			return false
		}
	}
	return true
}

// Paths lists every file touched by the edit, sorted for determinism.
func (w *WorkspaceEdit) Paths() []string {
	if w == nil {
		return nil
	}
	seen := map[string]bool{}
	for p, edits := range w.Changes {
		if len(edits) > 0 {
			seen[p] = true
		}
	}
	for _, dc := range w.DocumentChanges {
		if dc.Path != "" {
			seen[dc.Path] = true
		}
		if dc.NewPath != "" {
			seen[dc.NewPath] = true
		}
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func parseWorkspaceEdit(raw json.RawMessage) (*WorkspaceEdit, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var wire struct {
		Changes         map[string][]TextEdit `json:"changes"`
		DocumentChanges []json.RawMessage     `json:"documentChanges"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, err
	}
	out := &WorkspaceEdit{}
	if len(wire.Changes) > 0 {
		out.Changes = make(map[string][]TextEdit, len(wire.Changes))
		for uri, edits := range wire.Changes {
			p := URIToPath(uri)
			if p == "" {
				continue
			}
			out.Changes[p] = append(out.Changes[p], edits...)
		}
	}
	for _, item := range wire.DocumentChanges {
		var op struct {
			Kind   string `json:"kind"`
			URI    string `json:"uri"`
			NewURI string `json:"newUri"`
		}
		if err := json.Unmarshal(item, &op); err == nil && op.Kind != "" && op.URI != "" {
			dc := DocumentChange{Kind: op.Kind, Path: URIToPath(op.URI)}
			if op.NewURI != "" {
				dc.NewPath = URIToPath(op.NewURI)
			}
			out.DocumentChanges = append(out.DocumentChanges, dc)
			continue
		}
		var td struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
			Edits []TextEdit `json:"edits"`
		}
		if err := json.Unmarshal(item, &td); err == nil && td.TextDocument.URI != "" {
			out.DocumentChanges = append(out.DocumentChanges, DocumentChange{
				Path:  URIToPath(td.TextDocument.URI),
				Edits: td.Edits,
			})
		}
	}
	return out, nil
}

// wireDiagnostic is the LSP Diagnostic shape.
type wireDiagnostic struct {
	Range struct {
		Start Position `json:"start"`
		End   Position `json:"end"`
	} `json:"range"`
	Severity int             `json:"severity"`
	Code     json.RawMessage `json:"code"`
	Source   string          `json:"source"`
	Message  string          `json:"message"`
}

func diagnosticFromWire(d wireDiagnostic) Diagnostic {
	sev := d.Severity
	if sev == 0 {
		sev = 1
	}
	return Diagnostic{
		Line:     d.Range.Start.Line,
		Col:      d.Range.Start.Character,
		EndLine:  d.Range.End.Line,
		EndCol:   d.Range.End.Character,
		Severity: sev,
		Message:  d.Message,
		Source:   d.Source,
	}
}

func diagnosticsFromWire(items []wireDiagnostic) []Diagnostic {
	out := make([]Diagnostic, 0, len(items))
	for _, d := range items {
		out = append(out, diagnosticFromWire(d))
	}
	return out
}

func diagnosticsToWire(diags []Diagnostic) []map[string]any {
	out := make([]map[string]any, 0, len(diags))
	for _, d := range diags {
		out = append(out, map[string]any{
			"range": map[string]any{
				"start": map[string]any{"line": d.Line, "character": d.Col},
				"end":   map[string]any{"line": d.EndLine, "character": d.EndCol},
			},
			"severity": d.Severity,
			"source":   d.Source,
			"message":  d.Message,
		})
	}
	return out
}

// CompletionItem is a flattened completion candidate.
type CompletionItem struct {
	Label               string
	Kind                int
	Detail              string
	Documentation       string
	InsertText          string
	InsertTextFormat    int // 1 plain text, 2 snippet
	SortText            string
	FilterText          string
	Deprecated          bool
	Preselect           bool
	AdditionalTextEdits []TextEdit
	TextEdit            *CompletionTextEdit
	Data                json.RawMessage
}

// CompletionTextEdit is the edit form of a completion item.
type CompletionTextEdit struct {
	Range   Range
	NewText string
}

type wireCompletionItem struct {
	Label               string          `json:"label"`
	Kind                int             `json:"kind"`
	Detail              string          `json:"detail"`
	Documentation       json.RawMessage `json:"documentation"`
	InsertText          string          `json:"insertText"`
	InsertTextFormat    int             `json:"insertTextFormat"`
	SortText            string          `json:"sortText"`
	FilterText          string          `json:"filterText"`
	Deprecated          bool            `json:"deprecated"`
	Preselect           bool            `json:"preselect"`
	AdditionalTextEdits []TextEdit      `json:"additionalTextEdits"`
	TextEdit            *struct {
		Range   *Range `json:"range"`
		Insert  *Range `json:"insert"`
		Replace *Range `json:"replace"`
		NewText string `json:"newText"`
	} `json:"textEdit"`
	Data json.RawMessage `json:"data"`
}

func completionItemFromWire(w wireCompletionItem) CompletionItem {
	ins := w.InsertText
	item := CompletionItem{
		Label:               w.Label,
		Kind:                w.Kind,
		Detail:              w.Detail,
		Documentation:       documentationText(w.Documentation),
		InsertTextFormat:    w.InsertTextFormat,
		SortText:            w.SortText,
		FilterText:          w.FilterText,
		Deprecated:          w.Deprecated,
		Preselect:           w.Preselect,
		AdditionalTextEdits: w.AdditionalTextEdits,
		Data:                w.Data,
	}
	if w.TextEdit != nil {
		var r Range
		switch {
		case w.TextEdit.Range != nil:
			r = *w.TextEdit.Range
		case w.TextEdit.Insert != nil:
			r = *w.TextEdit.Insert
		case w.TextEdit.Replace != nil:
			r = *w.TextEdit.Replace
		}
		item.TextEdit = &CompletionTextEdit{Range: r, NewText: w.TextEdit.NewText}
		if w.TextEdit.NewText != "" {
			ins = w.TextEdit.NewText
		}
	}
	item.InsertText = ins
	return item
}

// SignatureHelp is the signature help popup content.
type SignatureHelp struct {
	Signatures      []SignatureInformation
	ActiveSignature int
	ActiveParameter int
}

// SignatureInformation is one overload.
type SignatureInformation struct {
	Label         string
	Documentation string
	Parameters    []ParameterInformation
}

// ParameterInformation describes one parameter of a signature.
type ParameterInformation struct {
	Label         string
	Documentation string
}

// FormattingOptions controls formatter whitespace choices.
type FormattingOptions struct {
	TabSize      int
	InsertSpaces bool
}

// Command is an LSP command reference.
type Command struct {
	Title     string            `json:"title"`
	Command   string            `json:"command"`
	Arguments []json.RawMessage `json:"arguments,omitempty"`
}

// CodeAction is one code action returned by textDocument/codeAction. Plain
// command literals are normalized into a CodeAction with Command set.
type CodeAction struct {
	Title       string
	Kind        string
	IsPreferred bool
	Edit        *WorkspaceEdit
	Command     *Command
	Data        json.RawMessage
}

// InlayHint is one inline hint. Label flattens label parts.
type InlayHint struct {
	Position     Position
	Label        string
	Kind         int
	Tooltip      string
	PaddingLeft  bool
	PaddingRight bool
	TextEdits    []TextEdit
	Data         json.RawMessage
}

// DocumentSymbol is one hierarchical document symbol returned by
// textDocument/documentSymbol. Kind uses the LSP SymbolKind numbering
// (1 File, 2 Module, 3 Namespace, ..., 12 Function, 13 Variable, 23 Struct,
// ...). Line/Character values are zero-based UTF-16 positions; SelectionRange
// is the identifier span used for navigation.
type DocumentSymbol struct {
	Name           string
	Detail         string
	Kind           int
	Tags           []int
	Deprecated     bool
	Range          Range
	SelectionRange Range
	Children       []DocumentSymbol
}

// SymbolInformation is the flat legacy shape of textDocument/documentSymbol,
// normalized into DocumentSymbol with no children and SelectionRange set to
// the symbol's location range.
type SymbolInformation struct {
	Name          string
	Kind          int
	Deprecated    bool
	Location      Location
	ContainerName string
}

// DocumentDiagnosticReport is the pull diagnostics result for one document.
type DocumentDiagnosticReport struct {
	Kind     string // "full" or "unchanged"
	ResultID string
	Items    []Diagnostic
}

// WorkspaceDocumentDiagnosticReport is one entry of a workspace diagnostics
// report.
type WorkspaceDocumentDiagnosticReport struct {
	Path     string
	Kind     string
	ResultID string
	Items    []Diagnostic
}

// WorkspaceDiagnosticReport is the result of workspace/diagnostic.
type WorkspaceDiagnosticReport struct {
	Items []WorkspaceDocumentDiagnosticReport
}

// ConfigurationItem is one entry of a workspace/configuration request.
type ConfigurationItem struct {
	ScopeURI string `json:"scopeUri,omitempty"`
	Section  string `json:"section,omitempty"`
}

// ServerInfo identifies the language server.
type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// ServerCapabilities mirrors the capability subset the client consults. Each
// provider field preserves the raw JSON because LSP allows bool or object.
type ServerCapabilities struct {
	TextDocumentSync                json.RawMessage `json:"textDocumentSync,omitempty"`
	CompletionProvider              json.RawMessage `json:"completionProvider,omitempty"`
	HoverProvider                   json.RawMessage `json:"hoverProvider,omitempty"`
	SignatureHelpProvider           json.RawMessage `json:"signatureHelpProvider,omitempty"`
	DefinitionProvider              json.RawMessage `json:"definitionProvider,omitempty"`
	ImplementationProvider          json.RawMessage `json:"implementationProvider,omitempty"`
	TypeDefinitionProvider          json.RawMessage `json:"typeDefinitionProvider,omitempty"`
	ReferencesProvider              json.RawMessage `json:"referencesProvider,omitempty"`
	DocumentSymbolProvider          json.RawMessage `json:"documentSymbolProvider,omitempty"`
	RenameProvider                  json.RawMessage `json:"renameProvider,omitempty"`
	DocumentFormattingProvider      json.RawMessage `json:"documentFormattingProvider,omitempty"`
	DocumentRangeFormattingProvider json.RawMessage `json:"documentRangeFormattingProvider,omitempty"`
	CodeActionProvider              json.RawMessage `json:"codeActionProvider,omitempty"`
	InlayHintProvider               json.RawMessage `json:"inlayHintProvider,omitempty"`
	DiagnosticProvider              json.RawMessage `json:"diagnosticProvider,omitempty"`
	WorkspaceSymbolProvider         json.RawMessage `json:"workspaceSymbolProvider,omitempty"`
	PositionEncoding                string          `json:"positionEncoding,omitempty"`
}

func capabilityEnabled(raw json.RawMessage) bool {
	t := strings.TrimSpace(string(raw))
	return t != "" && t != "null" && t != "false"
}

// Supports reports whether the server advertised a named capability. Known
// names: completion, hover, signatureHelp, definition, implementation,
// typeDefinition, references, documentSymbol, rename, formatting,
// rangeFormatting, codeAction, inlayHint, diagnostics.
func (s ServerCapabilities) Supports(name string) bool {
	switch name {
	case "completion":
		return capabilityEnabled(s.CompletionProvider)
	case "hover":
		return capabilityEnabled(s.HoverProvider)
	case "signatureHelp":
		return capabilityEnabled(s.SignatureHelpProvider)
	case "definition":
		return capabilityEnabled(s.DefinitionProvider)
	case "implementation":
		return capabilityEnabled(s.ImplementationProvider)
	case "typeDefinition":
		return capabilityEnabled(s.TypeDefinitionProvider)
	case "references":
		return capabilityEnabled(s.ReferencesProvider)
	case "documentSymbol":
		return capabilityEnabled(s.DocumentSymbolProvider)
	case "rename":
		return capabilityEnabled(s.RenameProvider)
	case "formatting":
		return capabilityEnabled(s.DocumentFormattingProvider)
	case "rangeFormatting":
		return capabilityEnabled(s.DocumentRangeFormattingProvider)
	case "codeAction":
		return capabilityEnabled(s.CodeActionProvider)
	case "inlayHint":
		return capabilityEnabled(s.InlayHintProvider)
	case "diagnostics":
		return capabilityEnabled(s.DiagnosticProvider)
	}
	return false
}

// TextDocumentSyncKind returns 0 none, 1 full or 2 incremental.
func (s ServerCapabilities) TextDocumentSyncKind() int {
	raw := strings.TrimSpace(string(s.TextDocumentSync))
	if raw == "" || raw == "null" {
		return 0
	}
	var n int
	if err := json.Unmarshal([]byte(raw), &n); err == nil {
		return n
	}
	var obj struct {
		Change int `json:"change"`
	}
	if err := json.Unmarshal([]byte(raw), &obj); err == nil {
		return obj.Change
	}
	return 0
}

func triggerCharacters(raw json.RawMessage) []string {
	if !capabilityEnabled(raw) {
		return nil
	}
	var obj struct {
		TriggerCharacters []string `json:"triggerCharacters"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil
	}
	return obj.TriggerCharacters
}

// CompletionTriggerCharacters lists characters that trigger completion.
func (s ServerCapabilities) CompletionTriggerCharacters() []string {
	return triggerCharacters(s.CompletionProvider)
}

// SignatureTriggerCharacters lists characters that trigger signature help.
func (s ServerCapabilities) SignatureTriggerCharacters() []string {
	return triggerCharacters(s.SignatureHelpProvider)
}

// InlayHintResolve reports whether inlay hints support inlayHint/resolve.
func (s ServerCapabilities) InlayHintResolve() bool {
	if !capabilityEnabled(s.InlayHintProvider) {
		return false
	}
	var obj struct {
		ResolveProvider bool `json:"resolveProvider"`
	}
	if err := json.Unmarshal(s.InlayHintProvider, &obj); err != nil {
		return false
	}
	return obj.ResolveProvider
}

// DiagnosticWorkspace reports whether the server advertises workspace
// diagnostics support.
func (s ServerCapabilities) DiagnosticWorkspace() bool {
	if !capabilityEnabled(s.DiagnosticProvider) {
		return false
	}
	var obj struct {
		WorkspaceDiagnostics bool `json:"workspaceDiagnostics"`
	}
	if err := json.Unmarshal(s.DiagnosticProvider, &obj); err != nil {
		return false
	}
	return obj.WorkspaceDiagnostics
}

// DocumentSymbolHierarchy reports whether document symbols support the
// hierarchical DocumentSymbol shape; the client always advertises it, so
// servers that only implement the flat SymbolInformation shape still work.
func (s ServerCapabilities) DocumentSymbolHierarchy() bool {
	return capabilityEnabled(s.DocumentSymbolProvider)
}

// CodeActionResolve reports whether the server supports codeAction/resolve.
func (s ServerCapabilities) CodeActionResolve() bool {
	if !capabilityEnabled(s.CodeActionProvider) {
		return false
	}
	var obj struct {
		ResolveProvider bool `json:"resolveProvider"`
	}
	if err := json.Unmarshal(s.CodeActionProvider, &obj); err != nil {
		return false
	}
	return obj.ResolveProvider
}

// CodeActionKinds lists the code action kinds advertised by the server.
func (s ServerCapabilities) CodeActionKinds() []string {
	if !capabilityEnabled(s.CodeActionProvider) {
		return nil
	}
	var obj struct {
		CodeActionKinds []string `json:"codeActionKinds"`
	}
	if err := json.Unmarshal(s.CodeActionProvider, &obj); err != nil {
		return nil
	}
	return obj.CodeActionKinds
}

// u16Slice returns the substring of s covering the half-open range
// [start, end) in UTF-16 code units.
func u16Slice(s string, start, end int) string {
	if start < 0 || end < start {
		return ""
	}
	units := 0
	from := -1
	to := -1
	for i, r := range s {
		if units == start && from < 0 {
			from = i
		}
		if units == end && to < 0 {
			to = i
		}
		if units > end {
			break
		}
		n := utf16.RuneLen(r)
		if n < 0 {
			n = 1
		}
		units += n
	}
	if from < 0 && start == units {
		from = len(s)
	}
	if to < 0 && end == units {
		to = len(s)
	}
	if from < 0 || to < 0 || to < from {
		return ""
	}
	return s[from:to]
}
