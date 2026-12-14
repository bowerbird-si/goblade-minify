package minify

import "strings"

// The PHP policy runs ordered passes over a byte stream. Quoted attribute
// values, protected elements and raw payloads remain invisible to the passes.
type legacyByte struct {
	value   byte
	opaque  bool
	comment uint8
}

type legacyHTML []legacyByte

func (b legacyHTML) at(i int) byte {
	if i >= 0 && i < len(b) && !b[i].opaque {
		return b[i].value
	}
	return 0
}

func (b legacyHTML) has(i int, s string) bool {
	if i < 0 || len(s) > len(b)-i {
		return false
	}
	for j := range len(s) {
		if b.at(i+j) != s[j] {
			return false
		}
	}
	return true
}

func (b legacyHTML) whitespace(i int) int {
	for space(b.at(i)) {
		i++
	}
	return i
}

func phpHTML(parts []htmlPart, o HTMLOptions) string {
	in := legacySource(parts, o)
	in = legacyWrap(in, false)
	in = legacySpacing(in, legacyLines, o.RemoveComments)
	in = legacySpacing(in, legacyEdges, o.RemoveComments)
	in = legacySpacing(in, legacyPairs, o.RemoveComments)
	in = legacySpacing(in, legacyEmpty, o.RemoveComments)
	in = legacyWrap(in, true)
	in = legacySpaces(in)
	if o.RemoveComments {
		in = legacyComments(in)
	}
	first, last := 0, len(in)
	for first < last && space(in.at(first)) {
		first++
	}
	for last > first && space(in.at(last-1)) {
		last--
	}
	out := make([]byte, last-first)
	for i := range out {
		out[i] = in[first+i].value
	}
	return string(out)
}

func legacySource(parts []htmlPart, o HTMLOptions) legacyHTML {
	after := make([]bool, len(parts))
	inline := false
	for i := len(parts) - 1; i >= 0; i-- {
		part := parts[i]
		after[i] = inline
		if part.kind == textToken && trim(part.text) == "" || removableComment(part, o) || htmlInvisiblePart(part) {
			continue
		}
		inline = htmlInline(part, false)
	}
	var out legacyHTML
	inline = false
	for i, p := range parts {
		if blankRaw(p) {
			continue
		}
		var comment uint8
		if removableComment(p, o) {
			comment = 1
			if inline && after[i] {
				comment = 2
			}
			if !strings.HasSuffix(p.text, "-->") {
				comment += 2
			}
		}
		text := p.text
		if isStart(p) || p.kind == endTag {
			text = htmlPartText(p)
		}
		protected := p.protected && !(isStart(p) && !p.inside || p.boundary) || p.raw && (p.name == "script" || p.name == "style")
		var quoted byte
		for j := range len(text) {
			b := text[j]
			opaque := protected || p.protected && space(b)
			if !protected && (isStart(p) || p.kind == endTag) {
				if quoted != 0 {
					if b == quoted {
						quoted = 0
					} else {
						opaque = b != '/'
					}
				} else if b == '\'' || b == '"' {
					previous := j - 1
					if byteAt(text, previous) == ' ' {
						previous--
					}
					if byteAt(text, previous) == '=' {
						quoted = b
					}
				}
			}
			mark := uint8(0)
			if j == 0 {
				mark = comment
			}
			// A browser's alternate closing spellings are copied as complete
			// tokens. Hide them from legacy scans until the comment pass.
			if comment >= 3 {
				opaque = true
				if j == len(text)-1 {
					mark = 5
				}
			}
			out = append(out, legacyByte{b, opaque, mark})
		}
		if !(p.kind == textToken && trim(p.text) == "" || removableComment(p, o) || htmlInvisiblePart(p)) {
			inline = htmlInline(p, true)
		}
	}
	return out
}

type legacyIndex struct {
	gt, slash, comment, space []int
}

func indexLegacy(in legacyHTML) legacyIndex {
	n := len(in)
	idx := legacyIndex{make([]int, n+1), make([]int, n+1), make([]int, n+1), make([]int, n+1)}
	idx.gt[n], idx.slash[n], idx.comment[n], idx.space[n] = n, n, n, n
	for i := n - 1; i >= 0; i-- {
		idx.gt[i], idx.slash[i], idx.comment[i], idx.space[i] = idx.gt[i+1], idx.slash[i+1], idx.comment[i+1], i
		switch in.at(i) {
		case '>':
			idx.gt[i] = i
		case '/':
			idx.slash[i] = i
		case '-':
			if in.has(i, "-->") {
				idx.comment[i] = i
			}
		default:
			if space(in.at(i)) {
				idx.space[i] = idx.space[i+1]
			}
		}
	}
	return idx
}

func (ix legacyIndex) commentEnd(in legacyHTML, i int) int {
	if in.has(i, "<!--") && ix.comment[i+2] < len(in) {
		return ix.comment[i+2] + 3
	}
	return i
}

func legacyWrap(in legacyHTML, unwrap bool) legacyHTML {
	index := indexLegacy(in)
	out := make(legacyHTML, 0, len(in))
	for i := 0; i < len(in); i++ {
		name := ""
		if in.has(i, "<img") {
			name = "img"
		} else if in.has(i, "<input") {
			name = "input"
		}
		if name != "" {
			from := i + 1 + len(name)
			if (in.at(from) == ' ' || in.at(from) == '>') && index.gt[from] < len(in) {
				end := index.gt[from] + 1
				dummy := "</" + name + ">"
				if !unwrap || in.has(end, dummy) {
					out = append(out, in[i:end]...)
					if unwrap {
						end += len(dummy)
					} else {
						for j := range len(dummy) {
							out = append(out, legacyByte{value: dummy[j]})
						}
					}
					i = end - 1
					continue
				}
			}
		}
		out = append(out, in[i])
	}
	return out
}

type legacyPass uint8

const (
	legacyLines legacyPass = iota
	legacyEdges
	legacyPairs
	legacyEmpty
)

func legacySpacing(in legacyHTML, pass legacyPass, remove bool) legacyHTML {
	n := len(in)
	ix := indexLegacy(in)
	out := make(legacyHTML, 0, n)
	removed := make([]bool, n+1)
	for i := 0; remove && i < n; i++ {
		if end := ix.commentEnd(in, i); end > i {
			if !in.has(i+4, "[if") || !space(in.at(i+7)) {
				removed[i], removed[end-1] = true, true
			}
			i = end - 1
		}
	}
	first, closing := make([]int, n+1), make([]int, n+1)
	first[n], closing[n] = n, n
	for i := n - 1; i >= 0; i-- {
		first[i], closing[i] = first[i+1], closing[i+1]
		if in.at(i) != '>' || !space(in.at(i+1)) {
			continue
		}
		next := ix.space[i+1]
		switch pass {
		case legacyEdges:
			if !removed[i] && in.at(next) != '<' {
				first[i] = i
			}
		case legacyPairs:
			if !removed[i] && in.at(next) == '<' && !removed[next] && ix.gt[next] < ix.slash[next] {
				first[i] = i
			}
			if !removed[i] && in.has(next, "</") && ix.gt[next+2] < n {
				closing[i] = i
			}
		case legacyEmpty:
			if in.has(next, "</") && ix.gt[next+2] < n {
				first[i] = i
			}
		}
	}
	for i := 0; i < n; {
		if end := ix.commentEnd(in, i); end > i {
			out = append(out, in[i:end]...)
			i = end
			continue
		}
		b := in.at(i)
		switch pass {
		case legacyLines:
			if b == '>' {
				next := ix.space[i+1]
				if in.at(next) == '<' && (next-i >= 3 || next == i+1 || in.at(i+1) == '\n') {
					out = append(out, in[i], in[next])
					i = next + 1
					continue
				}
			}
			if space(b) && (i == 0 || ix.space[i] == n) {
				i = ix.space[i]
				continue
			}
		case legacyEdges:
			if space(b) {
				next := ix.space[i]
				if in.at(i-1) != '>' && in.has(next, "</") && ix.gt[next+2] < n {
					end := ix.gt[next+2] + 1
					out = append(out, in[next:end]...)
					i = end
				} else {
					out = append(out, in[i:next]...)
					i = next
				}
				continue
			}
			if b == '<' && first[i+1] < ix.slash[i+1] {
				end := first[i+1] + 1
				out = append(out, in[i:end]...)
				i = ix.space[end]
				continue
			}
		case legacyPairs, legacyEmpty:
			if b == '<' && first[i+1] < ix.slash[i+1] {
				end := first[i+1] + 1
				next := ix.space[end]
				last := ix.gt[next] + 1
				out = append(out, in[i:end]...)
				out = append(out, in[next:last]...)
				i = last
				continue
			}
			if pass == legacyPairs && in.has(i, "</") && closing[i+2] < n {
				end := closing[i+2] + 1
				next := ix.space[end]
				last := ix.gt[next+2] + 1
				out = append(out, in[i:end]...)
				out = append(out, in[next:last]...)
				i = last
				continue
			}
		}
		out = append(out, in[i])
		i++
	}
	return out
}

func legacySpaces(in legacyHTML) legacyHTML {
	out := make(legacyHTML, 0, len(in))
	for i := 0; i < len(in); {
		if in.has(i, "&nbsp;&nbsp;") && !space(in.at(i+12)) && in.at(i+12) != '<' {
			out = append(out, in[i:i+6]...)
			out = append(out, legacyByte{value: ' '})
			i += 12
		} else if space(in.at(i)) {
			out = append(out, legacyByte{value: ' '})
			i = in.whitespace(i)
		} else {
			out = append(out, in[i])
			i++
		}
	}
	return out
}

func legacyComments(in legacyHTML) legacyHTML {
	ix := indexLegacy(in)
	out := make(legacyHTML, 0, len(in))
	for i := 0; i < len(in); {
		mark := in[i].comment
		end := ix.commentEnd(in, i)
		if mark == 3 || mark == 4 {
			end = i + 1
			for end < len(in) && in[end].comment != 5 {
				end++
			}
			end = min(end+1, len(in))
		}
		if end == i || in.has(i+4, "[if") && space(in.at(i+7)) {
			out = append(out, in[i])
			i++
			continue
		}
		keep := mark == 2 || mark == 4
		before := i > 0 && space(in.at(i-1))
		inner := false
		for end < len(in) {
			next := in.whitespace(end)
			last := ix.commentEnd(in, next)
			if last == next || in.has(next+4, "[if") && space(in.at(next+7)) {
				break
			}
			inner = inner || next != end
			end = last
		}
		next := in.whitespace(end)
		if keep && !before && (inner || next > end) {
			out = append(out, legacyByte{value: ' '})
		}
		if !keep && before && len(out) > 0 && out[len(out)-1].value == ' ' {
			out = out[:len(out)-1]
		}
		if len(out) > 0 && next < len(in) && !out[len(out)-1].opaque {
			// Only the suffix can acquire a different tokenization after a join.
			start := max(0, len(out)-64)
			var left strings.Builder
			for _, b := range out[start:] {
				left.WriteByte(b.value)
			}
			fixed := separateHTMLText([]byte(left.String()), 0, string(in[next].value))
			if string(fixed) != left.String() {
				out = out[:start]
				for _, b := range fixed {
					out = append(out, legacyByte{value: b})
				}
			}
		}
		i = next
	}
	return out
}
