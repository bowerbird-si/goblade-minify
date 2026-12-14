package minify

import "strings"

const (
	defaultLimit = 1024 * 1024
	// outputFactor bounds the expansion of each stage.
	outputFactor = 4
)

func space(b byte) bool {
	switch b {
	case ' ', '\t', '\r', '\n', '\v', '\f':
		return true
	}
	return false
}

func trim(s string) string { return strings.Trim(s, " \t\r\n\v\f") }

func skipSpace(s string, i int) int {
	for i < len(s) && space(s[i]) {
		i++
	}
	return i
}

func byteAt(s string, i int) byte {
	if i >= 0 && i < len(s) {
		return s[i]
	}
	return 0
}

func alpha(c byte) bool { return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' }
func digit(c byte) bool { return '0' <= c && c <= '9' }
func word(c byte) bool  { return alpha(c) || digit(c) || c == '_' }
func ident(c byte) bool { return word(c) || c >= 128 || c == '-' }
func hex(c byte) bool   { return digit(c) || 'a' <= c|32 && c|32 <= 'f' }

func quotedEnd(s string, i int) int {
	for j := i + 1; j < len(s); j++ {
		switch s[j] {
		case s[i]:
			return j + 1
		case '\\':
			j++
		}
	}
	return -1
}

func bounded(input, output string) string {
	if len(output)/outputFactor > len(input) || len(output)/outputFactor == len(input) && len(output)%outputFactor != 0 {
		return input
	}
	return output
}

func inList(set, token string) bool {
	if token == "" || len(token) > len(set) {
		return false
	}
	for i := 0; i < len(set); {
		end := strings.IndexByte(set[i:], ' ')
		if end < 0 {
			return set[i:] == token
		}
		if set[i:i+end] == token {
			return true
		}
		i += end + 1
	}
	return false
}
