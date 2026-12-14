package minify

import (
	"io"
	"strings"

	"golang.org/x/net/html"
)

// Policy selects the whitespace rules used by the HTML stage.
type Policy uint8

const (
	// SafePolicy preserves whitespace needed by inline content.
	SafePolicy Policy = iota
	// PHPPolicy applies the PHP HTML whitespace rules with literal and markup guards.
	PHPPolicy
)

// HTMLOptions configures the equivalent of PHP's MinifyHtml::replace.
type HTMLOptions struct {
	Policy         Policy
	RemoveComments bool
}

// DefaultHTMLOptions returns the safe policy with comment removal enabled.
func DefaultHTMLOptions() HTMLOptions {
	return HTMLOptions{RemoveComments: true}
}

// MinifyHTML minifies HTML and preserves whitespace-sensitive elements and attribute values.
// For example, MinifyHTML("<p> hello </p>", DefaultHTMLOptions()) yields "<p>hello</p>".
func MinifyHTML(source string, options HTMLOptions) string {
	if len(source) > defaultLimit {
		return source
	}
	return bounded(source, minifyHTML(tokenizeHTML(source), options))
}

const endTag = html.EndTagToken
const textToken = html.TextToken

type htmlPart struct {
	text, name, scriptType                        string
	kind                                          html.TokenType
	protected, raw, ignore, csp, inside, boundary bool
}

const htmlVoid = "area base br col embed hr img input link meta param source track wbr"
const htmlBlock = "address article aside blockquote body caption center col colgroup dd details dialog dir div dl dt fieldset figcaption figure footer form frame frameset h1 h2 h3 h4 h5 h6 head header hgroup hr html legend li main menu nav noframes ol optgroup option p plaintext pre search section summary table tbody td tfoot th thead tr ul listing"
const htmlContainers = "button select object iframe canvas video svg math"
const htmlInvisible = "head title script style template link meta base"

func tokenizeHTML(source string) []htmlPart {
	z := html.NewTokenizer(strings.NewReader(source))
	var parts []htmlPart
	// A marked subtree is copied as a unit. Track only its own tag name, with
	// a counter for nested elements of that name.
	protectedName, nesting := "", 0
	rawName, rawType, offset := "", "", 0
	for {
		kind := z.Next()
		length := len(z.Raw())
		part := htmlPart{text: source[offset : offset+length], kind: kind, protected: nesting > 0, inside: nesting > 0}
		offset += length
		if kind == html.ErrorToken {
			if length != 0 || z.Err() != io.EOF {
				part.text, part.protected = source[offset-length:], true
				parts = append(parts, part)
			}
			break
		}
		switch kind {
		case html.StartTagToken, html.SelfClosingTagToken, html.EndTagToken:
			name, more := z.TagName()
			part.name = string(name)
			var httpEquiv, csp string
			var sawType, sawEquiv, sawCSP bool
			for more {
				var key, value []byte
				key, value, more = z.TagAttr()
				switch string(key) {
				case "ignore--minify":
					part.ignore = true
				case "type":
					if !sawType {
						part.scriptType, sawType = string(value), true
					}
				case "http-equiv":
					if !sawEquiv {
						httpEquiv, sawEquiv = string(value), true
					}
				case "content":
					if !sawCSP {
						csp, sawCSP = string(value), true
					}
				}
			}
			part.csp = part.name == "meta" && strings.EqualFold(httpEquiv, "content-security-policy") && hasHash(csp, false)
			if kind == html.EndTagToken {
				if part.name == protectedName {
					nesting--
					if nesting == 0 {
						part.boundary = true
						protectedName = ""
					}
				}
				rawName = ""
			} else {
				if !inList(htmlVoid, part.name) {
					if part.name == protectedName {
						nesting++
					} else if nesting == 0 && (part.ignore || inList("pre listing textarea xmp plaintext noscript", part.name)) {
						protectedName, nesting = part.name, 1
						part.protected = true
					}
				} else if part.ignore {
					part.protected = true
				}
				if inList("script style title textarea xmp iframe noembed noframes noscript plaintext", part.name) {
					rawName, rawType = part.name, part.scriptType
				}
			}
		case html.TextToken:
			if rawName != "" {
				part.raw, part.name, part.scriptType = true, rawName, rawType
			}
			if part.raw && inList("script style textarea xmp noscript plaintext", rawName) {
				part.protected = true
			}
		}
		parts = append(parts, part)
	}
	return parts
}

func conditionalComment(s string) bool {
	return strings.HasPrefix(s, "<!--[if") && space(byteAt(s, 7))
}

func removableComment(p htmlPart, o HTMLOptions) bool {
	return p.kind == html.CommentToken && !p.protected && o.RemoveComments &&
		strings.HasPrefix(p.text, "<!--") && (strings.HasSuffix(p.text, "-->") || strings.HasSuffix(p.text, "--!>") || p.text == "<!-->" || p.text == "<!--->") && !conditionalComment(p.text)
}

func htmlInline(p htmlPart, rightSide bool) bool {
	switch {
	case p.kind == html.TextToken:
		return true
	case p.kind == html.DoctypeToken || p.kind == html.ErrorToken:
		return false
	case p.kind == html.CommentToken:
		return true
	case inList(htmlBlock, p.name):
		return false
	case p.name == "br" && rightSide:
		return false
	case inList(htmlContainers, p.name):
		return rightSide == (p.kind == html.EndTagToken)
	default:
		return true
	}
}

func htmlInvisiblePart(p htmlPart) bool {
	return !p.protected && (inList(htmlInvisible, p.name) || p.kind == html.CommentToken)
}

func isStart(p htmlPart) bool {
	return p.kind == html.StartTagToken || p.kind == html.SelfClosingTagToken
}

func blankRaw(p htmlPart) bool {
	return p.raw && !p.inside && (p.name == "style" && (trim(p.scriptType) == "" || strings.EqualFold(trim(p.scriptType), "text/css")) || p.name == "script" && jsType(p.scriptType, true)) && trim(p.text) == ""
}

func matchTemplates(parts []htmlPart) map[int]int {
	var stack []int
	var pairs map[int]int
	for i, p := range parts {
		if p.protected || p.name != "template" {
			continue
		}
		if p.kind == html.StartTagToken {
			stack = append(stack, i)
		} else if p.kind == html.EndTagToken && len(stack) > 0 {
			open := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if pairs == nil {
				pairs = make(map[int]int)
			}
			pairs[open] = i
		}
	}
	return pairs
}

func minifyHTML(parts []htmlPart, options HTMLOptions) string {
	if options.Policy == PHPPolicy {
		return phpHTML(parts, options)
	}
	chunks := make([]string, 0, len(parts))
	emitHTML(parts, 0, matchTemplates(parts), options, &chunks)
	total := 0
	for _, c := range chunks {
		total += len(c)
	}
	var out strings.Builder
	out.Grow(total)
	for _, c := range chunks {
		out.WriteString(c)
	}
	return out.String()
}

type pendingSlot struct {
	chunkIdx int
	comment  bool
}

func emitHTML(parts []htmlPart, base int, templateEnds map[int]int, options HTMLOptions, chunks *[]string) {
	var pending []pendingSlot
	var left htmlPart
	haveLeft, comment, spaced := false, false, false
	// Only contiguous text chunks emitted after the last non-text chunk can join into new markup.
	textStart := len(*chunks)

	flushGap := func(keep bool) {
		keptComment := false
		for _, slot := range pending {
			if slot.comment {
				keptComment = true
				break
			}
		}
		for _, slot := range pending {
			if slot.chunkIdx >= 0 {
				if keep && (!spaced || keptComment) {
					(*chunks)[slot.chunkIdx] = " "
					spaced = true
				}
			} else {
				spaced = false
			}
		}
		pending = pending[:0]
	}

	reserveSpace := func() {
		idx := len(*chunks)
		*chunks = append(*chunks, "")
		pending = append(pending, pendingSlot{chunkIdx: idx})
	}

	emitOpaque := func(text string, isComment bool) {
		*chunks = append(*chunks, text)
		textStart = len(*chunks)
		pending = append(pending, pendingSlot{chunkIdx: -1, comment: isComment})
	}

	for i := 0; i < len(parts); i++ {
		p := parts[i]
		if removableComment(p, options) {
			comment = true
			continue
		}
		if blankRaw(p) {
			continue
		}
		if closeAbs, ok := templateEnds[base+i]; ok {
			closeIdx := closeAbs - base
			*chunks = append(*chunks, htmlPartText(p))
			emitHTML(parts[i+1:closeIdx], base+i+1, templateEnds, options, chunks)
			*chunks = append(*chunks, htmlPartText(parts[closeIdx]))
			textStart = len(*chunks)
			pending = append(pending, pendingSlot{chunkIdx: -1})
			i = closeIdx
			continue
		}
		if htmlInvisiblePart(p) || p.raw && (p.name == "script" || p.name == "style") && !p.inside {
			emitOpaque(htmlPartText(p), p.kind == html.CommentToken)
			continue
		}
		if p.kind == html.TextToken && !p.protected && !p.raw {
			if trim(p.text) == "" {
				reserveSpace()
				continue
			}
			if !strings.ContainsRune(p.text, '\v') {
				leading := len(p.text) > 0 && space(p.text[0])
				trailing := len(p.text) > 0 && space(p.text[len(p.text)-1])
				if leading {
					reserveSpace()
				}
				p.text = collapseHTMLSpace(trim(p.text))
				flushGap(haveLeft && htmlInline(left, true) && htmlInline(p, false))
				if comment && !spaced {
					separateHTMLChunks(chunks, textStart, p.text)
				}
				*chunks = append(*chunks, p.text)
				spaced = false
				if trailing {
					reserveSpace()
				}
				left, haveLeft, comment = p, true, false
				continue
			}
		}
		flushGap(haveLeft && htmlInline(left, true) && htmlInline(p, false))
		if p.kind == html.TextToken {
			if comment && !spaced {
				separateHTMLChunks(chunks, textStart, p.text)
			}
			*chunks = append(*chunks, htmlPartText(p))
		} else {
			*chunks = append(*chunks, htmlPartText(p))
			textStart = len(*chunks)
		}
		left, haveLeft, comment, spaced = p, true, false, false
	}
	flushGap(false)
}

func separateHTMLChunks(chunks *[]string, start int, right string) {
	if right == "" {
		return
	}
	// Find the last non-empty chunk since start.
	lastIdx := len(*chunks) - 1
	for lastIdx >= start && (*chunks)[lastIdx] == "" {
		lastIdx--
	}
	if lastIdx < start {
		return
	}
	last := (*chunks)[lastIdx]
	if last[len(last)-1] == '<' && (alpha(right[0]) || strings.IndexByte("!?/", right[0]) >= 0) {
		(*chunks)[lastIdx] = last[:len(last)-1] + "&lt;"
		return
	}
	if last[len(last)-1] == '&' && (alpha(right[0]) || right[0] == '#') {
		(*chunks)[lastIdx] = last[:len(last)-1] + "&amp;"
		return
	}
	if !word(right[0]) && right[0] != ';' {
		return
	}
	// A partial named or numeric character reference stays separated by a
	// zero-width comment. Bound the lookback per join.
	checked := 0
	for ci := lastIdx; ci >= start && checked < 64; ci-- {
		s := (*chunks)[ci]
		for j := len(s) - 1; j >= 0 && checked < 64; j-- {
			b := s[j]
			if b == '&' {
				*chunks = append(*chunks, "<!---->")
				return
			}
			if !word(b) && b != '#' {
				return
			}
			checked++
		}
	}
	if checked >= 64 {
		*chunks = append(*chunks, "<!---->")
	}
}

func separateHTMLText(out []byte, start int, right string) []byte {
	if right == "" || len(out) <= start {
		return out
	}
	if out[len(out)-1] == '<' && (alpha(right[0]) || strings.IndexByte("!?/", right[0]) >= 0) {
		return append(out[:len(out)-1], "&lt;"...)
	}
	if out[len(out)-1] == '&' && (alpha(right[0]) || right[0] == '#') {
		return append(out[:len(out)-1], "&amp;"...)
	}
	if !word(right[0]) && right[0] != ';' {
		return out
	}
	// A partial named or numeric character reference stays separated by a
	// zero-width comment. Bound the lookback per join.
	for i := len(out) - 1; i >= max(start, len(out)-64); i-- {
		if out[i] == '&' {
			return append(out, "<!---->"...)
		}
		if !word(out[i]) && out[i] != '#' {
			return out
		}
	}
	if len(out)-start >= 64 {
		return append(out, "<!---->"...)
	}
	return out
}

func collapseHTMLSpace(s string) string {
	var out strings.Builder
	for i := 0; i < len(s); {
		if space(s[i]) {
			i = skipSpace(s, i)
			out.WriteByte(' ')
		} else {
			out.WriteByte(s[i])
			i++
		}
	}
	return out.String()
}

func htmlPartText(p htmlPart) string {
	if p.protected || !isStart(p) && p.kind != html.EndTagToken {
		return p.text
	}
	var out strings.Builder
	// Minify only attribute separators. The state distinguishes quotes in
	// values from quotes in malformed attribute names and unquoted values.
	const (
		name = iota
		beforeAttr
		attr
		afterAttr
		beforeValue
		unquoted
		quoted
	)
	state := name
	var quote byte
	for i := 0; i < len(p.text); {
		b := p.text[i]
		switch state {
		case name:
			if space(b) {
				state = beforeAttr
			}
		case beforeAttr:
			if !space(b) && b != '/' && b != '>' {
				state = attr
			}
		case attr:
			if b == '=' {
				state = beforeValue
			} else if space(b) {
				state = afterAttr
			}
		case afterAttr:
			if b == '=' {
				state = beforeValue
			} else if !space(b) && b != '>' && b != '/' {
				state = attr
			}
		case beforeValue:
			if b == '"' || b == '\'' {
				state, quote = quoted, b
			} else if !space(b) {
				state = unquoted
			}
		case unquoted:
			if space(b) {
				state = beforeAttr
			}
		case quoted:
			if b == quote {
				state = beforeAttr
			}
			out.WriteByte(b)
			i++
			continue
		}
		if space(b) {
			out.WriteByte(' ')
			i = skipSpace(p.text, i)
		} else {
			out.WriteByte(b)
			i++
		}
	}
	return out.String()
}
