package app

import "strconv"

// expandSnippet converts an LSP snippet (insertTextFormat 2) to plain text
// and returns the rune offset of the first tabstop. Supported syntax:
// ${1:placeholder}, $1, ${1}, ${1|one,two|}, $0 and escaped \$ \} \\.
func expandSnippet(src string) (string, int) {
	runes := []rune(src)
	out := make([]rune, 0, len(runes))
	stops := map[int]int{}
	var record func(n int)
	record = func(n int) {
		if _, ok := stops[n]; !ok {
			stops[n] = len(out)
		}
	}
	i := 0
	for i < len(runes) {
		next, ok := parseSnippetPart(runes, i, false, &out, record)
		if ok {
			i = next
			continue
		}
		// Unrecognized "$" is literal.
		out = append(out, runes[i])
		i++
	}
	// Choose the lowest positive tabstop, then $0, then the end of text.
	bestN := 0
	bestPos := -1
	for n, pos := range stops {
		if n <= 0 {
			continue
		}
		if bestN == 0 || n < bestN {
			bestN = n
			bestPos = pos
		}
	}
	if bestPos >= 0 {
		return string(out), bestPos
	}
	if pos, ok := stops[0]; ok {
		return string(out), pos
	}
	return string(out), len(out)
}

// parseSnippetPart parses one construct starting at i. It returns the next
// index and whether a construct was recognized (or stopAtBrace encountered the
// closing brace, in which case the caller should stop).
func parseSnippetPart(runes []rune, i int, stopAtBrace bool, out *[]rune, record func(int)) (int, bool) {
	if i >= len(runes) {
		return i, false
	}
	r := runes[i]
	if r == '}' && stopAtBrace {
		return i + 1, true
	}
	if r == '\\' && i+1 < len(runes) {
		switch runes[i+1] {
		case '$', '}', '\\':
			*out = append(*out, runes[i+1])
			return i + 2, true
		}
		return i, false
	}
	if r != '$' || i+1 >= len(runes) {
		if stopAtBrace && r == '}' {
			return i + 1, true
		}
		*out = append(*out, r)
		return i + 1, true
	}
	// $N
	if runes[i+1] >= '0' && runes[i+1] <= '9' {
		j := i + 1
		for j < len(runes) && runes[j] >= '0' && runes[j] <= '9' {
			j++
		}
		if n, err := strconv.Atoi(string(runes[i+1 : j])); err == nil {
			record(n)
			return j, true
		}
	}
	if runes[i+1] != '{' {
		return i, false
	}
	j := i + 2
	numStart := j
	for j < len(runes) && runes[j] >= '0' && runes[j] <= '9' {
		j++
	}
	if j == numStart || j >= len(runes) {
		return i, false
	}
	n, err := strconv.Atoi(string(runes[numStart:j]))
	if err != nil {
		return i, false
	}
	switch runes[j] {
	case '}':
		record(n)
		return j + 1, true
	case ':':
		record(n)
		j++ // skip ':'
		// Parse the placeholder text until its matching closing brace.
		for j < len(runes) {
			if runes[j] == '}' {
				return j + 1, true
			}
			// parseSnippetPart handles escapes and nested constructs; treat a
			// lone '}' as terminator by checking stopAtBrace.
			if runes[j] == '$' {
				next, ok := parseSnippetPart(runes, j, true, out, record)
				if ok && next > j {
					j = next
					continue
				}
			}
			if runes[j] == '\\' && j+1 < len(runes) {
				switch runes[j+1] {
				case '$', '}', '\\':
					*out = append(*out, runes[j+1])
					j += 2
					continue
				}
			}
			*out = append(*out, runes[j])
			j++
		}
		return j, true
	case '|':
		// ${n|first,second|} — insert the first choice.
		record(n)
		j++
		var first []rune
		readingFirst := true
		for j < len(runes) {
			if runes[j] == '\\' && j+1 < len(runes) {
				switch runes[j+1] {
				case ',', '|', '\\', '$':
					if readingFirst {
						first = append(first, runes[j+1])
					}
					j += 2
					continue
				}
			}
			if runes[j] == '|' && j+1 < len(runes) && runes[j+1] == '}' {
				*out = append(*out, first...)
				return j + 2, true
			}
			if runes[j] == ',' {
				readingFirst = false
				j++
				continue
			}
			if readingFirst {
				first = append(first, runes[j])
			}
			j++
		}
		*out = append(*out, first...)
		return j, true
	}
	return i, false
}
