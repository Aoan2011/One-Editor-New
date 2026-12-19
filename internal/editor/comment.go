package editor

import (
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/core"
)

// CommentSyntax is the line comment delimiter pair for one language. Postfix
// is empty for end-of-line comments ("//", "#"); languages such as HTML and
// CSS wrap the line instead ("<!--" ... "-->").
type CommentSyntax struct {
	Prefix  string
	Postfix string
}

// CommentSyntaxForLang returns the comment delimiters for a language id or
// file extension, falling back to "//".
func CommentSyntaxForLang(lang string) CommentSyntax {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "awk", "cmake", "coffee", "coffeescript", "crystal", "desktop", "docker", "dockerfile",
		"dotenv", "elixir", "fish", "gdscript", "gherkin", "graphql", "hcl", "julia",
		"make", "makefile", "mojo", "nix", "nushell", "perl", "pwsh", "puppet", "python",
		"r", "ruby", "shellscript", "shell", "sh", "bash", "zsh", "systemd", "terraform", "toml", "yaml", "yml":
		return CommentSyntax{Prefix: "#"}
	case "elm", "haskell", "lean", "lua", "plsql", "sql", "vhdl", "ada", "hs":
		return CommentSyntax{Prefix: "--"}
	case "angular-html", "html", "html-derivative", "markdown", "md", "svelte", "xml", "xsl", "svg", "vue":
		return CommentSyntax{Prefix: "<!--", Postfix: "-->"}
	case "css", "less", "scss":
		return CommentSyntax{Prefix: "/*", Postfix: "*/"}
	case "coq", "ocaml":
		return CommentSyntax{Prefix: "(*", Postfix: "*)"}
	case "jinja", "twig":
		return CommentSyntax{Prefix: "{#", Postfix: "#}"}
	case "ahk", "clojure", "common-lisp", "fennel", "hy", "ini", "reg", "scheme", "lisp", "elisp":
		return CommentSyntax{Prefix: ";"}
	case "bat", "batch", "cmd":
		return CommentSyntax{Prefix: "REM"}
	case "bibtex", "erlang", "tex", "latex":
		return CommentSyntax{Prefix: "%"}
	case "vb", "vbnet", "vbs":
		return CommentSyntax{Prefix: "'"}
	case "viml", "vim":
		return CommentSyntax{Prefix: "\""}
	default:
		return CommentSyntax{Prefix: "//"}
	}
}

// ToggleComment comments or uncomments the current line or every line covered
// by the selection using the delimiters of lang. Blank lines are skipped. The
// whole change is one undo step.
func (b *Buffer) ToggleComment(lang string) bool {
	return b.ToggleCommentWith(CommentSyntaxForLang(lang))
}

// ToggleCommentWith is ToggleComment with explicit delimiters.
func (b *Buffer) ToggleCommentWith(syn CommentSyntax) bool {
	if syn.Prefix == "" {
		return false
	}
	b.collapseForLineOp()
	start, end, hasSel := b.selectedLineRange()
	n := len(b.Doc.Lines)
	if !hasSel {
		start, end = b.Cursor.Line, b.Cursor.Line
	}
	if start < 0 {
		start = 0
	}
	if end >= n {
		end = n - 1
	}
	// Collect non-blank lines in the range.
	var idxs []int
	for i := start; i <= end; i++ {
		if strings.TrimSpace(b.Doc.Lines[i]) != "" {
			idxs = append(idxs, i)
		}
	}
	if len(idxs) == 0 {
		// Commenting an empty line inserts the prefix at the indentation.
		line := min(max(b.Cursor.Line, 0), n-1)
		ind := min(b.Cursor.Col, b.Doc.RuneLen(line))
		if b.AutoIndent && !hasSel {
			ind = len([]rune(leadingWhitespace(b.Doc.Lines[line])))
		}
		edit := Edit{
			Start: core.Pos{Line: line, Col: ind},
			End:   core.Pos{Line: line, Col: ind},
			Text:  commentPrefix(syn) + syn.Postfix,
		}
		return b.ApplyEdits([]Edit{edit})
	}
	allCommented := true
	for _, i := range idxs {
		if !lineCommented(b.Doc.Lines[i], syn) {
			allCommented = false
			break
		}
	}
	oldCol := b.Cursor.Col
	oldLine := b.Cursor.Line
	edits := make([]Edit, 0, len(idxs))
	for _, i := range idxs {
		line := b.Doc.Lines[i]
		if allCommented {
			nl, _, _ := uncommentLine(line, syn)
			edits = append(edits, Edit{Start: core.Pos{Line: i, Col: 0}, End: core.Pos{Line: i, Col: b.Doc.RuneLen(i)}, Text: nl})
			continue
		}
		indentLen := len([]rune(leadingWhitespace(line)))
		prefix := commentPrefix(syn)
		text := line
		if syn.Postfix != "" {
			body := strings.TrimRight(string([]rune(line)[indentLen:]), " \t")
			if body == "" {
				continue
			}
			text = string([]rune(line)[:indentLen]) + prefix + body + " " + syn.Postfix
		} else {
			text = string([]rune(line)[:indentLen]) + prefix + string([]rune(line)[indentLen:])
		}
		edits = append(edits, Edit{Start: core.Pos{Line: i, Col: 0}, End: core.Pos{Line: i, Col: b.Doc.RuneLen(i)}, Text: text})
	}
	if len(edits) == 0 {
		return false
	}
	if !b.ApplyEdits(edits) {
		return false
	}
	line := min(oldLine, len(b.Doc.Lines)-1)
	b.Cursor = core.Pos{Line: line, Col: min(oldCol, b.Doc.RuneLen(line))}
	b.Sel.Active = false
	b.goalCol = -1
	return true
}

func commentPrefix(syn CommentSyntax) string {
	if syn.Postfix != "" {
		return syn.Prefix + " "
	}
	if strings.HasPrefix(syn.Prefix, "REM") {
		return syn.Prefix + " "
	}
	return syn.Prefix + " "
}

func lineCommented(line string, syn CommentSyntax) bool {
	trimmed := strings.TrimLeft(line, " \t")
	if !strings.HasPrefix(trimmed, syn.Prefix) {
		return false
	}
	if syn.Postfix != "" {
		return strings.HasSuffix(strings.TrimRight(trimmed, " \t"), syn.Postfix)
	}
	return true
}

func uncommentLine(line string, syn CommentSyntax) (string, int, bool) {
	lead := leadingWhitespace(line)
	rest := line[len(lead):]
	if !strings.HasPrefix(rest, syn.Prefix) {
		return line, 0, false
	}
	body := rest[len(syn.Prefix):]
	if strings.HasPrefix(syn.Prefix, "REM") {
		body = strings.TrimPrefix(body, " ")
	} else if strings.HasPrefix(body, " ") {
		body = body[1:]
	}
	if syn.Postfix != "" {
		body = strings.TrimRight(body, " \t")
		if strings.HasSuffix(body, syn.Postfix) {
			body = strings.TrimSuffix(body, syn.Postfix)
			body = strings.TrimRight(body, " \t")
			if body != "" {
				body = strings.TrimPrefix(body, " ")
			}
		}
	}
	return lead + body, len(lead), true
}
