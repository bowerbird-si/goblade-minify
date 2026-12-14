package minify

import "strings"

// MinifyJS applies the JavaScript::replace transforms without obfuscation.
// For example, MinifyJS("let a = 1; ", false) yields "let a=1;".
// Inputs above the default byte limit are returned verbatim.
func MinifyJS(source string, insertSemicolon bool) string {
	if len(source) > defaultLimit {
		return source
	}
	return minifyJS(source, insertSemicolon)
}

const jsPunct = "!%&*()-=+[]{}|;:,.<>?/~^"
const jsDepth = 32

type jsToken struct {
	text, gap, breakText                                          string
	kind                                                          byte
	line, header, valueBrace, postfix, member, fromBracket, inFor bool
}

func jsContinues(t jsToken) bool {
	return t.kind == 'w' && !t.member && inList("return typeof instanceof in of new delete void case do else throw yield await", t.text)
}

func jsWord(b byte) bool { return word(b) || b == '$' || b >= 128 }

func jsLine(s string, at int) int {
	switch byteAt(s, at) {
	case '\r', '\n':
		return 1
	case 0xe2:
		if byteAt(s, at+1) == 0x80 && (byteAt(s, at+2) == 0xa8 || byteAt(s, at+2) == 0xa9) {
			return 3
		}
	}
	return 0
}

func jsRegexEnd(s string, i int) int {
	class := false
	for j := i + 1; j < len(s); j++ {
		if jsLine(s, j) != 0 {
			break
		}
		switch s[j] {
		case '\\':
			j++
		case '[':
			class = true
		case ']':
			class = false
		case '/':
			if !class {
				j++
				for j < len(s) && alpha(s[j]) {
					j++
				}
				if !jsWord(byteAt(s, j)) {
					return j
				}
				return -1
			}
		}
	}
	return -1
}

// scanJS also serves as the expression scanner for template substitutions.
// A failed opaque scan leaves the entire source unchanged.
func scanJS(s string, at, depth int, expression bool) ([]jsToken, int) {
	var tokens []jsToken
	var prev, prevPrev jsToken
	type paren struct {
		header, forHeader, sawSemi, functionValue bool
		braceDepth                                int
	}
	var parens []paren
	var braces []bool
	closedFunctionValue := false
	for at < len(s) {
		gap, breakText, line := "", "", false
		for at < len(s) {
			switch {
			case space(s[at]) || jsLine(s, at) != 0:
				begin := at
				for at < len(s) {
					if n := jsLine(s, at); n != 0 {
						if breakText == "" {
							if n == 1 && s[at] == '\r' && byteAt(s, at+1) == '\n' {
								n = 2
							}
							breakText = s[at : at+n]
						}
						line, at = true, at+n
					} else if space(s[at]) {
						at++
					} else {
						break
					}
				}
				gap = s[begin:at]
				continue
			case strings.HasPrefix(s[at:], "//"):
				gap = ""
				for at < len(s) && jsLine(s, at) == 0 {
					at++
				}
				continue
			case strings.HasPrefix(s[at:], "/*") && !strings.HasPrefix(s[at:], "/*!") && !strings.HasPrefix(s[at:], "/*@cc_on"):
				end := strings.Index(s[at+2:], "*/")
				if end < 0 {
					return nil, -1
				}
				if breakText == "" {
					breakText = jsFirstBreak(s[at : at+end+4])
				}
				line = breakText != ""
				at += end + 4
				// Remember a removed comment even when it held no whitespace.
				gap = " "
				continue
			}
			break
		}
		if at == len(s) {
			break
		}
		start := at
		kind := byte('o')
		header, valueBrace, postfix, member := false, false, false, false
		b := s[at]
		at++
		switch {
		case start == 0 && strings.HasPrefix(s, "#!"):
			for at < len(s) && jsLine(s, at) == 0 {
				at++
			}
			kind = 'h'
		case strings.HasPrefix(s[start:], "<!--"):
			for at < len(s) && jsLine(s, at) == 0 {
				at++
			}
			kind = 'h'
		case strings.HasPrefix(s[start:], "-->") && (line || prev.kind == 0):
			for at < len(s) && jsLine(s, at) == 0 {
				at++
			}
			kind = 'h'
		case b == '\'' || b == '"':
			kind, at = 's', quotedEnd(s, start)
		case b == '`':
			kind, at = 't', jsTemplate(s, start, depth, nil, false)
		case strings.HasPrefix(s[start:], "/*"):
			end := strings.Index(s[start+2:], "*/")
			if end < 0 {
				return nil, -1
			}
			kind, at = 'c', start+end+4
		case b == '/' && (prev.kind == 0 || prev.kind == 'h' || jsContinues(prev) || prev.header ||
			prev.kind == 'p' && !inList(") ] .", prev.text) || line && jsEnds(prev)):
			if end := jsRegexEnd(s, start); end > 0 {
				kind, at = 'r', end
			} else if !line {
				// The lexical goal admits a regular expression here. A missing end
				// makes further rewriting ambiguous.
				return nil, -1
			} else {
				kind = 'p'
			}
		case jsWord(b) && jsLine(s, start) == 0:
			kind = 'w'
			member = prev.text == "." && prevPrev.text != "."
			for at < len(s) && jsWord(s[at]) && jsLine(s, at) == 0 {
				at++
			}
		case strings.IndexByte(jsPunct, b) >= 0:
			kind = 'p'
			switch b {
			case '+', '-':
				if gap == "" && !line && prev.kind == 'p' && len(prev.text) == 1 && prev.text[0] == b && jsEnds(prevPrev) {
					postfix = true
				}
			case ';':
				if n := len(parens); n > 0 && parens[n-1].forHeader && len(braces) == parens[n-1].braceDepth {
					parens[n-1].sawSemi = true
				}
			case '(':
				forHeader := !prev.member && (prev.text == "for" ||
					prev.text == "await" && len(tokens) >= 2 && tokens[len(tokens)-2].text == "for")
				parens = append(parens, paren{
					header:        forHeader || !prev.member && inList("if while with switch catch", prev.text),
					forHeader:     forHeader,
					functionValue: jsFunctionValue(tokens),
					braceDepth:    len(braces),
				})
			case ')':
				if n := len(parens); n > 0 {
					header, closedFunctionValue, parens = parens[n-1].header, parens[n-1].functionValue, parens[:n-1]
				}
			case '{':
				value := prev.kind == 'p' && inList("= ( [ , : ? | & ^ ! ~ + - * / % < >", prev.text) ||
					prev.kind == 'w' && !prev.member && inList("return throw yield await typeof void delete in instanceof of case new", prev.text) && !(line && inList("return throw yield", prev.text)) ||
					prev.text == ")" && closedFunctionValue ||
					prev.kind == 'w' && jsClassValue(tokens)
				braces = append(braces, value)
			case '}':
				if n := len(braces); n > 0 {
					valueBrace, braces = braces[n-1], braces[:n-1]
				} else if expression {
					return tokens, at
				}
			}
		}
		if at < 0 {
			return nil, -1
		}
		token := jsToken{
			text:       s[start:at],
			gap:        gap,
			breakText:  breakText,
			kind:       kind,
			line:       line,
			header:     header,
			valueBrace: valueBrace,
			postfix:    postfix,
			member:     member,
			inFor:      len(parens) > 0 && parens[len(parens)-1].forHeader && !parens[len(parens)-1].sawSemi && len(braces) == parens[len(parens)-1].braceDepth,
		}
		tokens = append(tokens, token)
		if kind != 'c' {
			prevPrev = prev
			prev = token
		}
	}
	if expression {
		return nil, -1
	}
	return tokens, at
}

func jsFunctionValue(tokens []jsToken) bool {
	at := len(tokens) - 1
	if at >= 0 && tokens[at].kind == 'w' && tokens[at].text != "function" {
		at--
	}
	if at >= 0 && tokens[at].text == "*" {
		at--
	}
	if at < 0 || tokens[at].text != "function" {
		return false
	}
	return jsExpressionHead(tokens, at)
}

func jsClassValue(tokens []jsToken) bool {
	// Class headers ordinarily contain the name and an extends clause. Bound
	// the lookback so malformed repetitive input stays linear.
	for i := len(tokens) - 1; i >= max(0, len(tokens)-32); i-- {
		if tokens[i].text == "class" {
			return jsExpressionHead(tokens, i)
		}
		if inList("; { }", tokens[i].text) {
			return false
		}
	}
	return false
}

func jsExpressionHead(tokens []jsToken, at int) bool {
	if at > 0 && tokens[at-1].text == "async" {
		at--
	}
	if at == 0 {
		return false
	}
	prev := tokens[at-1]
	return prev.kind == 'p' && inList("= ( [ , : ? | & ^ ! ~ + - * / % < >", prev.text) ||
		prev.kind == 'w' && !prev.member && inList("return throw yield await typeof void delete in instanceof of case new", prev.text)
}

func jsFirstBreak(s string) string {
	for i := range len(s) {
		if n := jsLine(s, i); n > 0 {
			if s[i] == '\r' && byteAt(s, i+1) == '\n' {
				n = 2
			}
			return s[i : i+n]
		}
	}
	return ""
}

func jsTemplate(s string, start, depth int, out *strings.Builder, collapse bool) int {
	if depth >= jsDepth {
		return -1
	}
	written := start
	for i := start + 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '`':
			if out != nil {
				out.WriteString(s[written : i+1])
			}
			return i + 1
		case '$':
			if byteAt(s, i+1) == '{' {
				tokens, end := scanJS(s, i+2, depth+1, true)
				if end < 0 {
					return -1
				}
				if out != nil {
					out.WriteString(s[written : i+2])
					rewriteJS(out, tokens, depth+1, collapse)
					out.WriteByte('}')
					written = end
				}
				i = end - 1
			}
		}
	}
	return -1
}

func jsEnds(t jsToken) bool {
	return t.kind == 's' || t.kind == 'r' || t.kind == 't' || t.kind == 'w' && !jsContinues(t) ||
		t.kind == 'p' && (inList(") ]", t.text) || t.valueBrace || t.postfix)
}

func jsASI(left, right jsToken) bool {
	if left.kind == 'h' || right.kind == 'h' {
		return true
	}
	if !left.member && inList("return throw yield break continue", left.text) {
		return !inList("; }", right.text)
	}
	if jsEnds(left) {
		if right.kind == 'w' && !inList("in instanceof", right.text) && !(right.text == "of" && right.inFor) ||
			right.kind == 'p' && inList("( [ { + - / ! ~", right.text) || strings.ContainsRune("srt", rune(right.kind)) {
			return true
		}
	}
	return (strings.ContainsRune("srt", rune(right.kind)) || right.kind == 'p' && inList("( [ + - / ! ~", right.text)) &&
		(left.text == "}" || left.text == "+" || left.text == "-")
}

func jsGlue(left, right jsToken) bool {
	if left.kind == 'w' && right.kind == 'w' || left.kind == 'w' && digit(left.text[0]) && right.text == "." {
		return true
	}
	if left.kind != 'p' {
		return false
	}
	if left.text == "/" && (right.kind == 'r' || right.kind == 'c') {
		return true
	}
	if right.kind != 'p' {
		return false
	}
	pair := left.text + right.text
	return inList("++ +- -+ -- // /* */ ?. ?? ** && || << >> == != <= >= += -= *= /= %= &= |= ^= => <! ->", pair)
}

func jsIdentifier(s string) bool {
	if s == "" || !alpha(s[0]) && s[0] != '_' {
		return false
	}
	for i := range len(s) {
		if !word(s[i]) {
			return false
		}
	}
	return true
}

func jsKey(s string) bool {
	if jsIdentifier(s) {
		return true
	}
	if len(s) == 0 || len(s) > 15 || len(s) > 1 && s[0] == '0' {
		return false
	}
	for i := range len(s) {
		if !digit(s[i]) {
			return false
		}
	}
	return true
}

func rewriteJS(out *strings.Builder, tokens []jsToken, depth int, collapse bool) {
	var last, meaningful jsToken
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		var next jsToken
		if i+1 < len(tokens) {
			next = tokens[i+1]
		}
		if !collapse && t.text == ";" && next.text == "}" && !meaningful.header && !inList("else do try finally :", meaningful.text) {
			continue
		}
		if last.kind != 0 && (t.gap != "" || t.line || last.fromBracket && jsGlue(meaningful, t)) {
			switch {
			case t.line && (jsASI(meaningful, t) || t.kind == 'c' && (jsEnds(meaningful) || meaningful.kind == 'p' && meaningful.text == "}" && meaningful.valueBrace)):
				if !collapse && t.gap != "" && jsFirstBreak(t.gap) != "" &&
					t.kind == 'w' && last.kind != 'p' && last.kind != 's' && !last.fromBracket {
					out.WriteString(t.gap)
				} else {
					out.WriteString(t.breakText)
				}
			case collapse:
				out.WriteByte(' ')
			case jsGlue(meaningful, t):
				if !t.line && t.gap != "" && t.kind == 'w' && last.kind == 'w' {
					out.WriteString(t.gap)
				} else if t.line {
					out.WriteString(t.breakText)
				} else {
					out.WriteByte(' ')
				}
			case t.kind != 'p' && t.kind != 's' && t.kind != 'r' && t.kind != 'c' && last.kind != 'p' && last.kind != 's':
				out.WriteString(t.gap)
			}
		}
		switch {
		case t.kind == 't':
			jsTemplate(t.text, 0, depth, out, collapse)
		case !collapse && t.kind == 's' && t.text[0] == '\'' && inList("{ ,", last.text) && next.text == ":" && jsKey(t.text[1:len(t.text)-1]):
			out.WriteString(t.text[1 : len(t.text)-1])
		case !collapse && t.text == "[" && next.kind == 's' && i+2 < len(tokens) && tokens[i+2].text == "]" &&
			(last.kind == 'w' && !digit(last.text[0]) && !jsContinues(last) || last.text == "]" || last.text == ")" && !last.header) &&
			jsIdentifier(next.text[1:len(next.text)-1]):
			prop := next.text[1 : len(next.text)-1]
			out.WriteByte('.')
			out.WriteString(prop)
			i += 2
			t = jsToken{text: prop, kind: 'w', member: true, fromBracket: true}
		default:
			out.WriteString(t.text)
		}
		last = t
		if t.kind != 'c' {
			meaningful = t
		}
	}
}

func minifyJS(source string, semicolons bool) string {
	tokens, end := scanJS(source, 0, 0, false)
	if end < 0 {
		return source
	}
	if semicolons {
		prepared := jsSemicolons(tokens)
		tokens, end = scanJS(prepared, 0, 0, false)
		if end < 0 {
			return source
		}
	}
	var out strings.Builder
	rewriteJS(&out, tokens, 0, false)
	return bounded(source, out.String())
}

func jsSemicolons(tokens []jsToken) string {
	var out strings.Builder
	var last jsToken
	add := func(next jsToken) {
		if last.kind == 0 || last.kind == 'h' || strings.IndexByte("{[(,;:?.", last.text[len(last.text)-1]) >= 0 ||
			inList("do else", last.text) || inList("? : , . { } ) ]", next.text) ||
			last.text == "}" && inList("else catch finally", next.text) {
			return
		}
		out.WriteByte(';')
	}
	for _, token := range tokens {
		if token.kind == 'c' {
			continue
		}
		if token.line {
			add(token)
			out.WriteByte('\n')
		} else {
			out.WriteString(token.gap)
		}
		out.WriteString(token.text)
		last = token
	}
	add(jsToken{})
	return out.String()
}

func collapseJS(source string) string {
	tokens, end := scanJS(source, 0, 0, false)
	if end < 0 {
		return source
	}
	var out strings.Builder
	rewriteJS(&out, tokens, 0, true)
	return out.String()
}
