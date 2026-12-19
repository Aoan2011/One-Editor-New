package keymap

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// Context holds contextual keys evaluated by when clauses, for example
// "editorTextFocus": true or "activeViewlet": "explorer".
type Context map[string]any

// Get returns the context value for key.
func (c Context) Get(key string) (any, bool) {
	v, ok := c[key]
	return v, ok
}

// IsTrue evaluates the truthiness of key.
func (c Context) IsTrue(key string) bool {
	return truthy(c[key])
}

func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case int:
		return t != 0
	case float64:
		return t != 0
	default:
		return true
	}
}

func stringify(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case bool:
		if t {
			return "true"
		}
		return "false"
	case string:
		return t
	case int:
		return strconv.Itoa(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return fmt.Sprint(v)
	}
}

type tokKind int

const (
	tokIdent tokKind = iota
	tokString
	tokNumber
	tokLParen
	tokRParen
	tokAnd
	tokOr
	tokNot
	tokEq
	tokNe
	tokEOF
)

type token struct {
	kind tokKind
	text string
}

func lexWhen(expr string) ([]token, error) {
	var out []token
	for i := 0; i < len(expr); {
		ch := expr[i]
		switch {
		case ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r':
			i++
		case ch == '(':
			out = append(out, token{kind: tokLParen, text: "("})
			i++
		case ch == ')':
			out = append(out, token{kind: tokRParen, text: ")"})
			i++
		case ch == '&' && i+1 < len(expr) && expr[i+1] == '&':
			out = append(out, token{kind: tokAnd, text: "&&"})
			i += 2
		case ch == '|' && i+1 < len(expr) && expr[i+1] == '|':
			out = append(out, token{kind: tokOr, text: "||"})
			i += 2
		case ch == '!' && i+1 < len(expr) && expr[i+1] == '=':
			out = append(out, token{kind: tokNe, text: "!="})
			i += 2
		case ch == '!':
			out = append(out, token{kind: tokNot, text: "!"})
			i++
		case ch == '=' && i+1 < len(expr) && expr[i+1] == '=':
			out = append(out, token{kind: tokEq, text: "=="})
			i += 2
		case ch == '=':
			out = append(out, token{kind: tokEq, text: "=="})
			i++
		case ch == '\'' || ch == '"':
			quote := ch
			j := i + 1
			for j < len(expr) && expr[j] != quote {
				if expr[j] == '\\' && j+1 < len(expr) {
					j++
				}
				j++
			}
			if j >= len(expr) {
				return nil, fmt.Errorf("when clause: unterminated string")
			}
			raw := expr[i+1 : j]
			raw = strings.ReplaceAll(raw, "\\'", "'")
			raw = strings.ReplaceAll(raw, `\"`, `"`)
			out = append(out, token{kind: tokString, text: raw})
			i = j + 1
		case ch >= '0' && ch <= '9':
			j := i
			for j < len(expr) && (expr[j] >= '0' && expr[j] <= '9' || expr[j] == '.') {
				j++
			}
			out = append(out, token{kind: tokNumber, text: expr[i:j]})
			i = j
		case unicode.IsLetter(rune(ch)) || ch == '_' || ch == '$' || ch == '-' || ch == '.' || ch == ':' || ch == '/':
			j := i + 1
			for j < len(expr) {
				r := rune(expr[j])
				if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '$' || r == '-' || r == '.' || r == ':' || r == '/' || r == '*' || r == '[' || r == ']' {
					j++
					continue
				}
				break
			}
			out = append(out, token{kind: tokIdent, text: expr[i:j]})
			i = j
		default:
			return nil, fmt.Errorf("when clause: unexpected character %q", string(ch))
		}
	}
	out = append(out, token{kind: tokEOF})
	return out, nil
}

type whenParser struct {
	toks []token
	pos  int
	ctx  Context
}

// EvalWhen evaluates a when clause against ctx. An empty clause is true. A
// malformed clause is false.
func EvalWhen(expr string, ctx Context) bool {
	if strings.TrimSpace(expr) == "" {
		return true
	}
	toks, err := lexWhen(expr)
	if err != nil {
		return false
	}
	p := &whenParser{toks: toks, ctx: ctx}
	v, err := p.parseOr()
	if err != nil || p.peek().kind != tokEOF {
		return false
	}
	return v
}

// ValidateWhen reports syntax errors in a when clause.
func ValidateWhen(expr string) error {
	if strings.TrimSpace(expr) == "" {
		return nil
	}
	toks, err := lexWhen(expr)
	if err != nil {
		return err
	}
	p := &whenParser{toks: toks}
	if _, err := p.parseOr(); err != nil {
		return err
	}
	if p.peek().kind != tokEOF {
		return fmt.Errorf("when clause: unexpected %q", p.peek().text)
	}
	return nil
}

func (p *whenParser) peek() token { return p.toks[p.pos] }

func (p *whenParser) next() token {
	t := p.toks[p.pos]
	if p.pos < len(p.toks)-1 {
		p.pos++
	}
	return t
}

func (p *whenParser) parseOr() (bool, error) {
	left, err := p.parseAnd()
	if err != nil {
		return false, err
	}
	for p.peek().kind == tokOr {
		p.next()
		// Do not short-circuit parsing: syntax must be validated everywhere.
		right, err := p.parseAnd()
		if err != nil {
			return false, err
		}
		left = left || right
	}
	return left, nil
}

func (p *whenParser) parseAnd() (bool, error) {
	left, err := p.parseUnary()
	if err != nil {
		return false, err
	}
	for p.peek().kind == tokAnd {
		p.next()
		right, err := p.parseUnary()
		if err != nil {
			return false, err
		}
		left = left && right
	}
	return left, nil
}

func (p *whenParser) parseUnary() (bool, error) {
	if p.peek().kind == tokNot {
		p.next()
		v, err := p.parseUnary()
		if err != nil {
			return false, err
		}
		return !v, nil
	}
	if p.peek().kind == tokLParen {
		p.next()
		v, err := p.parseOr()
		if err != nil {
			return false, err
		}
		if p.peek().kind != tokRParen {
			return false, fmt.Errorf("when clause: missing )")
		}
		p.next()
		return v, nil
	}
	return p.parseAtom()
}

func (p *whenParser) parseValue() (string, error) {
	t := p.next()
	switch t.kind {
	case tokString, tokNumber:
		return t.text, nil
	case tokIdent:
		switch t.text {
		case "true", "false":
			return t.text, nil
		}
		// A bare word on the right-hand side is a literal.
		return t.text, nil
	default:
		return "", fmt.Errorf("when clause: expected value, got %q", t.text)
	}
}

func (p *whenParser) parseAtom() (bool, error) {
	t := p.next()
	switch t.kind {
	case tokString:
		return t.text != "", nil
	case tokNumber:
		return t.text != "0" && t.text != "0.0", nil
	case tokIdent:
		switch t.text {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
		// Comparison?
		if p.peek().kind == tokEq || p.peek().kind == tokNe {
			op := p.next().kind
			val, err := p.parseValue()
			if err != nil {
				return false, err
			}
			actual, _ := p.ctx.Get(t.text)
			eq := stringify(actual) == val
			if op == tokNe {
				return !eq, nil
			}
			return eq, nil
		}
		v, ok := p.ctx.Get(t.text)
		if !ok {
			return false, nil
		}
		return truthy(v), nil
	default:
		return false, fmt.Errorf("when clause: unexpected %q", t.text)
	}
}
