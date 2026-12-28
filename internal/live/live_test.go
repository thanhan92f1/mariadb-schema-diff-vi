package live

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/thanhan92f1/mariadb-schema-diff-vi/internal/ddl"
	"github.com/thanhan92f1/mariadb-schema-diff-vi/internal/diff"
)

func TestDSN(t *testing.T) {
	t.Setenv("MARIADB_PASSWORD", "from-env")
	got, err := DSN("mariadb://app@db.example.test/shop?tls=true")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := mysql.ParseDSN(got)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.User != "app" || cfg.Passwd != "from-env" || cfg.Addr != "db.example.test:3306" ||
		cfg.DBName != "shop" || cfg.TLSConfig != "true" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if _, err := DSN("mariadb://app@db.example.test"); err == nil {
		t.Fatal("expected an error without database")
	}
	if !IsURL("mysql://x@y/z") || IsURL("schema.sql") {
		t.Fatal("IsURL")
	}
}

// TestRoundTrip needs a server: MARIADB_TEST_DSN=root:pw@tcp(127.0.0.1:3306)/
func TestRoundTrip(t *testing.T) {
	base := os.Getenv("MARIADB_TEST_DSN")
	if base == "" {
		t.Skip("MARIADB_TEST_DSN not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	dsn := createDatabase(ctx, t, base)
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	v1 := readFile(t, "../../testdata/v1.sql")
	for _, st := range ddl.SplitStatements(v1) {
		mustExec(ctx, t, db, st.Text)
	}
	live1, err := Load(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	file1 := mustParse(t, v1)
	if p := diff.Compare(live1, file1); len(p.Statements) != 0 {
		t.Fatalf("file and SHOW CREATE TABLE should be equal, got:\n%s", diff.Render(p, diff.Options{}))
	}

	target := mustParse(t, readFile(t, "../../testdata/v2.sql"))
	plan := diff.Compare(live1, target)
	t.Logf("migration:\n%s", diff.Render(plan, diff.Options{Lang: diff.English}))
	for _, s := range plan.Statements {
		mustExec(ctx, t, db, s.SQL)
	}
	live2, err := Load(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if p := diff.Compare(live2, target); len(p.Statements) != 0 {
		t.Fatalf("schema differs after applying the migration:\n%s", diff.Render(p, diff.Options{}))
	}
}

func createDatabase(ctx context.Context, t *testing.T, base string) string {
	t.Helper()
	cfg, err := mysql.ParseDSN(base)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	name := fmt.Sprintf("diff_it_%d", time.Now().UnixNano())
	mustExec(ctx, t, admin, "CREATE DATABASE "+name)
	t.Cleanup(func() {
		cleanup, err := sql.Open("mysql", cfg.FormatDSN())
		if err == nil {
			_, _ = cleanup.Exec("DROP DATABASE " + name)
			_ = cleanup.Close()
		}
	})
	cfg.DBName = name
	return cfg.FormatDSN()
}

func mustExec(ctx context.Context, t *testing.T, db *sql.DB, query string) {
	t.Helper()
	if _, err := db.ExecContext(ctx, query); err != nil {
		t.Fatalf("%v\n%s", err, query)
	}
}

func mustParse(t *testing.T, src string) *ddl.Schema {
	t.Helper()
	s, err := ddl.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}
