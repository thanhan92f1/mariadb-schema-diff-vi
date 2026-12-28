package ddl

import (
	"reflect"
	"strings"
	"testing"
)

const dump = "-- MariaDB dump\n" +
	"/*!40101 SET NAMES utf8mb4 */;\n" +
	"DROP TABLE IF EXISTS `don_hang`;\n" +
	"CREATE TABLE IF NOT EXISTS `shop`.`don_hang` (\n" +
	"  id INT AUTO_INCREMENT PRIMARY KEY,\n" +
	"  `ma_kh` int(11) NOT NULL,\n" +
	"  ghi_chu VARCHAR(200) CHARSET utf8mb4 NULL DEFAULT NULL COMMENT 'Ghi chú; có dấu chấm phẩy',\n" +
	"  so_tien DECIMAL(14,2) NOT NULL DEFAULT '0',\n" +
	"  tao_luc DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,\n" +
	"  email varchar(190) UNIQUE,\n" +
	"  KEY (`ma_kh`, tao_luc DESC),\n" +
	"  INDEX idx_ghi_chu USING BTREE (ghi_chu(20)) COMMENT 'tiền tố',\n" +
	"  FULLTEXT KEY ft_ghi_chu (ghi_chu),\n" +
	"  FOREIGN KEY (ma_kh) REFERENCES khach_hang (id) ON DELETE SET NULL ON UPDATE RESTRICT,\n" +
	"  CHECK (so_tien >= 0)\n" +
	") ENGINE=InnoDB DEFAULT CHARACTER SET = utf8mb4 COLLATE utf8mb4_uca1400_ai_ci COMMENT='Đơn hàng' AUTO_INCREMENT=42;\n" +
	"ALTER TABLE don_hang ADD COLUMN x INT;\n" +
	"LOCK TABLES `don_hang` WRITE;\n"

func parseDump(t *testing.T) *Table {
	t.Helper()
	s, err := Parse(dump)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Tables) != 1 {
		t.Fatalf("tables: %v", s.Tables)
	}
	if len(s.Warnings) != 1 || !strings.HasPrefix(s.Warnings[0], "ignored: ALTER TABLE") {
		t.Fatalf("warnings: %q", s.Warnings)
	}
	table, ok := s.Table("DON_HANG")
	if !ok {
		t.Fatal("table not found by case-insensitive name")
	}
	return table
}

func TestParseColumns(t *testing.T) {
	table := parseDump(t)
	if table.Name != "don_hang" {
		t.Fatalf("name %q", table.Name)
	}
	want := map[string]string{
		"id":      "int auto_increment",
		"ma_kh":   "int not null",
		"ghi_chu": "varchar(200) character set utf8mb4 comment 'Ghi chú; có dấu chấm phẩy'",
		"so_tien": "decimal(14,2) not null default 0",
		"tao_luc": "datetime not null default current_timestamp()",
		"email":   "varchar(190)",
	}
	if len(table.Columns) != len(want) {
		t.Fatalf("columns: %+v", table.Columns)
	}
	for _, c := range table.Columns {
		if got := c.Normalized(); got != want[c.Name] {
			t.Errorf("%s: got %q, want %q", c.Name, got, want[c.Name])
		}
	}
	ghiChu, _ := table.Column("GHI_CHU")
	if ghiChu.TypeSignature() != "varchar(200) character set utf8mb4" {
		t.Errorf("type signature %q", ghiChu.TypeSignature())
	}
	if ghiChu.Definition() != "VARCHAR(200) CHARSET utf8mb4 NULL DEFAULT NULL COMMENT 'Ghi chú; có dấu chấm phẩy'" {
		t.Errorf("definition %q", ghiChu.Definition())
	}
}

func TestParseIndexesAndConstraints(t *testing.T) {
	table := parseDump(t)
	var got []string
	for _, ix := range table.Indexes {
		got = append(got, ix.Name+" "+ix.Signature())
	}
	want := []string{
		"PRIMARY PRIMARY(id)",
		"email UNIQUE(email)",
		"ma_kh KEY(ma_kh,tao_luc desc)",
		"idx_ghi_chu KEY(ghi_chu(20))comment 'tiền tố'",
		"ft_ghi_chu FULLTEXT(ghi_chu)",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("indexes:\n got %q\nwant %q", got, want)
	}
	fk := table.ForeignKeys[0]
	if fk.Name != "don_hang_ibfk_1" || fk.Signature() != "(ma_kh)->khach_hang(id)on delete set null" {
		t.Fatalf("foreign key %+v / %s", fk, fk.Signature())
	}
	if fk.Definition() != "FOREIGN KEY (`ma_kh`) REFERENCES `khach_hang` (`id`) ON DELETE SET NULL" {
		t.Fatalf("fk definition %q", fk.Definition())
	}
	if c := table.Checks[0]; c.Name != "CONSTRAINT_1" || c.Definition() != "CONSTRAINT `CONSTRAINT_1` CHECK (so_tien >= 0)" {
		t.Fatalf("check %+v %q", c, c.Definition())
	}
	opts := map[string]string{"engine": "InnoDB", "charset": "utf8mb4", "collate": "utf8mb4_uca1400_ai_ci", "comment": "Đơn hàng"}
	if !reflect.DeepEqual(table.Options, opts) {
		t.Fatalf("options %v", table.Options)
	}
}

func TestIndexDefinitions(t *testing.T) {
	table := parseDump(t)
	want := []string{
		"PRIMARY KEY (`id`)",
		"UNIQUE KEY `email` (`email`)",
		"KEY `ma_kh` (`ma_kh`, `tao_luc` DESC)",
		"KEY `idx_ghi_chu` (`ghi_chu`(20)) COMMENT 'tiền tố'",
		"FULLTEXT KEY `ft_ghi_chu` (`ghi_chu`)",
	}
	for i, ix := range table.Indexes {
		if ix.Definition() != want[i] {
			t.Errorf("index %d: got %q, want %q", i, ix.Definition(), want[i])
		}
	}
}

func TestSplitStatements(t *testing.T) {
	got := SplitStatements("SELECT ';' ; /* x; */ -- y;\n SELECT `a;b`;;")
	if len(got) != 2 || got[0].Text != "SELECT ';'" || got[1].Text != "SELECT `a;b`" {
		t.Fatalf("%+v", got)
	}
}

func TestParseErrors(t *testing.T) {
	for _, src := range []string{
		"CREATE TABLE t (id INT",
		"CREATE TABLE t LIKE u",
		"CREATE TABLE t (id INT, FOREIGN KEY (id))",
	} {
		if _, err := Parse(src); err == nil {
			t.Errorf("expected an error for %q", src)
		}
	}
}
