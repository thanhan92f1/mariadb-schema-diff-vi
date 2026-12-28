package diff

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/thanhan92f1/mariadb-schema-diff-vi/internal/ddl"
)

func load(t *testing.T, path string) *ddl.Schema {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ddl.Parse(string(b))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCompareV1V2(t *testing.T) {
	plan := Compare(load(t, "../../testdata/v1.sql"), load(t, "../../testdata/v2.sql"))
	type row struct {
		SQL  string
		Risk Risk
	}
	var got []row
	for _, s := range plan.Statements {
		got = append(got, row{s.SQL, s.Risk})
	}
	want := []row{
		{"ALTER TABLE `orders` DROP FOREIGN KEY `fk_orders_customer`;", RiskNone},
		{"CREATE TABLE `order_items` (\n" +
			"  `order_id` bigint(20) unsigned NOT NULL,\n" +
			"  `sku` varchar(32) NOT NULL,\n" +
			"  `qty` int(10) unsigned NOT NULL DEFAULT 1,\n" +
			"  PRIMARY KEY (`order_id`, `sku`)\n" +
			") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;", RiskNone},
		{"ALTER TABLE `customers`\n" +
			"  DROP KEY `idx_phone`,\n" +
			"  ADD COLUMN `province` varchar(50) DEFAULT NULL AFTER `full_name`,\n" +
			"  MODIFY COLUMN `phone` varchar(30) DEFAULT NULL,\n" +
			"  ADD KEY `idx_province` (`province`),\n" +
			"  COMMENT='Khách hàng';", RiskNone},
		{"ALTER TABLE `customers` MODIFY COLUMN `email` varchar(80) NOT NULL;", RiskTypeChange},
		{"ALTER TABLE `customers` DROP COLUMN `note`;", RiskDropColumn},
		{"ALTER TABLE `orders`\n" +
			"  MODIFY COLUMN `status` varchar(30) NOT NULL DEFAULT 'new',\n" +
			"  MODIFY COLUMN `total` decimal(14, 2) NOT NULL DEFAULT 0.00,\n" +
			"  ADD COLUMN `created_at` datetime NOT NULL DEFAULT current_timestamp() AFTER `total`,\n" +
			"  ADD KEY `idx_status_created` (`status`, `created_at`),\n" +
			"  ADD CONSTRAINT `chk_total` CHECK (`total` >= 0);", RiskNone},
		{"ALTER TABLE `orders` ADD CONSTRAINT `fk_orders_customer` FOREIGN KEY (`customer_id`) REFERENCES `customers` (`id`) ON DELETE CASCADE;", RiskNone},
		{"ALTER TABLE `order_items` ADD CONSTRAINT `fk_items_order` FOREIGN KEY (`order_id`) REFERENCES `orders` (`id`) ON DELETE CASCADE;", RiskNone},
		{"DROP TABLE `legacy_log`;", RiskDropTable},
	}
	if !reflect.DeepEqual(got, want) {
		for i := range got {
			t.Logf("got %d [%s]:\n%s", i, got[i].Risk, got[i].SQL)
		}
		t.Fatal("plan differs")
	}
	if n := len(plan.Destructive()); n != 3 {
		t.Fatalf("destructive: %d", n)
	}
}

func TestIdenticalSchemas(t *testing.T) {
	v2 := load(t, "../../testdata/v2.sql")
	if p := Compare(v2, load(t, "../../testdata/v2.sql")); len(p.Statements) != 0 {
		t.Fatalf("%+v", p.Statements)
	}
	out := Render(Plan{}, Options{Lang: English, From: "a.sql", To: "b.sql"})
	if !strings.Contains(out, "-- No differences.") {
		t.Fatal(out)
	}
}

func TestRenderSafeMode(t *testing.T) {
	plan := Compare(load(t, "../../testdata/v1.sql"), load(t, "../../testdata/v2.sql"))
	out := Render(plan, Options{Lang: Vietnamese, Safe: true, From: "v1.sql", To: "v2.sql"})
	for _, want := range []string{
		"-- 9 câu lệnh, 3 có rủi ro mất dữ liệu.",
		"-- BỎ QUA (--safe): xoá cột `customers`.`note` (mất dữ liệu của cột)\n-- ALTER TABLE `customers` DROP COLUMN `note`;",
		"-- BỎ QUA (--safe): xoá bảng `legacy_log` (mất toàn bộ dữ liệu)\n-- DROP TABLE `legacy_log`;",
		"\nALTER TABLE `orders` DROP FOREIGN KEY `fk_orders_customer`;\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	en := Render(plan, Options{Lang: English})
	if !strings.Contains(en, "-- WARNING: changes the type of `customers`.`email`") {
		t.Error(en)
	}
}

func TestWidening(t *testing.T) {
	cases := []struct {
		from, to string
		want     bool
	}{
		{"varchar(20)", "varchar(30)", true},
		{"varchar(30)", "varchar(20)", false},
		{"int unsigned", "bigint unsigned", true},
		{"int unsigned", "int", false},
		{"decimal(12,2)", "decimal(14,2)", true},
		{"decimal(12,2)", "decimal(12,4)", false},
		{"text", "mediumtext", true},
		{"varchar(20) character set utf8mb4", "varchar(40) character set latin1", false},
		{"varchar(20)", "text", false},
	}
	for _, c := range cases {
		if got := isWidening(c.from, c.to); got != c.want {
			t.Errorf("%s -> %s: got %v", c.from, c.to, got)
		}
	}
}

func TestDropOrderFollowsForeignKeys(t *testing.T) {
	from, err := ddl.Parse("CREATE TABLE a (id INT PRIMARY KEY);" +
		"CREATE TABLE b (id INT PRIMARY KEY, a_id INT, CONSTRAINT fk FOREIGN KEY (a_id) REFERENCES a (id));")
	if err != nil {
		t.Fatal(err)
	}
	to, _ := ddl.Parse("")
	var got []string
	for _, s := range Compare(from, to).Statements {
		got = append(got, s.SQL)
	}
	if !reflect.DeepEqual(got, []string{"DROP TABLE `b`;", "DROP TABLE `a`;"}) {
		t.Fatal(got)
	}
}
