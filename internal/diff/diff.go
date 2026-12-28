// Package diff compares two schemas and produces ordered ALTER statements.
package diff

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/thanhan92f1/mariadb-schema-diff-vi/internal/ddl"
)

// Risk classifies a statement that can lose data or rewrite a table.
type Risk string

// Risk values; RiskNone marks a safe statement.
const (
	RiskNone           Risk = ""
	RiskDropTable      Risk = "drop_table"
	RiskDropColumn     Risk = "drop_column"
	RiskTypeChange     Risk = "type_change"
	RiskNotNull        Risk = "not_null"
	RiskConvertCharset Risk = "convert_charset"
	RiskEngine         Risk = "engine"
)

// Statement is one SQL statement of the migration.
type Statement struct {
	Table  string
	SQL    string
	Risk   Risk
	Column string // column concerned, for column risks
}

// Plan is the ordered list of statements turning one schema into another.
type Plan struct {
	Statements []Statement
}

// Destructive returns the statements that carry a risk.
func (p Plan) Destructive() []Statement {
	var out []Statement
	for _, s := range p.Statements {
		if s.Risk != RiskNone {
			out = append(out, s)
		}
	}
	return out
}

func (p *Plan) add(table, sql string, risk Risk, column string) {
	p.Statements = append(p.Statements, Statement{Table: table, SQL: sql, Risk: risk, Column: column})
}

// Compare returns the statements that transform `from` into `to`, in this
// order: drop changed foreign keys, create new tables, alter kept tables,
// add foreign keys, drop removed tables.
func Compare(from, to *ddl.Schema) Plan {
	var p Plan
	common, added, removed := partition(from, to)
	for _, name := range common {
		f, t := from.Tables[name], to.Tables[name]
		for _, fk := range f.ForeignKeys {
			if !hasForeignKey(t, fk) {
				p.add(f.Name, alter(f.Name, "DROP FOREIGN KEY "+ddl.QuoteIdent(fk.Name)), RiskNone, "")
			}
		}
	}
	for _, name := range added {
		t := to.Tables[name]
		p.add(t.Name, t.CreateStatement(), RiskNone, "")
	}
	for _, name := range common {
		p.Statements = append(p.Statements, alterTable(from.Tables[name], to.Tables[name])...)
	}
	for _, name := range append(append([]string{}, common...), added...) {
		t := to.Tables[name]
		f := from.Tables[name] // nil for new tables
		for _, fk := range t.ForeignKeys {
			if f == nil || !hasForeignKey(f, fk) {
				p.add(t.Name, alter(t.Name, "ADD "+fk.Definition()), RiskNone, "")
			}
		}
	}
	for _, name := range dropOrder(from, removed) {
		t := from.Tables[name]
		p.add(t.Name, "DROP TABLE "+ddl.QuoteIdent(t.Name)+";", RiskDropTable, "")
	}
	return p
}

func partition(from, to *ddl.Schema) (common, added, removed []string) {
	for name := range to.Tables {
		if _, ok := from.Tables[name]; ok {
			common = append(common, name)
		} else {
			added = append(added, name)
		}
	}
	for name := range from.Tables {
		if _, ok := to.Tables[name]; !ok {
			removed = append(removed, name)
		}
	}
	sort.Strings(common)
	sort.Strings(added)
	sort.Strings(removed)
	return common, added, removed
}

func hasForeignKey(t *ddl.Table, fk ddl.ForeignKey) bool {
	for _, other := range t.ForeignKeys {
		if other.Signature() == fk.Signature() {
			return true
		}
	}
	return false
}

// dropOrder drops tables that reference other removed tables first.
func dropOrder(from *ddl.Schema, names []string) []string {
	remaining := append([]string{}, names...)
	var out []string
	for len(remaining) > 0 {
		next := -1
		for i, name := range remaining {
			if !referencedBy(from, name, remaining) {
				next = i
				break
			}
		}
		if next < 0 { // reference cycle: keep alphabetical order
			return append(out, remaining...)
		}
		out = append(out, remaining[next])
		remaining = append(remaining[:next:next], remaining[next+1:]...)
	}
	return out
}

func referencedBy(from *ddl.Schema, target string, tables []string) bool {
	for _, name := range tables {
		if name == target {
			continue
		}
		for _, fk := range from.Tables[name].ForeignKeys {
			if fk.RefTable == target {
				return true
			}
		}
	}
	return false
}

func alter(table string, clauses ...string) string {
	head := "ALTER TABLE " + ddl.QuoteIdent(table)
	if len(clauses) == 1 {
		return head + " " + clauses[0] + ";"
	}
	return head + "\n  " + strings.Join(clauses, ",\n  ") + ";"
}

func dropIndexClause(ix ddl.Index) string {
	if ix.Kind == "PRIMARY" {
		return "DROP PRIMARY KEY"
	}
	return "DROP KEY " + ddl.QuoteIdent(ix.Name)
}

// alterTable compares one table. Safe changes are combined in one ALTER
// TABLE; each risky change gets its own statement so it can be reviewed or
// skipped on its own.
func alterTable(f, t *ddl.Table) []Statement {
	var safe []string
	var risky []Statement
	addRisky := func(clause string, risk Risk, column string) {
		risky = append(risky, Statement{Table: t.Name, SQL: alter(t.Name, clause), Risk: risk, Column: column})
	}

	for _, ix := range f.Indexes {
		if n, ok := t.Index(ix.Name); !ok || n.Signature() != ix.Signature() {
			safe = append(safe, dropIndexClause(ix))
		}
	}
	for _, c := range f.Checks {
		if n, ok := t.Check(c.Name); !ok || n.Normalized() != c.Normalized() {
			safe = append(safe, "DROP CONSTRAINT "+ddl.QuoteIdent(c.Name))
		}
	}
	prev := ""
	for _, c := range t.Columns {
		old, ok := f.Column(c.Name)
		switch {
		case !ok:
			safe = append(safe, "ADD COLUMN "+ddl.QuoteIdent(c.Name)+" "+c.Definition()+position(prev))
		case old.Normalized() != c.Normalized():
			clause := "MODIFY COLUMN " + ddl.QuoteIdent(c.Name) + " " + c.Definition()
			if risk := modifyRisk(old, c); risk != RiskNone {
				addRisky(clause, risk, c.Name)
			} else {
				safe = append(safe, clause)
			}
		}
		prev = c.Name
	}
	for _, c := range f.Columns {
		if _, ok := t.Column(c.Name); !ok {
			addRisky("DROP COLUMN "+ddl.QuoteIdent(c.Name), RiskDropColumn, c.Name)
		}
	}
	for _, ix := range t.Indexes {
		if old, ok := f.Index(ix.Name); !ok || old.Signature() != ix.Signature() {
			safe = append(safe, "ADD "+ix.Definition())
		}
	}
	for _, c := range t.Checks {
		if old, ok := f.Check(c.Name); !ok || old.Normalized() != c.Normalized() {
			safe = append(safe, "ADD "+c.Definition())
		}
	}
	if v, ok := t.Options["comment"]; ok && v != f.Options["comment"] {
		safe = append(safe, "COMMENT="+ddl.QuoteString(v))
	}
	if v := t.Options["engine"]; v != "" && !strings.EqualFold(v, f.Options["engine"]) {
		addRisky("ENGINE="+v, RiskEngine, "")
	}
	if clause := charsetClause(f, t); clause != "" {
		addRisky(clause, RiskConvertCharset, "")
	}

	var out []Statement
	if len(safe) > 0 {
		out = append(out, Statement{Table: t.Name, SQL: alter(t.Name, safe...)})
	}
	return append(out, risky...)
}

func position(prev string) string {
	if prev == "" {
		return " FIRST"
	}
	return " AFTER " + ddl.QuoteIdent(prev)
}

func charsetClause(f, t *ddl.Table) string {
	charset, collate := t.Options["charset"], t.Options["collate"]
	changed := (charset != "" && charset != f.Options["charset"]) ||
		(collate != "" && collate != f.Options["collate"])
	if !changed {
		return ""
	}
	if charset == "" {
		charset = strings.SplitN(collate, "_", 2)[0]
	}
	clause := "CONVERT TO CHARACTER SET " + charset
	if collate != "" {
		clause += " COLLATE " + collate
	}
	return clause
}

// modifyRisk: narrowing or changing a type can lose data; adding NOT NULL
// fails on existing NULLs.
func modifyRisk(old, c ddl.Column) Risk {
	if a, b := old.TypeSignature(), c.TypeSignature(); a != b && !isWidening(a, b) {
		return RiskTypeChange
	}
	if c.NotNull() && !old.NotNull() {
		return RiskNotNull
	}
	return RiskNone
}

var sigRe = regexp.MustCompile(`^([a-z]+)(?:\((\d+)(?:,\s*(\d+))?\))?(.*)$`)

var intRank = map[string]int{"tinyint": 1, "smallint": 2, "mediumint": 3, "int": 4, "integer": 4, "bigint": 5}
var textRank = map[string]int{"tinytext": 1, "text": 2, "mediumtext": 3, "longtext": 4}
var blobRank = map[string]int{"tinyblob": 1, "blob": 2, "mediumblob": 3, "longblob": 4}
var lengthTypes = map[string]bool{"varchar": true, "char": true, "varbinary": true, "binary": true}

// isWidening reports type changes that keep every existing value:
// longer strings, bigger integers/text/blob types, wider decimals.
func isWidening(from, to string) bool {
	a, b := sigRe.FindStringSubmatch(from), sigRe.FindStringSubmatch(to)
	if a == nil || b == nil || a[4] != b[4] {
		return false
	}
	n := func(s string) int {
		v, _ := strconv.Atoi(s)
		return v
	}
	switch {
	case a[1] == b[1] && lengthTypes[a[1]]:
		return n(b[2]) >= n(a[2])
	case intRank[a[1]] > 0 && intRank[b[1]] > 0:
		return intRank[b[1]] >= intRank[a[1]]
	case textRank[a[1]] > 0 && textRank[b[1]] > 0:
		return textRank[b[1]] >= textRank[a[1]]
	case blobRank[a[1]] > 0 && blobRank[b[1]] > 0:
		return blobRank[b[1]] >= blobRank[a[1]]
	case a[1] == "decimal" && b[1] == "decimal":
		return n(b[3]) >= n(a[3]) && n(b[2])-n(b[3]) >= n(a[2])-n(a[3])
	}
	return false
}
