package lsp

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
)

// Location is one source location returned by navigation and reference
// queries. Line and Col are zero-based; Col is a UTF-16 column as reported by
// the server.
type Location struct {
	Path            string
	Line, Col       int
	EndLine, EndCol int
}

// Completion requests candidates at the caret as an invoked completion.
func (c *Client) Completion(ctx context.Context, path string, line, runeCol int, lineText string) ([]CompletionItem, error) {
	return c.CompletionTrigger(ctx, path, line, runeCol, lineText, "")
}

// CompletionTrigger requests candidates at the caret. A non-empty triggerChar
// marks the request as character-triggered (triggerKind 2).
func (c *Client) CompletionTrigger(ctx context.Context, path string, line, runeCol int, lineText, triggerChar string) ([]CompletionItem, error) {
	params := c.positionParams(path, line, runeCol, lineText)
	if triggerChar != "" {
		params["context"] = map[string]any{"triggerKind": 2, "triggerCharacter": triggerChar}
	} else {
		params["context"] = map[string]any{"triggerKind": 1}
	}
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "textDocument/completion", params, &raw); err != nil {
		return nil, err
	}
	return parseCompletionResult(raw), nil
}

func parseCompletionResult(raw json.RawMessage) []CompletionItem {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var items []wireCompletionItem
	if raw[0] == '[' {
		_ = json.Unmarshal(raw, &items)
	} else {
		var list struct {
			Items []wireCompletionItem `json:"items"`
		}
		_ = json.Unmarshal(raw, &list)
		items = list.Items
	}
	out := make([]CompletionItem, 0, len(items))
	for _, it := range items {
		out = append(out, completionItemFromWire(it))
	}
	return out
}

// ResolveCompletion asks the server to fill in documentation and additional
// text edits for a completion item (completionItem/resolve).
func (c *Client) ResolveCompletion(ctx context.Context, item CompletionItem) (CompletionItem, error) {
	req := map[string]any{"label": item.Label}
	if item.Kind != 0 {
		req["kind"] = item.Kind
	}
	if item.Detail != "" {
		req["detail"] = item.Detail
	}
	if item.InsertText != "" {
		req["insertText"] = item.InsertText
	}
	if item.InsertTextFormat != 0 {
		req["insertTextFormat"] = item.InsertTextFormat
	}
	if item.FilterText != "" {
		req["filterText"] = item.FilterText
	}
	if item.SortText != "" {
		req["sortText"] = item.SortText
	}
	if len(item.AdditionalTextEdits) > 0 {
		req["additionalTextEdits"] = item.AdditionalTextEdits
	}
	if len(item.Data) > 0 {
		req["data"] = item.Data
	}
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "completionItem/resolve", req, &raw); err != nil {
		return item, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return item, nil
	}
	var w wireCompletionItem
	if err := json.Unmarshal(raw, &w); err != nil {
		return item, err
	}
	resolved := completionItemFromWire(w)
	out := item
	if resolved.Documentation != "" {
		out.Documentation = resolved.Documentation
	}
	if resolved.Detail != "" {
		out.Detail = resolved.Detail
	}
	if w.AdditionalTextEdits != nil {
		out.AdditionalTextEdits = resolved.AdditionalTextEdits
	}
	if resolved.TextEdit != nil {
		out.TextEdit = resolved.TextEdit
	}
	if w.InsertText != "" || resolved.TextEdit != nil {
		out.InsertText = resolved.InsertText
	}
	if resolved.InsertTextFormat != 0 {
		out.InsertTextFormat = resolved.InsertTextFormat
	}
	if len(w.Data) > 0 {
		out.Data = w.Data
	}
	return out, nil
}

// Hover returns documentation text at the caret.
func (c *Client) Hover(ctx context.Context, path string, line, runeCol int, lineText string) (string, error) {
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "textDocument/hover", c.positionParams(path, line, runeCol, lineText), &raw); err != nil {
		return "", err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var res struct {
		Contents json.RawMessage `json:"contents"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return "", nil
	}
	return hoverContents(res.Contents), nil
}

func hoverContents(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var mc struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(raw, &mc); err == nil && mc.Value != "" {
		return mc.Value
	}
	var many []json.RawMessage
	if err := json.Unmarshal(raw, &many); err == nil {
		parts := make([]string, 0, len(many))
		for _, m := range many {
			if t := hoverContents(m); t != "" {
				parts = append(parts, t)
			}
		}
		return strings.Join(parts, "\n\n")
	}
	return ""
}

func locationsFromRaw(raw json.RawMessage) []Location {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	if trimmed[0] == '[' {
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil
		}
		var out []Location
		for _, it := range items {
			out = append(out, locationsFromRaw(it)...)
		}
		return out
	}
	var loc wireLocation
	if err := json.Unmarshal(raw, &loc); err == nil && loc.URI != "" {
		p := URIToPath(loc.URI)
		if p == "" {
			return nil
		}
		return []Location{{
			Path:    p,
			Line:    loc.Range.Start.Line,
			Col:     loc.Range.Start.Character,
			EndLine: loc.Range.End.Line,
			EndCol:  loc.Range.End.Character,
		}}
	}
	var link wireLocationLink
	if err := json.Unmarshal(raw, &link); err == nil && link.TargetURI != "" {
		p := URIToPath(link.TargetURI)
		if p == "" {
			return nil
		}
		r := link.TargetSelectionRange
		if r.IsZero() {
			r = link.TargetRange
		}
		return []Location{{
			Path:    p,
			Line:    r.Start.Line,
			Col:     r.Start.Character,
			EndLine: r.End.Line,
			EndCol:  r.End.Character,
		}}
	}
	return nil
}

type wireLocation struct {
	URI   string `json:"uri"`
	Range Range  `json:"range"`
}

type wireLocationLink struct {
	TargetURI            string `json:"targetUri"`
	TargetRange          Range  `json:"targetRange"`
	TargetSelectionRange Range  `json:"targetSelectionRange"`
}

func (c *Client) navigate(ctx context.Context, method, path string, line, runeCol int, lineText string) ([]Location, error) {
	var raw json.RawMessage
	if err := c.conn.Call(ctx, method, c.positionParams(path, line, runeCol, lineText), &raw); err != nil {
		return nil, err
	}
	return locationsFromRaw(raw), nil
}

// DefinitionLocations resolves every definition location of the symbol at the
// caret (textDocument/definition).
func (c *Client) DefinitionLocations(ctx context.Context, path string, line, runeCol int, lineText string) ([]Location, error) {
	return c.navigate(ctx, "textDocument/definition", path, line, runeCol, lineText)
}

// Definition resolves the first definition location of the symbol at the
// caret. It keeps the original convenience signature.
func (c *Client) Definition(ctx context.Context, path string, line, runeCol int, lineText string) (string, int, bool) {
	locs, err := c.DefinitionLocations(ctx, path, line, runeCol, lineText)
	if err != nil || len(locs) == 0 {
		return "", 0, false
	}
	return locs[0].Path, locs[0].Line, true
}

// Implementation resolves implementations of the symbol at the caret.
func (c *Client) Implementation(ctx context.Context, path string, line, runeCol int, lineText string) ([]Location, error) {
	return c.navigate(ctx, "textDocument/implementation", path, line, runeCol, lineText)
}

// TypeDefinition resolves type definitions of the symbol at the caret.
func (c *Client) TypeDefinition(ctx context.Context, path string, line, runeCol int, lineText string) ([]Location, error) {
	return c.navigate(ctx, "textDocument/typeDefinition", path, line, runeCol, lineText)
}

// References asks the server for every reference to the symbol at the caret.
func (c *Client) References(ctx context.Context, path string, line, runeCol int, lineText string) ([]Location, error) {
	var raw json.RawMessage
	params := c.positionParams(path, line, runeCol, lineText)
	params["context"] = map[string]any{"includeDeclaration": true}
	if err := c.conn.Call(ctx, "textDocument/references", params, &raw); err != nil {
		return nil, err
	}
	return locationsFromRaw(raw), nil
}

// Rename asks the server for a workspace edit renaming the symbol at the
// caret to newName. A null result means the server declined the rename.
func (c *Client) Rename(ctx context.Context, path string, line, runeCol int, lineText, newName string) (*WorkspaceEdit, error) {
	params := c.positionParams(path, line, runeCol, lineText)
	params["newName"] = newName
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "textDocument/rename", params, &raw); err != nil {
		return nil, err
	}
	return parseWorkspaceEdit(raw)
}

func formattingOptions(opts FormattingOptions) map[string]any {
	tab := opts.TabSize
	if tab <= 0 {
		tab = 4
	}
	return map[string]any{"tabSize": tab, "insertSpaces": opts.InsertSpaces}
}

// Formatting requests edits that format the whole document.
func (c *Client) Formatting(ctx context.Context, path string, opts FormattingOptions) ([]TextEdit, error) {
	params := map[string]any{
		"textDocument": map[string]any{"uri": PathToURI(path)},
		"options":      formattingOptions(opts),
	}
	return c.textEditsCall(ctx, "textDocument/formatting", params)
}

// RangeFormatting requests edits that format rng only.
func (c *Client) RangeFormatting(ctx context.Context, path string, rng Range, opts FormattingOptions) ([]TextEdit, error) {
	params := map[string]any{
		"textDocument": map[string]any{"uri": PathToURI(path)},
		"range":        rng,
		"options":      formattingOptions(opts),
	}
	return c.textEditsCall(ctx, "textDocument/rangeFormatting", params)
}

func (c *Client) textEditsCall(ctx context.Context, method string, params any) ([]TextEdit, error) {
	var raw json.RawMessage
	if err := c.conn.Call(ctx, method, params, &raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var edits []TextEdit
	if err := json.Unmarshal(raw, &edits); err != nil {
		return nil, err
	}
	return edits, nil
}

// SignatureHelp requests signature information at the caret. A non-empty
// triggerChar marks the request as character-triggered.
func (c *Client) SignatureHelp(ctx context.Context, path string, line, runeCol int, lineText, triggerChar string) (*SignatureHelp, error) {
	params := c.positionParams(path, line, runeCol, lineText)
	if triggerChar != "" {
		params["context"] = map[string]any{"triggerKind": 2, "isRetrigger": false, "triggerCharacter": triggerChar}
	}
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "textDocument/signatureHelp", params, &raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var res struct {
		Signatures []struct {
			Label         string          `json:"label"`
			Documentation json.RawMessage `json:"documentation"`
			Parameters    []struct {
				Label         json.RawMessage `json:"label"`
				Documentation json.RawMessage `json:"documentation"`
			} `json:"parameters"`
		} `json:"signatures"`
		ActiveSignature int `json:"activeSignature"`
		ActiveParameter int `json:"activeParameter"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	out := &SignatureHelp{ActiveSignature: res.ActiveSignature, ActiveParameter: res.ActiveParameter}
	for _, s := range res.Signatures {
		si := SignatureInformation{Label: s.Label, Documentation: documentationText(s.Documentation)}
		for _, p := range s.Parameters {
			pi := ParameterInformation{Documentation: documentationText(p.Documentation)}
			var str string
			if err := json.Unmarshal(p.Label, &str); err == nil {
				pi.Label = str
			} else {
				var offs [2]int
				if err := json.Unmarshal(p.Label, &offs); err == nil {
					pi.Label = u16Slice(s.Label, offs[0], offs[1])
				}
			}
			si.Parameters = append(si.Parameters, pi)
		}
		out.Signatures = append(out.Signatures, si)
	}
	return out, nil
}

// DocumentSymbols requests the symbol tree of path
// (textDocument/documentSymbol). Both the hierarchical DocumentSymbol[] and
// the flat SymbolInformation[] result shapes are normalized into a tree.
func (c *Client) DocumentSymbols(ctx context.Context, path string) ([]DocumentSymbol, error) {
	params := map[string]any{"textDocument": map[string]any{"uri": PathToURI(path)}}
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "textDocument/documentSymbol", params, &raw); err != nil {
		return nil, err
	}
	return parseDocumentSymbols(raw), nil
}

type wireDocumentSymbol struct {
	Name           string               `json:"name"`
	Detail         string               `json:"detail"`
	Kind           int                  `json:"kind"`
	Tags           []int                `json:"tags"`
	Deprecated     bool                 `json:"deprecated"`
	Range          Range                `json:"range"`
	SelectionRange Range                `json:"selectionRange"`
	Children       []wireDocumentSymbol `json:"children"`
}

type wireSymbolInformation struct {
	Name          string       `json:"name"`
	Kind          int          `json:"kind"`
	Deprecated    bool         `json:"deprecated"`
	Location      wireLocation `json:"location"`
	ContainerName string       `json:"containerName"`
}

func parseDocumentSymbols(raw json.RawMessage) []DocumentSymbol {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil
	}
	if len(items) == 0 {
		return nil
	}
	// Distinguish the two shapes by probing the first item: DocumentSymbol has
	// selectionRange/children, SymbolInformation has location/containerName.
	var probe struct {
		SelectionRange *Range          `json:"selectionRange"`
		Children       json.RawMessage `json:"children"`
		Location       *wireLocation   `json:"location"`
	}
	_ = json.Unmarshal(items[0], &probe)
	if probe.Location != nil && probe.SelectionRange == nil {
		var flat []wireSymbolInformation
		if err := json.Unmarshal(raw, &flat); err != nil {
			return nil
		}
		return symbolsFromFlat(flat)
	}
	var wire []wireDocumentSymbol
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil
	}
	out := make([]DocumentSymbol, 0, len(wire))
	for _, w := range wire {
		out = append(out, documentSymbolFromWire(w))
	}
	return out
}

func documentSymbolFromWire(w wireDocumentSymbol) DocumentSymbol {
	out := DocumentSymbol{
		Name:           w.Name,
		Detail:         w.Detail,
		Kind:           w.Kind,
		Tags:           append([]int(nil), w.Tags...),
		Deprecated:     w.Deprecated,
		Range:          w.Range,
		SelectionRange: w.SelectionRange,
	}
	if out.SelectionRange.IsZero() && !out.Range.IsZero() {
		out.SelectionRange = out.Range
	}
	if out.Range.IsZero() && !out.SelectionRange.IsZero() {
		out.Range = out.SelectionRange
	}
	if len(w.Children) > 0 {
		out.Children = make([]DocumentSymbol, 0, len(w.Children))
		for _, ch := range w.Children {
			out.Children = append(out.Children, documentSymbolFromWire(ch))
		}
	}
	return out
}

// symbolsFromFlat converts flat SymbolInformation results into a tree. Symbols
// whose containerName matches an earlier symbol are nested under the most
// recent matching container; the rest stay at the top level.
func symbolsFromFlat(flat []wireSymbolInformation) []DocumentSymbol {
	nodes := make([]*DocumentSymbol, 0, len(flat))
	containers := make([]string, 0, len(flat))
	for _, w := range flat {
		nodes = append(nodes, &DocumentSymbol{
			Name:           w.Name,
			Kind:           w.Kind,
			Deprecated:     w.Deprecated,
			Range:          w.Location.Range,
			SelectionRange: w.Location.Range,
		})
		containers = append(containers, w.ContainerName)
	}
	order := make([]int, len(nodes))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := nodes[order[i]], nodes[order[j]]
		if a.Range.Start.Line != b.Range.Start.Line {
			return a.Range.Start.Line < b.Range.Start.Line
		}
		if a.Range.Start.Character != b.Range.Start.Character {
			return a.Range.Start.Character < b.Range.Start.Character
		}
		return a.Name < b.Name
	})
	children := map[*DocumentSymbol][]*DocumentSymbol{}
	byName := map[string][]int{}
	var roots []*DocumentSymbol
	for _, idx := range order {
		n := nodes[idx]
		parentIdx := -1
		if name := containers[idx]; name != "" {
			if stack := byName[name]; len(stack) > 0 {
				parentIdx = stack[len(stack)-1]
			}
		}
		if parentIdx >= 0 {
			p := nodes[parentIdx]
			children[p] = append(children[p], n)
		} else {
			roots = append(roots, n)
		}
		byName[n.Name] = append(byName[n.Name], idx)
	}
	var convert func(n *DocumentSymbol) DocumentSymbol
	convert = func(n *DocumentSymbol) DocumentSymbol {
		out := *n
		out.Children = nil
		for _, ch := range children[n] {
			out.Children = append(out.Children, convert(ch))
		}
		return out
	}
	out := make([]DocumentSymbol, 0, len(roots))
	for _, r := range roots {
		out = append(out, convert(r))
	}
	return out
}

// CodeAction requests code actions for rng with the given diagnostics. only
// optionally restricts the action kinds; triggerKind is 0 (unspecified),
// 1 (invoked) or 2 (automatic).
func (c *Client) CodeAction(ctx context.Context, path string, rng Range, diags []Diagnostic, only []string, triggerKind int) ([]CodeAction, error) {
	ctxObj := map[string]any{"diagnostics": diagnosticsToWire(diags)}
	if len(only) > 0 {
		ctxObj["only"] = only
	}
	if triggerKind != 0 {
		ctxObj["triggerKind"] = triggerKind
	}
	params := map[string]any{
		"textDocument": map[string]any{"uri": PathToURI(path)},
		"range":        rng,
		"context":      ctxObj,
	}
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "textDocument/codeAction", params, &raw); err != nil {
		return nil, err
	}
	return parseCodeActions(raw)
}

func parseCodeActions(raw json.RawMessage) ([]CodeAction, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	out := make([]CodeAction, 0, len(items))
	for _, item := range items {
		var probe struct {
			Title       string          `json:"title"`
			Kind        string          `json:"kind"`
			IsPreferred bool            `json:"isPreferred"`
			Edit        json.RawMessage `json:"edit"`
			Command     json.RawMessage `json:"command"`
			Data        json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(item, &probe); err != nil {
			continue
		}
		// A plain Command literal has command as a string; a CodeAction's
		// command property is an object.
		if strings.HasPrefix(strings.TrimSpace(string(probe.Command)), `"`) {
			var cmd Command
			if err := json.Unmarshal(item, &cmd); err == nil && cmd.Command != "" {
				out = append(out, CodeAction{Title: cmd.Title, Command: &cmd})
			}
			continue
		}
		action := CodeAction{
			Title:       probe.Title,
			Kind:        probe.Kind,
			IsPreferred: probe.IsPreferred,
			Data:        probe.Data,
		}
		if len(probe.Edit) > 0 {
			if we, err := parseWorkspaceEdit(probe.Edit); err == nil {
				action.Edit = we
			}
		}
		if len(probe.Command) > 0 && strings.HasPrefix(strings.TrimSpace(string(probe.Command)), "{") {
			var cmd Command
			if err := json.Unmarshal(probe.Command, &cmd); err == nil {
				action.Command = &cmd
			}
		}
		out = append(out, action)
	}
	return out, nil
}

// CodeActionResolve asks the server to fill in the edit/command of a code
// action previously returned by CodeAction (codeAction/resolve).
func (c *Client) CodeActionResolve(ctx context.Context, action CodeAction) (CodeAction, error) {
	params := map[string]any{"title": action.Title}
	if action.Kind != "" {
		params["kind"] = action.Kind
	}
	if action.IsPreferred {
		params["isPreferred"] = true
	}
	if len(action.Data) > 0 {
		params["data"] = action.Data
	}
	if action.Edit != nil {
		params["edit"] = workspaceEditToWire(action.Edit)
	}
	if action.Command != nil {
		cmd := map[string]any{"title": action.Command.Title, "command": action.Command.Command}
		if len(action.Command.Arguments) > 0 {
			cmd["arguments"] = action.Command.Arguments
		}
		params["command"] = cmd
	}
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "codeAction/resolve", params, &raw); err != nil {
		return CodeAction{}, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return action, nil
	}
	resolved, err := parseCodeActions(append(append([]byte{'['}, raw...), ']'))
	if err != nil {
		return CodeAction{}, err
	}
	if len(resolved) == 0 {
		return action, nil
	}
	out := resolved[0]
	if out.Title == "" {
		out.Title = action.Title
	}
	if out.Kind == "" {
		out.Kind = action.Kind
	}
	if out.Data == nil {
		out.Data = action.Data
	}
	return out, nil
}

func workspaceEditToWire(we *WorkspaceEdit) map[string]any {
	out := map[string]any{}
	if len(we.Changes) > 0 {
		changes := map[string][]map[string]any{}
		for path, edits := range we.Changes {
			items := make([]map[string]any, 0, len(edits))
			for _, e := range edits {
				items = append(items, map[string]any{"range": e.Range, "newText": e.NewText})
			}
			changes[PathToURI(path)] = items
		}
		out["changes"] = changes
	}
	// DocumentChanges are intentionally not re-encoded for resolve requests;
	// servers only need the opaque edit payload to build their response.
	return out
}

// ExecuteCommand runs a workspace command returned by a code action
// (workspace/executeCommand) and waits for the server to accept it. The
// command result is server-defined and ignored here.
func (c *Client) ExecuteCommand(ctx context.Context, command string, args []json.RawMessage) error {
	params := map[string]any{"command": command}
	if len(args) > 0 {
		params["arguments"] = args
	}
	var raw json.RawMessage
	return c.conn.Call(ctx, "workspace/executeCommand", params, &raw)
}

type wireInlayHint struct {
	Position     Position        `json:"position"`
	Label        json.RawMessage `json:"label"`
	Kind         int             `json:"kind"`
	Tooltip      json.RawMessage `json:"tooltip"`
	PaddingLeft  bool            `json:"paddingLeft"`
	PaddingRight bool            `json:"paddingRight"`
	TextEdits    []TextEdit      `json:"textEdits"`
	Data         json.RawMessage `json:"data"`
}

func inlayHintFromWire(w wireInlayHint) InlayHint {
	h := InlayHint{
		Position:     w.Position,
		Kind:         w.Kind,
		Tooltip:      documentationText(w.Tooltip),
		PaddingLeft:  w.PaddingLeft,
		PaddingRight: w.PaddingRight,
		TextEdits:    w.TextEdits,
		Data:         w.Data,
	}
	var s string
	if err := json.Unmarshal(w.Label, &s); err == nil {
		h.Label = s
		return h
	}
	var parts []struct {
		Value   string          `json:"value"`
		Tooltip json.RawMessage `json:"tooltip"`
	}
	if err := json.Unmarshal(w.Label, &parts); err == nil {
		var b strings.Builder
		var tips []string
		for _, p := range parts {
			b.WriteString(p.Value)
			if t := documentationText(p.Tooltip); t != "" {
				tips = append(tips, t)
			}
		}
		h.Label = b.String()
		if h.Tooltip == "" && len(tips) > 0 {
			h.Tooltip = strings.Join(tips, "\n")
		}
	}
	return h
}

// InlayHints requests inlay hints for rng (textDocument/inlayHint).
func (c *Client) InlayHints(ctx context.Context, path string, rng Range) ([]InlayHint, error) {
	params := map[string]any{
		"textDocument": map[string]any{"uri": PathToURI(path)},
		"range":        rng,
	}
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "textDocument/inlayHint", params, &raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var items []wireInlayHint
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	out := make([]InlayHint, 0, len(items))
	for _, it := range items {
		out = append(out, inlayHintFromWire(it))
	}
	return out, nil
}

// ResolveInlayHint fills in tooltip and text edits for a hint
// (inlayHint/resolve).
func (c *Client) ResolveInlayHint(ctx context.Context, hint InlayHint) (InlayHint, error) {
	req := map[string]any{
		"position": hint.Position,
		"label":    hint.Label,
	}
	if hint.Kind != 0 {
		req["kind"] = hint.Kind
	}
	if hint.Tooltip != "" {
		req["tooltip"] = hint.Tooltip
	}
	if hint.PaddingLeft {
		req["paddingLeft"] = true
	}
	if hint.PaddingRight {
		req["paddingRight"] = true
	}
	if len(hint.TextEdits) > 0 {
		req["textEdits"] = hint.TextEdits
	}
	if len(hint.Data) > 0 {
		req["data"] = hint.Data
	}
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "inlayHint/resolve", req, &raw); err != nil {
		return hint, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return hint, nil
	}
	var w wireInlayHint
	if err := json.Unmarshal(raw, &w); err != nil {
		return hint, err
	}
	res := inlayHintFromWire(w)
	out := hint
	if res.Tooltip != "" {
		out.Tooltip = res.Tooltip
	}
	if res.TextEdits != nil {
		out.TextEdits = res.TextEdits
	}
	if res.Label != "" {
		out.Label = res.Label
	}
	if len(res.Data) > 0 {
		out.Data = res.Data
	}
	return out, nil
}

// DocumentDiagnostic requests pull diagnostics for one document
// (textDocument/diagnostic). previousResultID may be empty on first request.
func (c *Client) DocumentDiagnostic(ctx context.Context, path, previousResultID string) (*DocumentDiagnosticReport, error) {
	params := map[string]any{"textDocument": map[string]any{"uri": PathToURI(path)}}
	if previousResultID != "" {
		params["previousResultId"] = previousResultID
	}
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "textDocument/diagnostic", params, &raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var res struct {
		Kind     string           `json:"kind"`
		ResultID string           `json:"resultId"`
		Items    []wireDiagnostic `json:"items"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	report := &DocumentDiagnosticReport{Kind: res.Kind, ResultID: res.ResultID}
	if res.Kind != "unchanged" {
		report.Items = diagnosticsFromWire(res.Items)
	}
	return report, nil
}

// WorkspaceDiagnostic requests pull diagnostics for the whole workspace
// (workspace/diagnostic). previous maps local paths to earlier result IDs.
func (c *Client) WorkspaceDiagnostic(ctx context.Context, previous map[string]string) (*WorkspaceDiagnosticReport, error) {
	paths := make([]string, 0, len(previous))
	for p := range previous {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	prev := make([]map[string]string, 0, len(paths))
	for _, p := range paths {
		prev = append(prev, map[string]string{"uri": PathToURI(p), "value": previous[p]})
	}
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "workspace/diagnostic", map[string]any{"previousResultIds": prev}, &raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var res struct {
		Items []struct {
			URI      string           `json:"uri"`
			Kind     string           `json:"kind"`
			ResultID string           `json:"resultId"`
			Items    []wireDiagnostic `json:"items"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	report := &WorkspaceDiagnosticReport{Items: make([]WorkspaceDocumentDiagnosticReport, 0, len(res.Items))}
	for _, it := range res.Items {
		p := URIToPath(it.URI)
		if p == "" {
			continue
		}
		entry := WorkspaceDocumentDiagnosticReport{Path: p, Kind: it.Kind, ResultID: it.ResultID}
		if it.Kind != "unchanged" {
			entry.Items = diagnosticsFromWire(it.Items)
		}
		report.Items = append(report.Items, entry)
	}
	return report, nil
}
