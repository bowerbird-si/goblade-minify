package minify

import (
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

// Eligible checks whether HTTP status and headers permit transforming a buffered
// response, the Go equivalent of PHP's Minifier::shouldProcessMinify.
func Eligible(status int, headers http.Header) bool {
	if status >= 100 && status < 200 || status == 204 || status == 205 || status == 206 || status == 304 {
		return false
	}
	for name, values := range headers {
		switch strings.ToLower(name) {
		case "content-disposition", "content-range", "trailer", "transfer-encoding", "etag", "last-modified", "content-md5", "content-digest", "repr-digest", "digest":
			return false
		case "content-encoding":
			for _, value := range values {
				if !strings.EqualFold(strings.TrimSpace(value), "identity") {
					return false
				}
			}
		case "content-type":
			for _, value := range values {
				essence, _, _ := strings.Cut(value, ";")
				if !strings.EqualFold(strings.Trim(essence, " \t"), "text/html") {
					return false
				}
			}
		case "content-security-policy", "content-security-policy-report-only":
			for _, value := range values {
				if hasHash(value, true) {
					return false
				}
			}
		}
	}
	return true
}

func hasHash(value string, quoted bool) bool {
	value = strings.ToLower(value)
	for _, algorithm := range []string{"sha256-", "sha384-", "sha512-"} {
		if quoted {
			algorithm = "'" + algorithm
		}
		if strings.Contains(value, algorithm) {
			return true
		}
	}
	return false
}

// Ignored matches PHP's minify.ignore against an escaped path, with one URL
// decode and case-sensitive asterisks. For example, "admin/*" matches "/admin/users".
func Ignored(escapedPath string, patterns []string) bool {
	trimmed := strings.Trim(escapedPath, "/")
	path, err := url.PathUnescape(trimmed)
	if err != nil || !utf8.ValidString(path) {
		return false
	}
	if path == "" {
		path = "/"
	}
	for _, pattern := range patterns {
		prefix, rest, found := strings.Cut(pattern, "*")
		if !found {
			if path == pattern {
				return true
			}
			continue
		}
		value, ok := strings.CutPrefix(path, prefix)
		if !ok {
			continue
		}
		for {
			piece, more, found := strings.Cut(rest, "*")
			if !found {
				if strings.HasSuffix(value, piece) {
					return true
				}
				break
			}
			_, after, matched := strings.Cut(value, piece)
			if !matched {
				break
			}
			value, rest = after, more
		}
	}
	return false
}
