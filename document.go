package minify

import (
	"errors"
	"math"
	"strings"
)

// Stage selects the equivalent of one PHP response middleware.
type Stage uint8

const (
	// HTMLStage collapses HTML whitespace and optionally removes comments.
	HTMLStage Stage = iota
	// CSSStage minifies inline CSS.
	CSSStage
	// JavaScriptStage minifies inline JavaScript.
	JavaScriptStage
)

// Replacement is one pair from PHP's minify.directives configuration.
type Replacement struct{ From, To string }

// DirectiveReplacement controls PHP-style textual replacements after the first real body tag.
type DirectiveReplacement struct {
	Enabled bool
	Pairs   []Replacement
	Keep    []string
}

// Options configures the three-stage equivalent of PHP's Minifier.
type Options struct {
	HTML                                                                  HTMLOptions
	Enabled, InsertSemicolonCSS, InsertSemicolonJS, SkipLDJSON, Obfuscate bool
	Directives                                                            DirectiveReplacement
	Stages                                                                []Stage
	MaxResponseBytes                                                      int
}

// DefaultOptions returns a safe pipeline in Laravel's registration order.
func DefaultOptions() Options {
	return Options{
		HTML: DefaultHTMLOptions(), Enabled: true, SkipLDJSON: true,
		Stages:           []Stage{HTMLStage, CSSStage, JavaScriptStage},
		MaxResponseBytes: defaultLimit,
		Directives:       DirectiveReplacement{Pairs: []Replacement{{"@", "x-on:"}}, Keep: []string{"@vite"}},
	}
}

// ErrObfuscation is returned when PHP's obfuscate setting is requested.
var ErrObfuscation = errors.New("minify: JavaScript obfuscation is unsupported")

// MinifyDocument applies the configured stages in reverse registration order.
// A fragment or an oversized response is returned verbatim.
func MinifyDocument(source string, options Options) (string, error) {
	if options.Obfuscate {
		return source, ErrObfuscation
	}
	var pipeline Pipeline
	for i := len(options.Stages) - 1; i >= 0; i-- {
		var err error
		source, err = pipeline.Run(options.Stages[i], source, options)
		if err != nil {
			return source, err
		}
		if pipeline.skipped {
			break
		}
	}
	return source, nil
}

// IsDocument reports whether the source has explicit html, head and body tags
// and their closing tags in order, as required by PHP's document guard.
func IsDocument(source string) bool { return isDocument(tokenizeHTML(source)) }

func isDocument(parts []htmlPart) bool {
	names := [...]string{"html", "head", "head", "body", "body", "html"}
	start := [...]bool{true, true, false, true, false, false}
	at := 0
	for _, p := range parts {
		if p.name == names[at] && (start[at] && isStart(p) || !start[at] && p.kind == endTag) {
			at++
			if at == len(names) {
				return true
			}
		}
	}
	return false
}

// Pipeline is request-local state for callers applying middleware individually.
// Use its zero value for each new response.
type Pipeline struct {
	original                  string
	outputLimit               int
	started, skipped, ranHTML bool
	minifiedCSS, minifiedJS   []bool
}

// Run executes the equivalent of one PHP middleware against a response.
// For example, a single CSS middleware calls Run(CSSStage, body, options).
func (p *Pipeline) Run(stage Stage, source string, options Options) (string, error) {
	if options.Obfuscate {
		return source, ErrObfuscation
	}
	limit := options.MaxResponseBytes
	if limit <= 0 {
		limit = defaultLimit
	}
	if !options.Enabled || p.skipped || !p.started && len(source) > limit {
		p.skipped = true
		return source, nil
	}
	parts := tokenizeHTML(source)
	if !p.started {
		p.original = source
		p.outputLimit = min(limit, min(math.MaxInt/outputFactor, len(source))*outputFactor)
		if !isDocument(parts) {
			p.skipped = true
			return source, nil
		}
		for _, part := range parts {
			if part.csp {
				p.skipped = true
				return source, nil
			}
		}
		if options.Directives.Enabled {
			var ok bool
			replaced, ok := replaceDirectives(source, parts, options.Directives, p.outputLimit)
			if !ok {
				p.skipped = true
				return source, nil
			}
			if replaced != source {
				source, parts = replaced, tokenizeHTML(replaced)
			}
		}
		p.started = true
	}
	var out string
	switch stage {
	case HTMLStage:
		cssCount, jsCount := 0, 0
		ignoredStyle := false
		for i := range parts {
			part := &parts[i]
			if isStart(*part) {
				if part.name == "style" {
					cssCount++
				}
				if part.name == "script" {
					jsCount++
				}
			}
			if !part.raw {
				continue
			}
			switch part.name {
			case "style":
				if part.inside && trim(part.text) != "" {
					ignoredStyle = true
				}
				if cssCount > 0 && cssCount <= len(p.minifiedCSS) && p.minifiedCSS[cssCount-1] {
					part.text = guardRawRewrite(part.text, collapseCSS(part.text), "style")
				}
			case "script":
				if jsCount > 0 && jsCount <= len(p.minifiedJS) && p.minifiedJS[jsCount-1] {
					part.text = guardRawRewrite(part.text, collapseJS(part.text), "script")
				}
			}
		}
		out = minifyHTML(parts, options.HTML)
		if options.HTML.Policy == PHPPolicy && (p.minifiedCSS == nil || p.minifiedJS == nil || ignoredStyle) &&
			len(out) >= len("<!doctype") && strings.EqualFold(out[:len("<!doctype")], "<!doctype") {
			if end := strings.IndexByte(out, '>'); end >= 0 {
				out = out[:end+1] + "\n" + out[end+1:]
			}
		}
		p.ranHTML = true
	case CSSStage, JavaScriptStage:
		script := stage == JavaScriptStage
		kind := "style"
		if script {
			kind = "script"
		}
		applied := make([]bool, 0)
		var rendered strings.Builder
		for i, part := range parts {
			if isStart(part) && part.name == kind {
				applied = append(applied, false)
			}
			if part.raw && part.name == kind && i > 0 && len(applied) > 0 {
				start := parts[i-1]
				eligible := !part.inside && !start.ignore && trim(part.text) != ""
				if script {
					eligible = eligible && jsType(start.scriptType, options.SkipLDJSON)
				} else {
					eligible = eligible && (trim(start.scriptType) == "" || strings.EqualFold(trim(start.scriptType), "text/css"))
				}
				if eligible {
					before := part.text
					if script {
						part.text = minifyJS(part.text, options.InsertSemicolonJS)
					} else {
						part.text = minifyCSS(part.text, options.InsertSemicolonCSS)
					}
					part.text = guardRawRewrite(before, part.text, kind)
					eligible = part.text != before
				}
				applied[len(applied)-1] = eligible
			}
			rendered.WriteString(part.text)
		}
		if script {
			p.minifiedJS = applied
		} else {
			p.minifiedCSS = applied
		}
		out = rendered.String()
		if options.HTML.Policy == PHPPolicy && p.ranHTML && !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
	default:
		return source, nil
	}
	if len(out) > p.outputLimit {
		p.skipped = true
		return p.original, nil
	}
	return out, nil
}

func jsType(value string, skipLDJSON bool) bool {
	value, _, _ = strings.Cut(strings.ToLower(trim(value)), ";")
	switch trim(value) {
	case "application/ld+json":
		return !skipLDJSON
	case "", "module", "text/javascript", "application/javascript", "application/ecmascript",
		"text/ecmascript", "application/x-javascript", "application/x-ecmascript",
		"text/jscript", "text/livescript", "text/x-ecmascript", "text/x-javascript",
		"text/javascript1.0", "text/javascript1.1", "text/javascript1.2", "text/javascript1.3",
		"text/javascript1.4", "text/javascript1.5":
		return true
	}
	return false
}

func guardRawRewrite(before, after, element string) string {
	if before == after {
		return before
	}
	// The HTML tokenizer, rather than a substring check, also covers the
	// double-escaped script state. Require the exact raw span to survive.
	parts := tokenizeHTML("<" + element + ">" + after + "</" + element + ">")
	if after == "" || len(parts) == 3 && parts[1].raw && parts[1].text == after && parts[2].kind == endTag {
		return after
	}
	return before
}

func replaceDirectives(source string, parts []htmlPart, options DirectiveReplacement, limit int) (string, bool) {
	offset := 0
	for _, part := range parts {
		if isStart(part) && part.name == "body" {
			break
		}
		offset += len(part.text)
	}
	maximum := limit
	var out strings.Builder
	out.WriteString(source[:offset])
	replaceText := func(text string) bool {
		for _, pair := range options.Pairs {
			if pair.From == "" || pair.From == pair.To {
				continue
			}
			count := strings.Count(text, pair.From)
			growth := len(pair.To) - len(pair.From)
			if growth > 0 && count > (maximum-len(text))/growth {
				return false
			}
			text = strings.ReplaceAll(text, pair.From, pair.To)
		}
		if len(text) > maximum-out.Len() {
			return false
		}
		out.WriteString(text)
		return true
	}
	for i := offset; i < len(source); {
		match := ""
		for _, keep := range options.Keep {
			if keep != "" && strings.HasPrefix(source[i:], keep) {
				match = keep
				break
			}
		}
		if match == "" {
			i++
			continue
		}
		if !replaceText(source[offset:i]) || len(match) > maximum-out.Len() {
			return source, false
		}
		out.WriteString(match)
		i += len(match)
		offset = i
	}
	if !replaceText(source[offset:]) {
		return source, false
	}
	return out.String(), true
}
