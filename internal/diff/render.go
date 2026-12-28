package diff

import (
	"fmt"
	"strings"
)

// Lang selects the language of comments in the generated script.
type Lang string

// Supported languages.
const (
	Vietnamese Lang = "vi"
	English    Lang = "en"
)

// Options controls rendering.
type Options struct {
	Lang Lang

	// Safe comments out risky statements instead of emitting them.
	Safe bool

	// From and To label the compared schemas in the script header.
	From, To string
}

func (o Options) pick(vi, en string) string {
	if o.Lang == English {
		return en
	}
	return vi
}

// Describe explains why a statement is risky.
func Describe(s Statement, lang Lang) string {
	o := Options{Lang: lang}
	target := "`" + s.Table + "`"
	if s.Column != "" {
		target = "`" + s.Table + "`.`" + s.Column + "`"
	}
	switch s.Risk {
	case RiskDropTable:
		return fmt.Sprintf(o.pick("xoá bảng %s (mất toàn bộ dữ liệu)", "drops table %s (all rows are lost)"), target)
	case RiskDropColumn:
		return fmt.Sprintf(o.pick("xoá cột %s (mất dữ liệu của cột)", "drops column %s (its data is lost)"), target)
	case RiskTypeChange:
		return fmt.Sprintf(o.pick("đổi kiểu cột %s (có thể cắt bớt hoặc làm sai dữ liệu)", "changes the type of %s (values may be truncated or converted)"), target)
	case RiskNotNull:
		return fmt.Sprintf(o.pick("chuyển %s sang NOT NULL (lỗi nếu đang có giá trị NULL)", "makes %s NOT NULL (fails if NULL values exist)"), target)
	case RiskConvertCharset:
		return fmt.Sprintf(o.pick("đổi bảng mã của %s (ghi lại toàn bộ bảng, ký tự không biểu diễn được sẽ mất)", "converts the character set of %s (rewrites the table; unrepresentable characters are lost)"), target)
	case RiskEngine:
		return fmt.Sprintf(o.pick("đổi storage engine của %s (ghi lại toàn bộ bảng)", "changes the storage engine of %s (rewrites the table)"), target)
	}
	return ""
}

// Render prints the plan as a SQL script with explanatory comments.
func Render(p Plan, o Options) string {
	var b strings.Builder
	b.WriteString("-- mariadb-schema-diff-vi\n")
	fmt.Fprintf(&b, "-- %s: %s\n", o.pick("Nguồn", "From"), o.From)
	fmt.Fprintf(&b, "-- %s: %s\n", o.pick("Đích", "To"), o.To)
	if len(p.Statements) == 0 {
		b.WriteString("-- " + o.pick("Không có khác biệt.", "No differences.") + "\n")
		return b.String()
	}
	risky := len(p.Destructive())
	fmt.Fprintf(&b, "-- "+o.pick("%d câu lệnh, %d có rủi ro mất dữ liệu.", "%d statements, %d risky.")+"\n",
		len(p.Statements), risky)
	if o.Safe && risky > 0 {
		b.WriteString("-- " + o.pick("--safe: các câu lệnh rủi ro được để dưới dạng chú thích.",
			"--safe: risky statements are commented out.") + "\n")
	}
	for _, s := range p.Statements {
		b.WriteString("\n")
		if s.Risk == RiskNone {
			b.WriteString(s.SQL + "\n")
			continue
		}
		label := o.pick("CẢNH BÁO", "WARNING")
		if o.Safe {
			label = o.pick("BỎ QUA (--safe)", "SKIPPED (--safe)")
		}
		fmt.Fprintf(&b, "-- %s: %s\n", label, Describe(s, o.Lang))
		for _, line := range strings.Split(s.SQL, "\n") {
			if o.Safe {
				line = "-- " + line
			}
			b.WriteString(line + "\n")
		}
	}
	return b.String()
}
