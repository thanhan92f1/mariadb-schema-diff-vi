package ddl

import (
	"regexp"
	"strings"
)

// Column is a column definition; def holds the tokens after the name.
type Column struct {
	Name string
	def  []token
}

// Definition returns the column definition as written (without the name).
func (c Column) Definition() string { return render(c.def) }

// Normalized returns a canonical form used for comparison.
func (c Column) Normalized() string { return strings.Join(normalizeDef(c.def), " ") }

// TypeSignature is the normalized data type including charset and collation.
func (c Column) TypeSignature() string {
	var parts []string
	for _, p := range normalizeDef(c.def) {
		if typeStopWords[p] {
			break
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, " ")
}

// NotNull reports whether the column is declared NOT NULL.
func (c Column) NotNull() bool {
	return strings.Contains(" "+c.Normalized()+" ", " not null ")
}

// Index is a PRIMARY KEY, UNIQUE, KEY, FULLTEXT, SPATIAL or VECTOR index.
type Index struct {
	Kind    string // PRIMARY, UNIQUE, KEY, FULLTEXT, SPATIAL, VECTOR
	Name    string
	Columns []string // normalized parts such as "email(20)" or "created_at desc"
	tail    []token  // index options (COMMENT, M=, DISTANCE=...)
}

// Signature is used to decide whether an index changed.
func (ix Index) Signature() string {
	tail := strings.Join(normalizeDef(ix.tail), " ")
	tail = strings.TrimSpace(strings.ReplaceAll(" "+tail+" ", " using btree ", " "))
	return ix.Kind + "(" + strings.Join(ix.Columns, ",") + ")" + tail
}

// Definition renders the index for CREATE TABLE / ALTER TABLE ADD.
func (ix Index) Definition() string {
	cols := "(" + strings.Join(quoteParts(ix.Columns), ", ") + ")"
	var head string
	switch ix.Kind {
	case "PRIMARY":
		head = "PRIMARY KEY " + cols
	case "KEY":
		head = "KEY " + QuoteIdent(ix.Name) + " " + cols
	default:
		head = ix.Kind + " KEY " + QuoteIdent(ix.Name) + " " + cols
	}
	if tail := render(ix.tail); tail != "" {
		head += " " + tail
	}
	return head
}

// ForeignKey is a FOREIGN KEY constraint.
type ForeignKey struct {
	Name       string
	Columns    []string
	RefTable   string
	RefColumns []string
	Actions    string // normalized "on delete cascade on update set null"
	named      bool
}

// Signature identifies a foreign key independent of its (generated) name.
func (fk ForeignKey) Signature() string {
	return "(" + strings.Join(fk.Columns, ",") + ")->" + fk.RefTable + "(" + strings.Join(fk.RefColumns, ",") + ")" + fk.Actions
}

// Definition renders the constraint for ALTER TABLE ADD.
func (fk ForeignKey) Definition() string {
	var b strings.Builder
	if fk.named {
		b.WriteString("CONSTRAINT " + QuoteIdent(fk.Name) + " ")
	}
	b.WriteString("FOREIGN KEY (" + strings.Join(quoteParts(fk.Columns), ", ") + ") REFERENCES " +
		QuoteIdent(fk.RefTable) + " (" + strings.Join(quoteParts(fk.RefColumns), ", ") + ")")
	if fk.Actions != "" {
		b.WriteString(" " + strings.ToUpper(fk.Actions))
	}
	return b.String()
}

// Check is a named CHECK constraint.
type Check struct {
	Name string
	expr []token
}

// Normalized returns the canonical expression.
func (c Check) Normalized() string { return strings.Join(normalizeDef(c.expr), " ") }

// Definition renders the constraint for ALTER TABLE ADD.
func (c Check) Definition() string {
	return "CONSTRAINT " + QuoteIdent(c.Name) + " CHECK (" + render(c.expr) + ")"
}

// Table is one CREATE TABLE statement.
type Table struct {
	Name        string
	Columns     []Column
	Indexes     []Index
	ForeignKeys []ForeignKey
	Checks      []Check

	// Options holds engine, charset, collate and comment (lower-case keys).
	Options map[string]string
}

// Column finds a column by name (case-insensitive).
func (t *Table) Column(name string) (Column, bool) {
	for _, c := range t.Columns {
		if strings.EqualFold(c.Name, name) {
			return c, true
		}
	}
	return Column{}, false
}

// Index finds an index by name (case-insensitive).
func (t *Table) Index(name string) (Index, bool) {
	for _, ix := range t.Indexes {
		if strings.EqualFold(ix.Name, name) {
			return ix, true
		}
	}
	return Index{}, false
}

// Check finds a CHECK constraint by name (case-insensitive).
func (t *Table) Check(name string) (Check, bool) {
	for _, c := range t.Checks {
		if strings.EqualFold(c.Name, name) {
			return c, true
		}
	}
	return Check{}, false
}

// CreateStatement renders CREATE TABLE without foreign keys (they are added
// separately so that tables can be created in any order).
func (t *Table) CreateStatement() string {
	var defs []string
	for _, c := range t.Columns {
		defs = append(defs, QuoteIdent(c.Name)+" "+c.Definition())
	}
	for _, ix := range t.Indexes {
		defs = append(defs, ix.Definition())
	}
	for _, c := range t.Checks {
		defs = append(defs, c.Definition())
	}
	stmt := "CREATE TABLE " + QuoteIdent(t.Name) + " (\n  " + strings.Join(defs, ",\n  ") + "\n)"
	if opts := t.OptionClause(); opts != "" {
		stmt += " " + opts
	}
	return stmt + ";"
}

// OptionClause renders the table options that were declared.
func (t *Table) OptionClause() string {
	var parts []string
	if v := t.Options["engine"]; v != "" {
		parts = append(parts, "ENGINE="+v)
	}
	if v := t.Options["charset"]; v != "" {
		parts = append(parts, "DEFAULT CHARSET="+v)
	}
	if v := t.Options["collate"]; v != "" {
		parts = append(parts, "COLLATE="+v)
	}
	if v, ok := t.Options["comment"]; ok {
		parts = append(parts, "COMMENT="+QuoteString(v))
	}
	return strings.Join(parts, " ")
}

// Schema is a set of tables.
type Schema struct {
	Tables   map[string]*Table // keyed by lower-case name
	Warnings []string
}

// Table finds a table by name (case-insensitive).
func (s *Schema) Table(name string) (*Table, bool) {
	t, ok := s.Tables[strings.ToLower(name)]
	return t, ok
}

// QuoteIdent quotes an identifier with backticks.
func QuoteIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

// QuoteString quotes a string literal with single quotes.
func QuoteString(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `''`).Replace(s) + "'"
}

var partRe = regexp.MustCompile(`^([^\s(]+)(.*)$`)

// quoteParts quotes the column name of index parts such as "email(20) desc".
func quoteParts(parts []string) []string {
	out := make([]string, len(parts))
	for i, p := range parts {
		m := partRe.FindStringSubmatch(p)
		out[i] = QuoteIdent(m[1]) + strings.ToUpper(m[2])
	}
	return out
}
