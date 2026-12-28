// Package ddl reads MariaDB/MySQL CREATE TABLE statements (as written by
// SHOW CREATE TABLE, mariadb-dump or by hand) into a comparable model.
package ddl

import (
	"strings"
	"unicode"
)

type tokenKind int

const (
	tokWord   tokenKind = iota // keyword or unquoted identifier
	tokIdent                   // `quoted identifier`
	tokString                  // 'string' or "string"
	tokNumber                  // 42, -1, 3.14
	tokPunct                   // ( ) , = ; and other single characters
)

// token is one lexical unit; start and end are rune offsets in the source.
type token struct {
	kind       tokenKind
	text       string // as written
	value      string // unquoted value for identifiers and strings
	start, end int
}

func (t token) is(kind tokenKind, text string) bool {
	return t.kind == kind && strings.EqualFold(t.text, text)
}

// isWord reports whether t is the unquoted word w (case-insensitive).
func (t token) isWord(w string) bool { return t.is(tokWord, w) }

// isPunct reports whether t is the punctuation character p.
func (t token) isPunct(p string) bool { return t.kind == tokPunct && t.text == p }

// name returns the identifier value of a word or quoted identifier.
func (t token) name() string {
	if t.kind == tokIdent {
		return t.value
	}
	return t.text
}

func isWordRune(r rune) bool {
	return r == '_' || r == '$' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// lex splits SQL into tokens, dropping whitespace and comments.
func lex(src []rune) []token {
	var toks []token
	for i := 0; i < len(src); {
		c := src[i]
		next := rune(0)
		if i+1 < len(src) {
			next = src[i+1]
		}
		switch {
		case unicode.IsSpace(c):
			i++
		case c == '#' || (c == '-' && next == '-' && (i+2 >= len(src) || unicode.IsSpace(src[i+2]))):
			i = lineEnd(src, i)
		case c == '/' && next == '*':
			i = blockEnd(src, i+2)
		case c == '\'' || c == '"' || c == '`':
			end := quotedEnd(src, i+1, c)
			raw := string(src[i:end])
			kind := tokString
			if c == '`' {
				kind = tokIdent
			}
			toks = append(toks, token{kind: kind, text: raw, value: unquote(raw), start: i, end: end})
			i = end
		case unicode.IsDigit(c) || (c == '-' && unicode.IsDigit(next) && signAllowed(toks)):
			end := i + 1
			for end < len(src) && (isWordRune(src[end]) || src[end] == '.') {
				end++
			}
			toks = append(toks, token{kind: tokNumber, text: string(src[i:end]), start: i, end: end})
			i = end
		case isWordRune(c):
			end := i + 1
			for end < len(src) && isWordRune(src[end]) {
				end++
			}
			toks = append(toks, token{kind: tokWord, text: string(src[i:end]), start: i, end: end})
			i = end
		default:
			toks = append(toks, token{kind: tokPunct, text: string(c), start: i, end: i + 1})
			i++
		}
	}
	return toks
}

// signAllowed: a '-' starts a negative number after a keyword or punctuation.
func signAllowed(toks []token) bool {
	if len(toks) == 0 {
		return true
	}
	last := toks[len(toks)-1]
	return last.kind == tokWord || last.kind == tokPunct
}

func lineEnd(src []rune, i int) int {
	for i < len(src) && src[i] != '\n' {
		i++
	}
	return i
}

func blockEnd(src []rune, i int) int {
	for i+1 < len(src) {
		if src[i] == '*' && src[i+1] == '/' {
			return i + 2
		}
		i++
	}
	return len(src)
}

func quotedEnd(src []rune, i int, quote rune) int {
	for i < len(src) {
		c := src[i]
		switch {
		case c == '\\' && quote != '`':
			i += 2
		case c == quote && i+1 < len(src) && src[i+1] == quote:
			i += 2
		case c == quote:
			return i + 1
		default:
			i++
		}
	}
	return len(src)
}

func unquote(raw string) string {
	if len(raw) < 2 {
		return raw
	}
	quote := raw[:1]
	inner := strings.TrimSuffix(raw[1:], quote)
	inner = strings.ReplaceAll(inner, quote+quote, quote)
	if quote != "`" {
		inner = strings.NewReplacer(`\\`, `\`, `\'`, `'`, `\"`, `"`, `\n`, "\n", `\t`, "\t", `\0`, "\x00").Replace(inner)
	}
	return inner
}

// Statement is one SQL statement of a script.
type Statement struct {
	Text   string
	tokens []token
}

// SplitStatements splits a script on semicolons outside quotes and comments.
// Statements without tokens (for example only comments) are skipped.
func SplitStatements(src string) []Statement {
	runes := []rune(src)
	var out []Statement
	var current []token
	flush := func() {
		if len(current) > 0 {
			text := string(runes[current[0].start:current[len(current)-1].end])
			out = append(out, Statement{Text: text, tokens: current})
		}
		current = nil
	}
	for _, t := range lex(runes) {
		if t.isPunct(";") {
			flush()
			continue
		}
		current = append(current, t)
	}
	flush()
	return out
}
