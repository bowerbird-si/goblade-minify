package minify

import "strings"

// MinifyCSS applies the stylesheet transforms of PHP's CSS::replace.
// For example, MinifyCSS("a { color: #aabbcc; }", false) yields "a{color:#abc}".
// Inputs above the default byte limit are returned verbatim.
func MinifyCSS(source string, insertSemicolon bool) string {
	if len(source) > defaultLimit {
		return source
	}
	return bounded(source, minifyCSS(source, insertSemicolon))
}

type cssUnit struct {
	text string
	kind byte
}

func cssUnits(source string) []cssUnit {
	var units []cssUnit
	for i := 0; i < len(source); {
		start, kind := i, source[i]
		i++
		switch {
		case space(kind):
			i, kind = skipSpace(source, start), ' '
		case kind == '\'' || kind == '"':
			if end := quotedEnd(source, start); end >= 0 {
				i, kind = end, 's'
			} else {
				i, kind = len(source), 'o'
			}
		case strings.HasPrefix(source[start:], "/*"):
			end := strings.Index(source[i+1:], "*/")
			if end >= 0 {
				i, kind = i+end+3, 'c'
			} else {
				i, kind = len(source), 'o'
			}
		case kind == '\\':
			for i < len(source) && i <= start+6 && hex(source[i]) {
				i++
			}
			if i < len(source) && (i == start+1 || space(source[i])) {
				i++
			}
			kind = 'o'
		case ident(kind):
			for i < len(source) && ident(source[i]) {
				i++
			}
			kind = 'w'
			if strings.EqualFold(source[start:i], "url") && byteAt(source, i) == '(' {
				i, kind = cssURLEnd(source, i+1), 'u'
			}
		case strings.EqualFold(source[start:min(len(source), start+10)], "!important") && !word(byteAt(source, start+10)):
			i, kind = start+10, 'I'
		case strings.ContainsRune("*$^|~", rune(kind)) && byteAt(source, i) == '=':
			i, kind = i+1, '='
		}
		units = append(units, cssUnit{source[start:i], kind})
	}
	return units
}

func cssJoins(left, right cssUnit) bool {
	last := byteAt(left.text, len(left.text)-1)
	first := byteAt(right.text, 0)
	return ident(last) && (ident(first) || first == '(') ||
		(last == '#' || last == '@') && ident(first) ||
		last == '.' && digit(first) || last == '/' && first == '*'
}

func cssURLEnd(s string, i int) int {
	i = skipSpace(s, i)
	if byteAt(s, i) == '"' || byteAt(s, i) == '\'' {
		end := quotedEnd(s, i)
		if end < 0 {
			return len(s)
		}
		i = end
	}
	for i < len(s) {
		switch s[i] {
		case ')':
			return i + 1
		case '\\':
			i++
		}
		i++
	}
	return len(s)
}

func compactCSSURL(text string) string {
	if len(text) <= 4 || text[len(text)-1] != ')' {
		return text
	}
	value := trim(text[4 : len(text)-1])
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && quotedEnd(value, 0) == len(value) {
		if unquoted := value[1 : len(value)-1]; validCSSURL(unquoted) {
			value = unquoted
		}
	} else if value != "" && !validCSSURL(value) {
		return text
	}
	return text[:4] + value + ")"
}

func cssPunctuation(kind byte) bool {
	return strings.IndexByte("{};,>~=I", kind) >= 0
}

// A block in a custom property's value is a token sequence intended for
// substitution. Without parsing its consumer, preserve that stylesheet.
func cssComplexCustomValue(units []cssUnit) bool {
	atStart, custom, inValue := true, false, false
	for _, unit := range units {
		switch unit.kind {
		case '{':
			if inValue {
				return true
			}
			atStart, custom = true, false
		case '}', ';':
			atStart, custom, inValue = true, false, false
		case ' ', 'c':
			continue
		case ':':
			inValue = custom
		default:
			if atStart {
				custom = unit.kind == 'w' && strings.HasPrefix(unit.text, "--")
				atStart = false
			}
		}
	}
	return false
}

func minifyCSS(source string, insertSemicolon bool) string {
	units := cssUnits(source)
	if cssComplexCustomValue(units) {
		return source
	}
	if insertSemicolon {
		units = cssUnits(cssSemicolons(source))
	}
	filtered := make([]cssUnit, 0, len(units))
	removed := false
	for _, u := range units {
		if u.kind == 'c' && !strings.HasPrefix(u.text, "/*!") {
			removed = true
			continue
		}
		if len(filtered) > 0 {
			before := filtered[len(filtered)-1]
			if removed && cssJoins(before, u) {
				filtered = append(filtered, cssUnit{text: "/**/", kind: 'c'})
			}
			if u.kind == ' ' && before.kind == ' ' {
				continue
			}
		}
		removed = false
		filtered = append(filtered, u)
	}
	units = filtered
	block := make([]bool, len(units)+1)
	for i := len(units) - 1; i >= 0; i-- {
		k := units[i].kind
		block[i] = k == '{' || k != '}' && k != 'o' && block[i+1]
	}
	var out strings.Builder
	for i, u := range units {
		prev, next := byte(0), byte(0)
		if i > 0 {
			prev = units[i-1].kind
		}
		if i+1 < len(units) {
			next = units[i+1].kind
		}
		switch u.kind {
		case ' ':
			if prev == 0 || next == 0 || cssPunctuation(prev) || cssPunctuation(next) ||
				strings.IndexByte("([:", prev) >= 0 || next == ')' || next == ']' || next == ':' && !block[i+2] {
				continue
			}
			// A space separates adjacent whitespace runs left by a removed comment.
			if prev != ' ' {
				out.WriteByte(u.text[0])
			}
		case ';':
			j := i + 1
			if next == ' ' {
				j++
			}
			if j == len(units) || units[j].kind != '}' {
				out.WriteByte(';')
			}
		default:
			out.WriteString(u.text)
		}
	}
	return cssEmptyRules(cssValues(out.String()))
}

func cssSemicolons(source string) string {
	// Split only on newlines outside strings and retained comments.
	var lines []string
	offset, start := 0, 0
	for _, u := range cssUnits(source) {
		if u.kind != 's' && u.kind != 'u' && !(u.kind == 'c' && strings.HasPrefix(u.text, "/*!")) && u.kind != 'o' {
			for i := range len(u.text) {
				if u.text[i] == '\n' {
					lines = append(lines, source[start:offset+i])
					start = offset + i + 1
				}
			}
		}
		offset += len(u.text)
	}
	lines = append(lines, source[start:])
	nextText := make([]byte, len(lines)+1)
	for i := len(lines) - 1; i >= 0; i-- {
		nextText[i] = nextText[i+1]
		if trimmed := trim(lines[i]); trimmed != "" {
			nextText[i] = trimmed[0]
		}
	}
	var out strings.Builder
	for i, line := range lines {
		if i != 0 {
			out.WriteByte('\n')
		}
		out.WriteString(line)
		name, value, ok := strings.Cut(line, ":")
		if !ok || name == "" || value == "" || nextText[i+1] == '{' {
			continue
		}
		decl := true
		for j := range len(name) {
			if !alpha(name[j]) && !space(name[j]) && name[j] != '-' {
				decl = false
				break
			}
		}
		if decl && strings.IndexByte("{};", line[len(line)-1]) < 0 {
			out.WriteByte(';')
		}
	}
	return out.String()
}

func cssName(s string) bool {
	if s == "" || s == "-" || !ident(s[0]) || digit(s[0]) || s[0] == '-' && digit(s[1]) {
		return false
	}
	for i := range len(s) {
		if !ident(s[i]) {
			return false
		}
	}
	return true
}

func cssValues(source string) string {
	units := cssUnits(source)
	var out strings.Builder
	property, propertyLower, segment := "", "", 0
	brackets, parens, braces, mathAt := 0, 0, 0, 0
	// The next structural delimiter distinguishes a declaration from a selector.
	nextBrace := false
	selector := make([]bool, len(units))
	for i := len(units) - 1; i >= 0; i-- {
		switch units[i].kind {
		case '{':
			nextBrace = true
		case '}', ';':
			nextBrace = false
		}
		selector[i] = nextBrace
	}
	for i, u := range units {
		var prev, next cssUnit
		if i > 0 {
			prev = units[i-1]
		}
		if i+1 < len(units) {
			next = units[i+1]
		}
		switch u.kind {
		case '{':
			braces++
			property, propertyLower, segment = "", "", i+1
		case '}':
			braces--
			property, propertyLower, segment = "", "", i+1
		case ';':
			if parens == 0 {
				property, propertyLower, segment = "", "", i+1
			}
		case '(':
			parens++
			if mathAt == 0 && inList("calc min max clamp", strings.ToLower(prev.text)) {
				mathAt = parens
			}
		case ')':
			if mathAt == parens {
				mathAt = 0
			}
			parens--
		case '[':
			brackets++
		case ']':
			brackets--
		case ':':
			if property == "" && !selector[i] && braces > 0 && parens == 0 && brackets == 0 && segment == i-1 && prev.kind == 'w' {
				property, propertyLower = prev.text, strings.ToLower(prev.text)
			}
		}
		custom := strings.HasPrefix(property, "--")
		if u.kind == 'u' && !custom {
			u.text = compactCSSURL(u.text)
		}
		if u.kind == 's' && !custom {
			value := u.text[1 : len(u.text)-1]
			if cssName(value) && (brackets > 0 && prev.kind == '=' || (property == "font-family" || i >= 2 && prev.kind == ':' && strings.EqualFold(units[i-2].text, "font-family")) && !cssKeyword(value)) {
				u.text = value
			}
		}
		if !custom && u.text == "0" && prev.kind == ':' && i >= 2 && strings.EqualFold(units[i-2].text, "background-position") && (next.kind == ';' || next.kind == '}') {
			u.text = "0 0"
		}
		if !custom && property != "" {
			switch {
			case u.kind == 'w' && u.text == "none" && (property == "border" || property == "outline") && prev.kind == ':' && cssValueEnd(next.kind):
				u.text = "0"

			case u.kind == 'w' && u.text == "0" && prev.kind == ':' && cssShorthand(propertyLower):
				j, count := i, 1
				for count < 5 && j+2 < len(units) && units[j+1].kind == ' ' && units[j+2].text == "0" {
					j, count = j+2, count+1
				}
				if j+1 < len(units) && cssValueEnd(units[j+1].kind) && (count == 2 || count == 4 && cssFourValues(propertyLower)) {
					out.WriteByte('0')
					// Skip this value in the indexed rewrite below.
					for k := i + 1; k <= j; k++ {
						units[k].text = ""
					}
					continue
				}
			case u.kind == '#' && next.kind == 'w' && len(next.text) == 6 && (prev.kind == ':' || prev.kind == ',' || prev.kind == ' ' || strings.HasSuffix(prev.text, "-")):
				value := next.text
				if cssColorDigit(value[0]) && cssColorDigit(value[2]) && cssColorDigit(value[4]) && value[0]|32 == value[1]|32 && value[2]|32 == value[3]|32 && value[4]|32 == value[5]|32 {
					units[i+1].text = string([]byte{value[0], value[2], value[4]})
				}
			}
		}
		if !custom && u.kind == 'w' && strings.HasPrefix(u.text, "-0") && next.kind == '.' && strings.Trim(u.text[1:], "0") == "" {
			u.text = "-"
		}
		if !custom && u.kind == 'w' && strings.HasPrefix(u.text, "0") {
			_, unit, found := strings.Cut(u.text, "0")
			if (found && cssZeroUnit(unit) || unit == "" && next.kind == '%') &&
				(prev.kind == ':' || prev.kind == ' ') && mathAt == 0 {
				u.text = "0"
				if next.kind == '%' {
					units[i+1].text = ""
				}
			} else if next.kind == '.' && (prev.kind == ':' || prev.kind == ',' || prev.kind == ' ' || prev.kind == '-') && strings.Trim(u.text, "0") == "" {
				u.text = ""
			}
		}
		out.WriteString(u.text)
	}
	return out.String()
}

func cssColorDigit(b byte) bool {
	return b >= '0' && b <= '6' || b|32 >= 'a' && b|32 <= 'f'
}

func cssValueEnd(kind byte) bool { return kind == ';' || kind == '}' || kind == 'I' }
func cssZeroUnit(unit string) bool {
	switch strings.ToLower(unit) {
	case "px", "em", "pt", "vh", "vw", "cm", "mm", "in", "pc", "ex":
		return true
	}
	return false
}
func cssKeyword(value string) bool {
	switch strings.ToLower(value) {
	case "inherit", "initial", "revert", "revert-layer", "unset", "default", "serif", "sans-serif", "monospace", "cursive", "fantasy", "system-ui", "ui-serif", "ui-sans-serif", "ui-monospace", "ui-rounded", "emoji", "math", "fangsong":
		return true
	}
	return false
}
func cssFourValues(property string) bool {
	switch property {
	case "margin", "padding", "border-width", "inset", "scroll-margin", "scroll-padding":
		return true
	}
	return false
}
func cssShorthand(property string) bool {
	switch property {
	case "border-spacing", "margin-inline", "margin-block", "padding-inline", "padding-block",
		"inset-inline", "inset-block", "scroll-margin-inline", "scroll-margin-block",
		"scroll-padding-inline", "scroll-padding-block", "border-inline-width", "border-block-width":
		return true
	}
	return cssFourValues(property)
}
func validCSSURL(value string) bool {
	if value == "" {
		return false
	}
	for i := range len(value) {
		b := value[i]
		if b <= 32 || b == 127 || strings.IndexByte("()\\'\"", b) >= 0 {
			return false
		}
	}
	return true
}

func cssEmptyRules(source string) string {
	units := cssUnits(source)
	var out strings.Builder
	eligible := true
	for i := 0; i < len(units); i++ {
		u := units[i]
		if eligible {
			j := i
			for j < len(units) && strings.IndexByte(" {};co", units[j].kind) < 0 {
				j++
			}
			if j > i && j+1 < len(units) && units[j].kind == '{' && units[j+1].kind == '}' {
				i = j + 1
				eligible = false
				continue
			}
		}
		out.WriteString(u.text)
		eligible = u.kind == '{' || u.kind == '}'
	}
	return out.String()
}

func collapseCSS(source string) string {
	var out strings.Builder
	for _, u := range cssUnits(source) {
		if u.kind == ' ' {
			out.WriteByte(' ')
		} else {
			out.WriteString(u.text)
		}
	}
	return trim(out.String())
}
