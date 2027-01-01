// Package markdown implements the preview model used by the Markdown preview
// tab: a small CommonMark-flavoured block/inline parser (headings, paragraphs,
// emphasis, links, images, lists, blockquotes, fenced code, tables,
// horizontal rules and collapsible <details>/<summary> blocks) that produces
// styled rows ready for wrapping and terminal rendering.
package markdown

import (
	"regexp"
	"strings"
)

// RowKind classifies one logical preview row.
type RowKind int

const (
	RowParagraph RowKind = iota
	RowHeading
	RowCode
	RowQuote
	RowList
	RowHR
	RowImage
	RowDetailsSummary
	RowTable
)

// Span is a run of inline text with shared styling.
type Span struct {
	Text     string
	Heading  int
	Bold     bool
	Italic   bool
	Strike   bool
	Code     bool
	Link     bool
	URL      string
	Image    bool
	ImageSrc string
	ImageAlt string
	Quote    bool
	Marker   bool
}

func (s Span) sameStyle(o Span) bool {
	return s.Heading == o.Heading && s.Bold == o.Bold && s.Italic == o.Italic &&
		s.Strike == o.Strike && s.Code == o.Code && s.Link == o.Link &&
		s.URL == o.URL && s.Image == o.Image && s.ImageSrc == o.ImageSrc &&
		s.ImageAlt == o.ImageAlt && s.Quote == o.Quote && s.Marker == o.Marker
}

// Row is one logical line of the rendered preview document.
type Row struct {
	Kind        RowKind
	Spans       []Span
	Prefix      string
	Indent      int
	Level       int // heading level, quote depth or list depth
	SourceLine  int
	DetailID    int // owning detail for content; parent detail for a summary row (-1 none)
	SummaryID   int // >= 0 when this row is a <details> summary
	DetailsOpen bool
	CodeLang    string
	ImageSrc    string
	ImageAlt    string
}

// Plain returns the unstyled text of the row including its prefix.
func (r Row) Plain() string {
	var b strings.Builder
	if r.Kind == RowHR {
		return "---"
	}
	for i := 0; i < r.Indent; i++ {
		b.WriteString("  ")
	}
	b.WriteString(r.Prefix)
	for _, s := range r.Spans {
		b.WriteString(s.Text)
	}
	return b.String()
}

// Detail describes one <details> block.
type Detail struct {
	ID       int
	Parent   int
	Open     bool
	Title    string
	StartRow int
	EndRow   int
}

// Document is a parsed Markdown preview document.
type Document struct {
	Rows    []Row
	Details []Detail
}

// Collapsed reports whether detail id is collapsed given the tab's explicit
// collapse overrides (missing entries fall back to the HTML open attribute).
func (d *Document) Collapsed(id int, overrides map[int]bool) bool {
	if id < 0 || id >= len(d.Details) {
		return false
	}
	if v, ok := overrides[id]; ok {
		return v
	}
	return !d.Details[id].Open
}

// Hidden reports whether a row is hidden by a collapsed ancestor detail.
func (d *Document) Hidden(r Row, overrides map[int]bool) bool {
	for id := r.DetailID; id >= 0 && id < len(d.Details); id = d.Details[id].Parent {
		if d.Collapsed(id, overrides) {
			return true
		}
	}
	return false
}

// VisibleRows returns the indices of rows not hidden by collapsed details.
func (d *Document) VisibleRows(overrides map[int]bool) []int {
	out := make([]int, 0, len(d.Rows))
	for i, r := range d.Rows {
		if !d.Hidden(r, overrides) {
			out = append(out, i)
		}
	}
	return out
}

var (
	detailsOpenRe = regexp.MustCompile(`(?i)^<details(\s[^>]*)?>`)
	summaryRe     = regexp.MustCompile(`(?is)^<summary(\s[^>]*)?>(.*?)(?:</summary>|$)`)
	headingRe     = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*?))?[ \t]*$`)
	hrRe          = regexp.MustCompile(`^ {0,3}((\*[ \t]*){3,}|(-[ \t]*){3,}|(_[ \t]*){3,})$`)
	listRe        = regexp.MustCompile(`^([ \t]{0,16})([-+*]|\d{1,9}[.)])[ \t]+(.*)$`)
	fenceRe       = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")
	tableSepRe    = regexp.MustCompile(`^ {0,3}\|?[ \t]*:?-{1,}:?[ \t]*(\|[ \t]*:?-{1,}:?[ \t]*)+\|?[ \t]*$`)
)

// Parse parses Markdown source into a preview document.
func Parse(src string) *Document {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	lines := strings.Split(src, "\n")
	d := &Document{}
	type openDetail struct {
		id          int
		summaryDone bool
	}
	var stack []openDetail
	topDetail := func() int {
		if len(stack) == 0 {
			return -1
		}
		return stack[len(stack)-1].id
	}
	parentDetail := func() int {
		if len(stack) < 2 {
			return -1
		}
		return stack[len(stack)-2].id
	}
	appendRow := func(r Row) int {
		d.Rows = append(d.Rows, r)
		return len(d.Rows) - 1
	}
	ensureSummaries := func() {
		for si := range stack {
			if stack[si].summaryDone {
				continue
			}
			id := stack[si].id
			parent := -1
			if si > 0 {
				parent = stack[si-1].id
			}
			appendRow(Row{
				Kind:        RowDetailsSummary,
				Spans:       []Span{{Text: "Details", Marker: true}},
				SourceLine:  d.Details[id].StartRow,
				DetailID:    parent,
				SummaryID:   id,
				DetailsOpen: d.Details[id].Open,
			})
			stack[si].summaryDone = true
		}
	}
	emit := func(r Row) {
		if r.Kind == RowDetailsSummary {
			appendRow(r)
			return
		}
		ensureSummaries()
		r.DetailID = topDetail()
		r.SummaryID = -1
		appendRow(r)
	}
	emitBlank := func(line int) {
		if len(d.Rows) > 0 && len(d.Rows[len(d.Rows)-1].Spans) == 0 &&
			d.Rows[len(d.Rows)-1].Kind == RowParagraph && d.Rows[len(d.Rows)-1].Prefix == "" &&
			d.Rows[len(d.Rows)-1].SummaryID < 0 {
			return
		}
		emit(Row{Kind: RowParagraph, SourceLine: line})
	}

	for i := 0; i < len(lines); {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		leftTrim := strings.TrimLeft(line, " \t")

		// HTML comments.
		if strings.HasPrefix(trimmed, "<!--") {
			for i < len(lines) && !strings.Contains(lines[i], "-->") {
				i++
			}
			i++
			continue
		}
		// Details blocks.
		if m := detailsOpenRe.FindStringSubmatch(trimmed); m != nil {
			attrs := strings.ToLower(m[1])
			open := regexp.MustCompile(`\bopen\b`).MatchString(attrs)
			id := len(d.Details)
			parent := topDetail()
			d.Details = append(d.Details, Detail{ID: id, Parent: parent, Open: open, StartRow: len(d.Rows), EndRow: -1})
			stack = append(stack, openDetail{id: id})
			rest := trimmed[len(m[0]):]
			if rest != "" {
				if sm := summaryRe.FindStringSubmatch(rest); sm != nil {
					title := strings.TrimSpace(stripTags(sm[2]))
					d.Details[id].Title = title
					spans := parseInline(title)
					appendRow(Row{
						Kind:        RowDetailsSummary,
						Spans:       spans,
						SourceLine:  i,
						DetailID:    parentDetail(),
						SummaryID:   id,
						DetailsOpen: open,
					})
					stack[len(stack)-1].summaryDone = true
				}
			}
			i++
			continue
		}
		if strings.HasPrefix(strings.ToLower(trimmed), "</details>") {
			if len(stack) > 0 {
				id := stack[len(stack)-1].id
				d.Details[id].EndRow = len(d.Rows) - 1
				stack = stack[:len(stack)-1]
			}
			i++
			continue
		}
		if len(stack) > 0 && summaryRe.MatchString(trimmed) {
			sm := summaryRe.FindStringSubmatch(trimmed)
			id := stack[len(stack)-1].id
			title := strings.TrimSpace(stripTags(sm[2]))
			if title == "" {
				title = "Details"
			}
			d.Details[id].Title = title
			appendRow(Row{
				Kind:        RowDetailsSummary,
				Spans:       parseInline(title),
				SourceLine:  i,
				DetailID:    parentDetail(),
				SummaryID:   id,
				DetailsOpen: d.Details[id].Open,
			})
			stack[len(stack)-1].summaryDone = true
			i++
			continue
		}
		// Fenced code blocks.
		if m := fenceRe.FindStringSubmatch(line); m != nil {
			fence := m[1]
			lang := strings.TrimSpace(m[2])
			ensureSummaries()
			i++
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				if strings.HasPrefix(t, fence[:1]) && len(t) >= len(fence) && strings.Trim(t, fence[:1]) == "" {
					i++
					break
				}
				emit(Row{Kind: RowCode, Spans: []Span{{Text: lines[i], Code: true}}, SourceLine: i, CodeLang: lang})
				i++
			}
			if i < len(lines) && strings.TrimSpace(lines[i]) == "" {
				i++
			}
			continue
		}
		if trimmed == "" {
			emitBlank(i)
			i++
			continue
		}
		// ATX headings.
		if m := headingRe.FindStringSubmatch(line); m != nil {
			level := len(m[1])
			text := strings.TrimSpace(m[2])
			text = strings.TrimSpace(strings.TrimRight(text, "#"))
			spans := parseInline(text)
			for si := range spans {
				spans[si].Heading = level
			}
			emit(Row{Kind: RowHeading, Spans: spans, Level: level, SourceLine: i})
			i++
			continue
		}
		// Setext headings.
		if i+1 < len(lines) && !strings.HasPrefix(leftTrim, ">") && !listRe.MatchString(line) &&
			len(strings.TrimSpace(lines[i+1])) > 0 {
			nxt := strings.TrimSpace(lines[i+1])
			if isSetextUnderline(nxt, '=') || isSetextUnderline(nxt, '-') {
				level := 1
				if nxt[0] == '-' {
					level = 2
				}
				spans := parseInline(trimmed)
				for si := range spans {
					spans[si].Heading = level
				}
				emit(Row{Kind: RowHeading, Spans: spans, Level: level, SourceLine: i})
				i += 2
				continue
			}
		}
		if hrRe.MatchString(line) {
			emit(Row{Kind: RowHR, SourceLine: i})
			i++
			continue
		}
		// Blockquotes.
		if strings.HasPrefix(leftTrim, ">") {
			depth := 0
			rest := leftTrim
			for strings.HasPrefix(rest, ">") {
				depth++
				rest = strings.TrimPrefix(rest, ">")
				rest = strings.TrimPrefix(rest, " ")
			}
			spans := parseInline(strings.TrimSpace(rest))
			for si := range spans {
				spans[si].Quote = true
			}
			emit(Row{Kind: RowQuote, Spans: spans, Prefix: strings.Repeat("│ ", depth), Level: depth, SourceLine: i})
			i++
			continue
		}
		// Lists (including task lists).
		if m := listRe.FindStringSubmatch(line); m != nil {
			indentSpaces := 0
			for _, r := range m[1] {
				if r == '\t' {
					indentSpaces += 4
				} else {
					indentSpaces++
				}
			}
			depth := indentSpaces / 2
			content := m[3]
			prefix := "• "
			if len(m[2]) > 0 && m[2][0] >= '0' && m[2][0] <= '9' {
				prefix = m[2] + " "
			}
			lower := strings.ToLower(content)
			if strings.HasPrefix(lower, "[ ] ") {
				prefix = "☐ "
				content = content[4:]
			} else if strings.HasPrefix(lower, "[x] ") {
				prefix = "☑ "
				content = content[4:]
			}
			emit(Row{Kind: RowList, Spans: parseInline(content), Prefix: prefix, Indent: depth, Level: depth, SourceLine: i})
			i++
			continue
		}
		// Simple pipe tables.
		if strings.Contains(line, "|") && i+1 < len(lines) && tableSepRe.MatchString(lines[i+1]) {
			header := splitTableRow(line)
			if len(header) > 0 {
				emit(tableRow(header, true, i))
				i += 2
				for i < len(lines) && strings.Contains(lines[i], "|") && strings.TrimSpace(lines[i]) != "" {
					cells := splitTableRow(lines[i])
					emit(tableRow(cells, false, i))
					i++
				}
				continue
			}
		}
		// Paragraph: gather consecutive plain lines and join them with spaces.
		start := i
		parts := []string{trimmed}
		i++
		for i < len(lines) {
			next := lines[i]
			nt := strings.TrimSpace(next)
			if nt == "" || isBlockStart(next) {
				break
			}
			if i+1 < len(lines) {
				n2 := strings.TrimSpace(lines[i+1])
				if isSetextUnderline(n2, '=') || isSetextUnderline(n2, '-') {
					break
				}
			}
			parts = append(parts, nt)
			i++
		}
		text := strings.Join(parts, " ")
		spans := parseInline(text)
		if len(spans) == 1 && spans[0].Image {
			emit(Row{Kind: RowImage, Spans: spans, SourceLine: start, ImageSrc: spans[0].ImageSrc, ImageAlt: spans[0].ImageAlt})
			continue
		}
		emit(Row{Kind: RowParagraph, Spans: spans, SourceLine: start})
	}

	if len(stack) > 0 {
		for _, od := range stack {
			d.Details[od.id].EndRow = len(d.Rows) - 1
		}
	}
	// Trim leading/trailing blank rows.
	for len(d.Rows) > 0 && d.Rows[0].Kind == RowParagraph && len(d.Rows[0].Spans) == 0 {
		d.Rows = d.Rows[1:]
		for i := range d.Details {
			d.Details[i].StartRow--
			d.Details[i].EndRow--
		}
	}
	for len(d.Rows) > 0 {
		last := d.Rows[len(d.Rows)-1]
		if last.Kind == RowParagraph && len(last.Spans) == 0 {
			d.Rows = d.Rows[:len(d.Rows)-1]
		} else {
			break
		}
	}
	return d
}

func isSetextUnderline(s string, ch byte) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] != ch {
			return false
		}
	}
	return true
}

func isBlockStart(line string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return true
	}
	left := strings.TrimLeft(line, " \t")
	return fenceRe.MatchString(line) || headingRe.MatchString(line) || hrRe.MatchString(line) ||
		strings.HasPrefix(left, ">") || listRe.MatchString(line) ||
		detailsOpenRe.MatchString(trimmed) || summaryRe.MatchString(trimmed) ||
		strings.HasPrefix(strings.ToLower(trimmed), "</details>") || strings.HasPrefix(trimmed, "<!--")
}

func stripTags(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch r {
		case '<':
			in = true
		case '>':
			in = false
		default:
			if !in {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

func splitTableRow(line string) []string {
	s := strings.TrimSpace(line)
	s = strings.TrimPrefix(s, "|")
	s = strings.TrimSuffix(s, "|")
	var cells []string
	var cur strings.Builder
	esc := false
	for _, r := range s {
		if esc {
			cur.WriteRune(r)
			esc = false
			continue
		}
		if r == '\\' {
			esc = true
			continue
		}
		if r == '|' {
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteRune(r)
	}
	cells = append(cells, strings.TrimSpace(cur.String()))
	return cells
}

func tableRow(cells []string, header bool, line int) Row {
	spans := make([]Span, 0, len(cells)*2)
	for i, cell := range cells {
		if i > 0 {
			spans = append(spans, Span{Text: " │ ", Marker: true})
		}
		cs := parseInline(cell)
		for si := range cs {
			if header {
				cs[si].Bold = true
			}
		}
		spans = append(spans, cs...)
	}
	return Row{Kind: RowTable, Spans: spans, SourceLine: line}
}

// --- inline parsing ---

func appendSpan(out *[]Span, s Span) {
	if s.Text == "" {
		return
	}
	if n := len(*out); n > 0 && (*out)[n-1].sameStyle(s) {
		(*out)[n-1].Text += s.Text
		return
	}
	*out = append(*out, s)
}

// parseInline parses inline Markdown constructs into styled spans.
func parseInline(s string) []Span {
	return parseInlineRunes([]rune(s), true, 0)
}

func parseInlineRunes(rs []rune, allowLinks bool, depth int) []Span {
	if depth > 12 {
		return []Span{{Text: string(rs)}}
	}
	var out []Span
	plain := func(r rune) { appendSpan(&out, Span{Text: string(r)}) }
	for i := 0; i < len(rs); {
		r := rs[i]
		// Backslash escape.
		if r == '\\' && i+1 < len(rs) {
			plain(rs[i+1])
			i += 2
			continue
		}
		// Code span.
		if r == '`' {
			n := 1
			for i+n < len(rs) && rs[i+n] == '`' {
				n++
			}
			end := -1
			for j := i + n; j < len(rs); j++ {
				if rs[j] == '`' {
					k := 1
					for j+k < len(rs) && rs[j+k] == '`' {
						k++
					}
					if k == n {
						end = j
						break
					}
					j += k - 1
				}
			}
			if end > i+n {
				text := string(rs[i+n : end])
				if len(text) >= 2 && strings.HasPrefix(text, " ") && strings.HasSuffix(text, " ") && strings.TrimSpace(text) != "" {
					text = text[1 : len(text)-1]
				}
				appendSpan(&out, Span{Text: text, Code: true})
				i = end + n
				continue
			}
			plain(r)
			i++
			continue
		}
		// Images.
		if r == '!' && i+1 < len(rs) && rs[i+1] == '[' {
			if alt, dest, next, ok := parseLinkLike(rs, i+1); ok {
				appendSpan(&out, Span{Text: alt, Image: true, ImageSrc: dest, ImageAlt: alt})
				i = next
				continue
			}
		}
		// Links.
		if allowLinks && r == '[' {
			if text, dest, next, ok := parseLinkLike(rs, i); ok {
				inner := parseInlineRunes([]rune(text), false, depth+1)
				for k := range inner {
					if !inner[k].Link {
						inner[k].Link = true
						inner[k].URL = dest
					}
				}
				if len(inner) == 0 {
					inner = []Span{{Text: dest, Link: true, URL: dest}}
				}
				for _, sp := range inner {
					appendSpan(&out, sp)
				}
				i = next
				continue
			}
		}
		// Autolinks.
		if r == '<' {
			if j := indexRune(rs, i+1, '>'); j > i+1 {
				inner := string(rs[i+1 : j])
				lower := strings.ToLower(inner)
				if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:") {
					appendSpan(&out, Span{Text: inner, Link: true, URL: inner})
					i = j + 1
					continue
				}
			}
		}
		// Strong / emphasis / strike.
		if r == '~' && i+1 < len(rs) && rs[i+1] == '~' {
			if j := findClosing(rs, i+2, "~~"); j > i+2 {
				inner := parseInlineRunes(rs[i+2:j], allowLinks, depth+1)
				for k := range inner {
					inner[k].Strike = true
					appendSpan(&out, inner[k])
				}
				i = j + 2
				continue
			}
		}
		if r == '*' || r == '_' {
			double := i+1 < len(rs) && rs[i+1] == r
			if double {
				if j := findClosing(rs, i+2, string([]rune{r, r})); j > i+2 {
					inner := parseInlineRunes(rs[i+2:j], allowLinks, depth+1)
					for k := range inner {
						inner[k].Bold = true
						appendSpan(&out, inner[k])
					}
					i = j + 2
					continue
				}
			}
			if i+1 < len(rs) && !isSpaceRune(rs[i+1]) && rs[i+1] != r {
				if j := findClosing(rs, i+1, string(r)); j > i+1 && !isSpaceRune(rs[j-1]) {
					inner := parseInlineRunes(rs[i+1:j], allowLinks, depth+1)
					for k := range inner {
						inner[k].Italic = true
						appendSpan(&out, inner[k])
					}
					i = j + 1
					continue
				}
			}
		}
		plain(r)
		i++
	}
	return out
}

func parseLinkLike(rs []rune, start int) (text, dest string, next int, ok bool) {
	if start >= len(rs) || rs[start] != '[' {
		return "", "", 0, false
	}
	depth := 0
	closeBracket := -1
	for i := start; i < len(rs); i++ {
		if rs[i] == '\\' && i+1 < len(rs) {
			i++
			continue
		}
		if rs[i] == '[' {
			depth++
		} else if rs[i] == ']' {
			depth--
			if depth == 0 {
				closeBracket = i
				break
			}
		}
	}
	if closeBracket < 0 || closeBracket+1 >= len(rs) || rs[closeBracket+1] != '(' {
		return "", "", 0, false
	}
	parenDepth := 0
	closeParen := -1
	for i := closeBracket + 1; i < len(rs); i++ {
		if rs[i] == '\\' && i+1 < len(rs) {
			i++
			continue
		}
		if rs[i] == '(' {
			parenDepth++
		} else if rs[i] == ')' {
			parenDepth--
			if parenDepth == 0 {
				closeParen = i
				break
			}
		}
	}
	if closeParen < 0 {
		return "", "", 0, false
	}
	rawDest := strings.TrimSpace(string(rs[closeBracket+2 : closeParen]))
	// Drop optional title: [text](url "title").
	if sp := strings.IndexAny(rawDest, " \t"); sp >= 0 {
		rawDest = rawDest[:sp]
	}
	rawDest = strings.TrimPrefix(rawDest, "<")
	rawDest = strings.TrimSuffix(rawDest, ">")
	text = string(rs[start+1 : closeBracket])
	return text, rawDest, closeParen + 1, true
}

func findClosing(rs []rune, from int, delim string) int {
	dr := []rune(delim)
	for i := from; i+len(dr) <= len(rs); i++ {
		if rs[i] == '\\' {
			i++
			continue
		}
		match := true
		for k := range dr {
			if rs[i+k] != dr[k] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

func indexRune(rs []rune, from int, target rune) int {
	for i := from; i < len(rs); i++ {
		if rs[i] == target {
			return i
		}
	}
	return -1
}

func isSpaceRune(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r'
}
