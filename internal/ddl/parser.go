package ddl

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Parse reads every CREATE TABLE statement of a script. Other statements
// (SET, DROP, INSERT, LOCK TABLES...) are ignored; ALTER TABLE and CREATE
// INDEX produce a warning because their effect is not applied.
func Parse(src string) (*Schema, error) {
	schema := &Schema{Tables: map[string]*Table{}}
	for _, st := range SplitStatements(src) {
		toks := st.tokens
		if !isCreateTable(toks) {
			if isIgnoredDDL(toks) {
				schema.Warnings = append(schema.Warnings, "ignored: "+snippet(st.Text))
			}
			continue
		}
		table, warnings, err := parseCreateTable(toks)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", snippet(st.Text), err)
		}
		schema.Warnings = append(schema.Warnings, warnings...)
		schema.Tables[strings.ToLower(table.Name)] = table
	}
	return schema, nil
}

func snippet(text string) string {
	flat := strings.Join(strings.Fields(text), " ")
	if r := []rune(flat); len(r) > 60 {
		return string(r[:59]) + "…"
	}
	return flat
}

func isCreateTable(toks []token) bool {
	i := 0
	if len(toks) == 0 || !toks[0].isWord("create") {
		return false
	}
	i++
	if i+1 < len(toks) && toks[i].isWord("or") && toks[i+1].isWord("replace") {
		i += 2
	}
	return i < len(toks) && toks[i].isWord("table")
}

func isIgnoredDDL(toks []token) bool {
	if len(toks) < 2 {
		return false
	}
	if toks[0].isWord("alter") && toks[1].isWord("table") {
		return true
	}
	if !toks[0].isWord("create") {
		return false
	}
	for _, t := range toks[1:min(3, len(toks))] {
		if t.isWord("index") {
			return true
		}
	}
	return false
}

type parser struct {
	toks []token
	pos  int
}

func (p *parser) eof() bool { return p.pos >= len(p.toks) }

func (p *parser) peek() token {
	if p.eof() {
		return token{}
	}
	return p.toks[p.pos]
}

func (p *parser) acceptWord(w string) bool {
	if p.peek().isWord(w) {
		p.pos++
		return true
	}
	return false
}

func (p *parser) expectWord(w string) error {
	if !p.acceptWord(w) {
		return fmt.Errorf("expected %s near %q", strings.ToUpper(w), p.peek().text)
	}
	return nil
}

// name reads `name` or `db`.`name` and returns the last part.
func (p *parser) name() (string, error) {
	t := p.peek()
	if t.kind != tokWord && t.kind != tokIdent {
		return "", fmt.Errorf("expected a name near %q", t.text)
	}
	p.pos++
	name := t.name()
	for p.peek().isPunct(".") && p.pos+1 < len(p.toks) {
		name = p.toks[p.pos+1].name()
		p.pos += 2
	}
	return name, nil
}

func parseCreateTable(toks []token) (*Table, []string, error) {
	p := &parser{toks: toks}
	if err := p.expectWord("create"); err != nil {
		return nil, nil, err
	}
	if p.acceptWord("or") {
		if err := p.expectWord("replace"); err != nil {
			return nil, nil, err
		}
	}
	if err := p.expectWord("table"); err != nil {
		return nil, nil, err
	}
	if p.acceptWord("if") {
		if err := p.expectWord("not"); err != nil {
			return nil, nil, err
		}
		if err := p.expectWord("exists"); err != nil {
			return nil, nil, err
		}
	}
	name, err := p.name()
	if err != nil {
		return nil, nil, err
	}
	if !p.peek().isPunct("(") {
		return nil, nil, errors.New("only CREATE TABLE with a column list is supported (not LIKE / AS SELECT)")
	}
	p.pos++
	defs, err := p.definitions()
	if err != nil {
		return nil, nil, err
	}
	t := &Table{Name: name, Options: map[string]string{}}
	var warnings []string
	for _, d := range defs {
		w, err := t.addDefinition(d)
		if err != nil {
			return nil, nil, err
		}
		warnings = append(warnings, w...)
	}
	warnings = append(warnings, t.parseOptions(p.toks[p.pos:])...)
	t.nameUnnamed()
	return t, warnings, nil
}

// definitions splits the parenthesised body on top-level commas.
func (p *parser) definitions() ([][]token, error) {
	var defs [][]token
	var current []token
	depth := 0
	for !p.eof() {
		t := p.toks[p.pos]
		p.pos++
		switch {
		case t.isPunct(")") && depth == 0:
			return append(defs, current), nil
		case t.isPunct(",") && depth == 0:
			defs = append(defs, current)
			current = nil
			continue
		case t.isPunct("("):
			depth++
		case t.isPunct(")"):
			depth--
		}
		current = append(current, t)
	}
	return nil, errors.New("missing closing parenthesis")
}

func isAnyWord(t token, words ...string) bool {
	for _, w := range words {
		if t.isWord(w) {
			return true
		}
	}
	return false
}

func (t *Table) addDefinition(d []token) ([]string, error) {
	if len(d) == 0 {
		return nil, errors.New("empty definition")
	}
	first, rest := d[0], d[1:]
	switch {
	case first.isWord("constraint"):
		name := ""
		if len(rest) > 0 && !isAnyWord(rest[0], "primary", "unique", "foreign", "check") {
			name = rest[0].name()
			rest = rest[1:]
		}
		return nil, t.addConstraint(name, rest)
	case isAnyWord(first, "primary", "unique", "foreign", "check"):
		return nil, t.addConstraint("", d)
	case isAnyWord(first, "key", "index"):
		return nil, t.addIndex("KEY", rest, "")
	case isAnyWord(first, "fulltext", "spatial", "vector"):
		if len(rest) > 0 && isAnyWord(rest[0], "key", "index") {
			rest = rest[1:]
		}
		return nil, t.addIndex(strings.ToUpper(first.text), rest, "")
	case first.isWord("period"):
		return []string{t.Name + ": PERIOD definitions are not compared"}, nil
	}
	return t.addColumn(first.name(), rest), nil
}

// addColumn stores a column and moves inline PRIMARY KEY / UNIQUE to indexes.
func (t *Table) addColumn(name string, def []token) []string {
	var cleaned []token
	var warnings []string
	for i := 0; i < len(def); i++ {
		switch {
		case def[i].isWord("primary") && i+1 < len(def) && def[i+1].isWord("key"):
			t.Indexes = append(t.Indexes, Index{Kind: "PRIMARY", Name: "PRIMARY", Columns: []string{strings.ToLower(name)}})
			i++
		case def[i].isWord("unique"):
			if i+1 < len(def) && def[i+1].isWord("key") {
				i++
			}
			t.Indexes = append(t.Indexes, Index{Kind: "UNIQUE", Columns: []string{strings.ToLower(name)}})
		default:
			if def[i].isWord("references") {
				warnings = append(warnings, fmt.Sprintf("%s.%s: inline REFERENCES is kept in the column definition; prefer a FOREIGN KEY clause", t.Name, name))
			}
			cleaned = append(cleaned, def[i])
		}
	}
	t.Columns = append(t.Columns, Column{Name: name, def: cleaned})
	return warnings
}

func (t *Table) addConstraint(name string, d []token) error {
	if len(d) == 0 {
		return errors.New("empty constraint")
	}
	rest := d[1:]
	switch {
	case d[0].isWord("primary"):
		if len(rest) > 0 && rest[0].isWord("key") {
			rest = rest[1:]
		}
		return t.addIndex("PRIMARY", rest, "PRIMARY")
	case d[0].isWord("unique"):
		if len(rest) > 0 && isAnyWord(rest[0], "key", "index") {
			rest = rest[1:]
		}
		return t.addIndex("UNIQUE", rest, name)
	case d[0].isWord("foreign"):
		if len(rest) > 0 && rest[0].isWord("key") {
			rest = rest[1:]
		}
		return t.addForeignKey(name, rest)
	case d[0].isWord("check"):
		expr, _, err := parenGroup(rest)
		if err != nil {
			return err
		}
		t.Checks = append(t.Checks, Check{Name: name, expr: expr})
		return nil
	}
	return fmt.Errorf("unsupported constraint near %q", d[0].text)
}

func (t *Table) addIndex(kind string, toks []token, fallback string) error {
	name := fallback
	if kind != "PRIMARY" && len(toks) > 0 && !toks[0].isPunct("(") && !toks[0].isWord("using") {
		name = toks[0].name()
		toks = toks[1:]
	}
	if len(toks) >= 2 && toks[0].isWord("using") {
		toks = toks[2:]
	}
	inner, rest, err := parenGroup(toks)
	if err != nil {
		return err
	}
	if kind == "PRIMARY" {
		name = "PRIMARY"
	}
	t.Indexes = append(t.Indexes, Index{Kind: kind, Name: name, Columns: indexParts(inner), tail: rest})
	return nil
}

func (t *Table) addForeignKey(name string, toks []token) error {
	if len(toks) > 0 && !toks[0].isPunct("(") {
		toks = toks[1:] // optional index name
	}
	cols, rest, err := parenGroup(toks)
	if err != nil {
		return err
	}
	if len(rest) == 0 || !rest[0].isWord("references") {
		return errors.New("FOREIGN KEY without REFERENCES")
	}
	p := &parser{toks: rest[1:]}
	ref, err := p.name()
	if err != nil {
		return err
	}
	refCols, actions, err := parenGroup(p.toks[p.pos:])
	if err != nil {
		return err
	}
	t.ForeignKeys = append(t.ForeignKeys, ForeignKey{
		Name:       name,
		named:      name != "",
		Columns:    names(cols),
		RefTable:   strings.ToLower(ref),
		RefColumns: names(refCols),
		Actions:    normalizeActions(actions),
	})
	return nil
}

// parenGroup returns the tokens inside a leading (...) and the rest.
func parenGroup(toks []token) (inner, rest []token, err error) {
	if len(toks) == 0 || !toks[0].isPunct("(") {
		return nil, nil, errors.New("expected (")
	}
	depth := 0
	for i, t := range toks {
		switch {
		case t.isPunct("("):
			depth++
		case t.isPunct(")"):
			depth--
			if depth == 0 {
				return toks[1:i], toks[i+1:], nil
			}
		}
	}
	return nil, nil, errors.New("missing )")
}

// splitTop splits tokens on top-level commas.
func splitTop(toks []token) [][]token {
	var out [][]token
	var current []token
	depth := 0
	for _, t := range toks {
		switch {
		case t.isPunct(",") && depth == 0:
			out = append(out, current)
			current = nil
			continue
		case t.isPunct("("):
			depth++
		case t.isPunct(")"):
			depth--
		}
		current = append(current, t)
	}
	if len(current) > 0 {
		out = append(out, current)
	}
	return out
}

func names(toks []token) []string {
	var out []string
	for _, part := range splitTop(toks) {
		if len(part) > 0 {
			out = append(out, strings.ToLower(part[0].name()))
		}
	}
	return out
}

// indexParts renders index columns as "name", "name(20)" or "name desc".
func indexParts(toks []token) []string {
	var out []string
	for _, part := range splitTop(toks) {
		if len(part) == 0 {
			continue
		}
		s := strings.ToLower(part[0].name())
		rest := part[1:]
		if len(rest) >= 3 && rest[0].isPunct("(") && rest[1].kind == tokNumber && rest[2].isPunct(")") {
			s += "(" + rest[1].text + ")"
			rest = rest[3:]
		}
		if len(rest) > 0 && rest[0].isWord("desc") {
			s += " desc"
		}
		out = append(out, s)
	}
	return out
}

// normalizeActions keeps ON DELETE / ON UPDATE actions other than the
// default RESTRICT / NO ACTION, in a fixed order.
func normalizeActions(toks []token) string {
	actions := map[string]string{}
	for i := 0; i+2 < len(toks); i++ {
		if !toks[i].isWord("on") || !isAnyWord(toks[i+1], "delete", "update") {
			continue
		}
		event := strings.ToLower(toks[i+1].text)
		action := strings.ToLower(toks[i+2].text)
		if i+3 < len(toks) && isAnyWord(toks[i+2], "set", "no") {
			action += " " + strings.ToLower(toks[i+3].text)
		}
		if action != "restrict" && action != "no action" {
			actions[event] = action
		}
	}
	var parts []string
	for _, event := range []string{"delete", "update"} {
		if a, ok := actions[event]; ok {
			parts = append(parts, "on "+event+" "+a)
		}
	}
	return strings.Join(parts, " ")
}

func (t *Table) parseOptions(toks []token) []string {
	for i := 0; i < len(toks); i++ {
		if toks[i].kind != tokWord {
			continue
		}
		key := strings.ToLower(toks[i].text)
		if key == "character" && i+1 < len(toks) && toks[i+1].isWord("set") {
			key = "charset"
			i++
		}
		switch key {
		case "partition":
			return []string{t.Name + ": partitioning is not compared"}
		case "engine", "charset", "collate", "comment":
			value, next := optionValue(toks, i+1)
			if key == "charset" || key == "collate" {
				value = strings.ToLower(value)
			}
			t.Options[key] = value
			i = next
		}
	}
	return nil
}

func optionValue(toks []token, i int) (string, int) {
	if i < len(toks) && toks[i].isPunct("=") {
		i++
	}
	if i >= len(toks) {
		return "", i
	}
	t := toks[i]
	switch t.kind {
	case tokString, tokIdent:
		return t.value, i
	default:
		return t.text, i
	}
}

// nameUnnamed names indexes, foreign keys and checks the way MariaDB does.
func (t *Table) nameUnnamed() {
	for i := range t.Indexes {
		if t.Indexes[i].Name != "" {
			continue
		}
		base := strings.SplitN(t.Indexes[i].Columns[0], "(", 2)[0]
		base = strings.TrimSuffix(base, " desc")
		name := base
		for n := 2; t.hasIndexName(name, i); n++ {
			name = base + "_" + strconv.Itoa(n)
		}
		t.Indexes[i].Name = name
	}
	n := 0
	for i := range t.ForeignKeys {
		if t.ForeignKeys[i].Name == "" {
			n++
			t.ForeignKeys[i].Name = t.Name + "_ibfk_" + strconv.Itoa(n)
		}
	}
	n = 0
	for i := range t.Checks {
		if t.Checks[i].Name == "" {
			n++
			t.Checks[i].Name = "CONSTRAINT_" + strconv.Itoa(n)
		}
	}
}

func (t *Table) hasIndexName(name string, except int) bool {
	for i, ix := range t.Indexes {
		if i != except && strings.EqualFold(ix.Name, name) {
			return true
		}
	}
	return false
}
