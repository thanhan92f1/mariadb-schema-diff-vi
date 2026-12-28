package ddl

import (
	"regexp"
	"strings"
)

// Integer types whose display width (int(11)) carries no meaning.
var intTypes = map[string]bool{
	"tinyint": true, "smallint": true, "mediumint": true, "int": true,
	"integer": true, "bigint": true,
}

// Words that end the data-type part of a column definition.
var typeStopWords = map[string]bool{
	"not": true, "null": true, "default": true, "auto_increment": true, "comment": true,
	"generated": true, "as": true, "on": true, "invisible": true, "check": true,
	"primary": true, "unique": true, "references": true,
}

var timestampFuncs = map[string]bool{
	"current_timestamp": true, "now": true, "localtime": true, "localtimestamp": true,
}

var numericRe = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// normalizeDef returns canonical pieces of a definition so that the same
// column written by hand and by SHOW CREATE TABLE compares equal:
// lower-case keywords, unquoted identifiers, no integer display width, no
// redundant NULL / DEFAULT NULL, CHARSET = CHARACTER SET, one spelling of
// CURRENT_TIMESTAMP and unquoted numeric defaults.
func normalizeDef(def []token) []string {
	toks := def
	if len(toks) >= 4 && toks[0].kind == tokWord && intTypes[strings.ToLower(toks[0].text)] &&
		toks[1].isPunct("(") && toks[2].kind == tokNumber && toks[3].isPunct(")") {
		toks = append([]token{toks[0]}, toks[4:]...)
	}
	var out []string
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		lower := strings.ToLower(t.text)
		nextIs := func(word string) bool { return i+1 < len(toks) && toks[i+1].isWord(word) }
		switch {
		case t.kind == tokWord && lower == "default" && nextIs("null"):
			i++
		case t.kind == tokWord && lower == "null" && (len(out) == 0 || out[len(out)-1] != "not"):
			// explicit NULL is the default
		case t.kind == tokWord && lower == "charset":
			out = append(out, "character", "set")
		case t.kind == tokWord && timestampFuncs[lower]:
			piece, skip := timestampPiece(toks[i+1:])
			out = append(out, piece)
			i += skip
		case t.kind == tokWord && lower == "default" && i+1 < len(toks) &&
			toks[i+1].kind == tokString && numericRe.MatchString(toks[i+1].value):
			out = append(out, "default", toks[i+1].value)
			i++
		case t.kind == tokWord || t.kind == tokIdent:
			out = append(out, strings.ToLower(t.name()))
		default:
			out = append(out, t.text)
		}
	}
	return joinParens(out)
}

// timestampPiece renders current_timestamp, consuming "()" or "(n)".
func timestampPiece(rest []token) (string, int) {
	if len(rest) >= 2 && rest[0].isPunct("(") && rest[1].isPunct(")") {
		return "current_timestamp()", 2
	}
	if len(rest) >= 3 && rest[0].isPunct("(") && rest[1].kind == tokNumber && rest[2].isPunct(")") {
		return "current_timestamp(" + rest[1].text + ")", 3
	}
	return "current_timestamp()", 0
}

// joinParens glues parenthesised groups to the preceding word:
// ["varchar", "(", "100", ")"] -> ["varchar(100)"].
func joinParens(pieces []string) []string {
	var out []string
	depth := 0
	for _, p := range pieces {
		switch {
		case depth > 0:
			out[len(out)-1] += gluePiece(out[len(out)-1], p)
		case p == "(" && len(out) > 0:
			out[len(out)-1] += p
		default:
			out = append(out, p)
			if p != "(" {
				continue
			}
		}
		if p == "(" {
			depth++
		} else if p == ")" {
			depth--
		}
	}
	return out
}

func gluePiece(prev, p string) string {
	if p == ")" || p == "," || strings.HasSuffix(prev, "(") || strings.HasSuffix(prev, ",") {
		return p
	}
	return " " + p
}

// render prints tokens as written, with conventional spacing.
func render(toks []token) string {
	var b strings.Builder
	for i, t := range toks {
		if i > 0 && needsSpace(toks[i-1], t) {
			b.WriteByte(' ')
		}
		b.WriteString(t.text)
	}
	return b.String()
}

func needsSpace(prev, t token) bool {
	switch {
	case prev.isPunct("(") || prev.isPunct("."):
		return false
	case t.isPunct(")") || t.isPunct(",") || t.isPunct("."):
		return false
	case t.isPunct("(") && (prev.kind == tokWord || prev.kind == tokIdent):
		return false
	case isOperator(prev) && isOperator(t):
		return false
	}
	return true
}

func isOperator(t token) bool {
	return t.kind == tokPunct && strings.ContainsAny(t.text, "<>=!")
}
