package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCLI(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestFilesToScript(t *testing.T) {
	code, out, _ := runCLI(t, "", "../../testdata/v1.sql", "../../testdata/v2.sql", "-lang", "en")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{
		"-- From: ../../testdata/v1.sql",
		"-- 9 statements, 3 risky.",
		"-- WARNING: drops table `legacy_log` (all rows are lost)\nDROP TABLE `legacy_log`;",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestSafeAndFailOnDestructive(t *testing.T) {
	code, out, _ := runCLI(t, "", "-safe", "-fail-on-destructive", "../../testdata/v1.sql", "../../testdata/v2.sql")
	if code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(out, "-- DROP TABLE `legacy_log`;") {
		t.Fatal(out)
	}
}

func TestStdinAndNoDifferences(t *testing.T) {
	src := "CREATE TABLE t (id INT NOT NULL, PRIMARY KEY (id));"
	path := filepath.Join(t.TempDir(), "same.sql")
	if err := os.WriteFile(path, []byte("create table T (\n  `id` int(11) not null,\n  primary key (`id`)\n)"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, _ := runCLI(t, src, "-", "-fail-on-destructive", path)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(out, "-- Không có khác biệt.") {
		t.Fatal(out)
	}
}

func TestErrors(t *testing.T) {
	if code, _, _ := runCLI(t, "", "only-one.sql"); code != 2 {
		t.Fatalf("missing argument: exit %d", code)
	}
	if code, _, stderr := runCLI(t, "", "khong-co.sql", "../../testdata/v2.sql"); code != 2 || !strings.Contains(stderr, "khong-co.sql") {
		t.Fatalf("missing file: exit %d %s", code, stderr)
	}
	if code, _, _ := runCLI(t, "", "-lang", "fr", "a", "b"); code != 2 {
		t.Fatalf("bad lang: exit %d", code)
	}
}

func TestRedact(t *testing.T) {
	if got := redact("app:xyz@tcp(db:3306)/shop"); got != "app:***@tcp(db:3306)/shop" {
		t.Fatal(got)
	}
	if got := redact("app@tcp(db:3306)/shop"); got != "app@tcp(db:3306)/shop" {
		t.Fatal(got)
	}
}
