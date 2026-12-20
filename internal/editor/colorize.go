package editor

// bracketDepthMod is the number of distinct bracket colors (depth is reported
// modulo this value).
const bracketDepthMod = 8

// BracketHit is one bracket rune and its pair nesting depth. Col is a rune
// column.
type BracketHit struct {
	Col   int
	Depth int // 0-based nesting depth, clamped to 0..7 (depth mod 8) for coloring
}

// bracketFrame is a pending opener on the bracket stack.
type bracketFrame struct {
	open  rune
	depth int // raw stack depth at push time
}

// ColorizeBrackets scans all lines as one stream of ()[]{} (no string/comment
// awareness), matching brackets with a stack. Each matched opener and closer
// gets the same depth: the opener's stack depth before pushing (0 for outermost),
// so nested pairs increase depth. Unmatched closers and openers get the depth
// they would have at that point. Depth is reported modulo 8 (0..7).
//
// Lines without brackets yield nil. The returned slice has len(lines); hits on
// each line are sorted by Col ascending.
func ColorizeBrackets(lines []string) [][]BracketHit {
	if len(lines) == 0 {
		return nil
	}
	out := make([][]BracketHit, len(lines))
	var stack []bracketFrame
	for li, line := range lines {
		for col, r := range []rune(line) {
			switch r {
			case '(', '[', '{':
				depth := len(stack)
				out[li] = append(out[li], BracketHit{Col: col, Depth: depth % bracketDepthMod})
				stack = append(stack, bracketFrame{open: r, depth: depth})
			case ')', ']', '}':
				want := matchingOpen(r)
				if n := len(stack); n > 0 && stack[n-1].open == want {
					depth := stack[n-1].depth % bracketDepthMod
					stack = stack[:n-1]
					out[li] = append(out[li], BracketHit{Col: col, Depth: depth})
					continue
				}
				// Mismatched top: search down the stack for the matching
				// opener, discarding any unclosed openers above it.
				found := -1
				for k := len(stack) - 1; k >= 0; k-- {
					if stack[k].open == want {
						found = k
						break
					}
				}
				if found >= 0 {
					depth := stack[found].depth % bracketDepthMod
					stack = stack[:found]
					out[li] = append(out[li], BracketHit{Col: col, Depth: depth})
					continue
				}
				// No matching opener: depth is the current stack depth,
				// clamped to the color range.
				depth := len(stack)
				if depth > bracketDepthMod-1 {
					depth = bracketDepthMod - 1
				}
				out[li] = append(out[li], BracketHit{Col: col, Depth: depth})
			}
		}
	}
	return out
}

// matchingOpen returns the opener that pairs with closer r.
func matchingOpen(r rune) rune {
	switch r {
	case ')':
		return '('
	case ']':
		return '['
	case '}':
		return '{'
	}
	return 0
}
