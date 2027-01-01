package markdown

import (
	"strings"
	"testing"
)

func rowTexts(d *Document) []string {
	out := make([]string, 0, len(d.Rows))
	for _, r := range d.Rows {
		out = append(out, r.Plain())
	}
	return out
}

func TestParseBlocksAndInline(t *testing.T) {
	src := "# Title **bold**\n\n" +
		"A paragraph with *italic*, `code`, ~~gone~~ and [link](https://example.com).\n" +
		"Second line continues.\n\n" +
		"- first\n  - nested `x`\n- [x] done task\n- [ ] open task\n\n" +
		"> quoted **text**\n\n" +
		"```go\nfmt.Println(\"hi\")\n```\n\n" +
		"| Name | Value |\n| --- | --- |\n| a | 1 |\n\n" +
		"---\n\n" +
		"![alt text](img/pic.png)\n"
	d := Parse(src)
	texts := strings.Join(rowTexts(d), "\n")
	for _, want := range []string{
		"Title bold", "A paragraph with italic, code, gone and link.",
		"Second line continues.", "• first", "• nested x", "☑ done task", "☐ open task",
		"│ quoted text", `fmt.Println("hi")`, "Name │ Value", "a │ 1", "alt text",
	} {
		if !strings.Contains(texts, want) {
			t.Errorf("parsed rows missing %q:\n%s", want, texts)
		}
	}
	// Heading inline bold and paragraph link URL are preserved.
	if len(d.Rows) == 0 || d.Rows[0].Kind != RowHeading || d.Rows[0].Level != 1 {
		t.Fatalf("first row = %+v", d.Rows[0])
	}
	foundBold, foundLink, foundCode := false, false, false
	for _, r := range d.Rows {
		for _, s := range r.Spans {
			if s.Bold && strings.Contains(s.Text, "bold") {
				foundBold = true
			}
			if s.Link && s.URL == "https://example.com" {
				foundLink = true
			}
			if s.Code && s.Text == "code" {
				foundCode = true
			}
		}
	}
	if !foundBold || !foundLink || !foundCode {
		t.Fatalf("inline styles bold=%v link=%v code=%v", foundBold, foundLink, foundCode)
	}
	var imageRow *Row
	for i := range d.Rows {
		if d.Rows[i].Kind == RowImage {
			imageRow = &d.Rows[i]
		}
	}
	if imageRow == nil || imageRow.ImageSrc != "img/pic.png" || imageRow.ImageAlt != "alt text" {
		t.Fatalf("image row = %+v", imageRow)
	}
	if !strings.Contains(texts, "nested x") {
		t.Errorf("nested list item missing:\n%s", texts)
	}
}

func TestDetailsCollapseAndNesting(t *testing.T) {
	src := "Before\n\n" +
		"<details>\n<summary>More info</summary>\n\nHidden **body**\n\n" +
		"<details open>\n<summary>Nested</summary>\n\nInner text\n</details>\n\n" +
		"After body\n</details>\n\nAfter\n"
	d := Parse(src)
	if len(d.Details) != 2 {
		t.Fatalf("details = %d, want 2: %+v", len(d.Details), d.Details)
	}
	// Outer is closed by default; nested has open attr.
	if d.Details[0].Open || !d.Details[1].Open || d.Details[1].Parent != 0 {
		t.Fatalf("detail metadata = %+v", d.Details)
	}
	visible := d.VisibleRows(nil)
	visText := make([]string, 0, len(visible))
	for _, idx := range visible {
		visText = append(visText, d.Rows[idx].Plain())
	}
	joined := strings.Join(visText, "|")
	if !strings.Contains(joined, "More info") || strings.Contains(joined, "Hidden body") || strings.Contains(joined, "After body") {
		t.Fatalf("default visible rows = %q", joined)
	}
	if strings.Contains(joined, "Outer") {
		t.Fatal("unexpected text")
	}
	// Opening outer reveals body and nested summary (nested itself open).
	opened := d.VisibleRows(map[int]bool{0: false})
	joined = strings.Join(rowTextsOf(d, opened), "|")
	for _, want := range []string{"Hidden body", "Nested", "Inner text", "After body"} {
		if !strings.Contains(joined, want) {
			t.Errorf("opened outer missing %q: %s", want, joined)
		}
	}
	// Collapsing nested hides inner only.
	closedNested := rowTextsOf(d, d.VisibleRows(map[int]bool{0: false, 1: true}))
	joined = strings.Join(closedNested, "|")
	if strings.Contains(joined, "Inner text") || !strings.Contains(joined, "Hidden body") {
		t.Fatalf("closed nested visible = %s", joined)
	}
	// Summary rows never belong to their own detail's hidden set.
	for _, r := range d.Rows {
		if r.Kind == RowDetailsSummary && r.SummaryID == 0 && r.DetailID != -1 {
			t.Fatalf("outer summary DetailID = %d, want -1", r.DetailID)
		}
	}
}

func rowTextsOf(d *Document, ids []int) []string {
	out := make([]string, 0, len(ids))
	for _, i := range ids {
		out = append(out, d.Rows[i].Plain())
	}
	return out
}

func TestInlineEdgeCasesAndEscapes(t *testing.T) {
	d := Parse("\\*not italic\\* and **a *b* c** and <https://example.org> and [**bold link**](https://x.test/a_(b))")
	var text strings.Builder
	for _, r := range d.Rows {
		for _, s := range r.Spans {
			text.WriteString(s.Text)
		}
	}
	if !strings.Contains(text.String(), "*not italic*") {
		t.Fatalf("escape failed: %q", text.String())
	}
	foundAuto := false
	for _, s := range d.Rows[0].Spans {
		if s.Link && s.URL == "https://example.org" {
			foundAuto = true
		}
	}
	if !foundAuto {
		t.Fatalf("autolink missing: %+v", d.Rows[0].Spans)
	}
}

func TestDetailsWithoutSummaryGetsDefault(t *testing.T) {
	d := Parse("<details>\nBody only\n</details>")
	if len(d.Rows) < 2 || d.Rows[0].Kind != RowDetailsSummary || d.Rows[0].Plain() != "Details" {
		t.Fatalf("rows = %+v", d.Rows)
	}
	if vis := d.VisibleRows(nil); len(vis) != 1 || d.Rows[vis[0]].Kind != RowDetailsSummary {
		t.Fatalf("visible = %+v", vis)
	}
	if vis := d.VisibleRows(map[int]bool{0: false}); len(vis) != 2 {
		t.Fatalf("open visible = %+v", vis)
	}
}
