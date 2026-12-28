// Command mariadb-schema-diff-vi compares two MariaDB schemas (DDL files or
// live databases) and prints the ALTER statements that turn the first into
// the second.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/thanhan92f1/mariadb-schema-diff-vi/internal/ddl"
	"github.com/thanhan92f1/mariadb-schema-diff-vi/internal/diff"
	"github.com/thanhan92f1/mariadb-schema-diff-vi/internal/live"
)

var version = "dev"

const usage = `Usage: mariadb-schema-diff-vi [flags] FROM TO

FROM and TO are DDL files (CREATE TABLE ...), "-" for standard input, or
connection URLs: mariadb://user@host:3306/database?tls=true
(password from the URL or the MARIADB_PASSWORD environment variable).

Flags:
`

type config struct {
	safe              bool
	failOnDestructive bool
	lang              string
	output            string
	timeout           time.Duration
	showVersion       bool
}

func parseArgs(args []string, stderr io.Writer) (config, []string, error) {
	var cfg config
	fs := flag.NewFlagSet("mariadb-schema-diff-vi", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.BoolVar(&cfg.safe, "safe", false, "comment out risky statements (drop table/column, narrowing types, NOT NULL, charset, engine)")
	fs.BoolVar(&cfg.failOnDestructive, "fail-on-destructive", false, "exit with status 1 when risky statements exist")
	fs.StringVar(&cfg.lang, "lang", "vi", "language of comments: vi or en")
	fs.StringVar(&cfg.output, "o", "", "write the script to this file instead of standard output")
	fs.DurationVar(&cfg.timeout, "timeout", 30*time.Second, "timeout for live connections")
	fs.BoolVar(&cfg.showVersion, "version", false, "print the version")
	fs.Usage = func() {
		fmt.Fprint(stderr, usage)
		fs.PrintDefaults()
	}
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return cfg, nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			break
		}
		positional = append(positional, args[0])
		args = args[1:]
	}
	if cfg.lang != "vi" && cfg.lang != "en" {
		return cfg, nil, fmt.Errorf("-lang must be vi or en, got %q", cfg.lang)
	}
	if !cfg.showVersion && len(positional) != 2 {
		fs.Usage()
		return cfg, nil, errors.New("expected FROM and TO")
	}
	return cfg, positional, nil
}

func loadSchema(ctx context.Context, spec string, stdin io.Reader) (*ddl.Schema, error) {
	if live.IsURL(spec) {
		dsn, err := live.DSN(spec)
		if err != nil {
			return nil, err
		}
		return live.Load(ctx, dsn)
	}
	var data []byte
	var err error
	if spec == "-" {
		data, err = io.ReadAll(stdin)
	} else {
		data, err = os.ReadFile(spec)
	}
	if err != nil {
		return nil, err
	}
	return ddl.Parse(string(data))
}

// label hides credentials of connection URLs in the script header.
func label(spec string) string {
	if !live.IsURL(spec) {
		return spec
	}
	dsn, err := live.DSN(spec)
	if err != nil {
		return "(url)"
	}
	return "live database (" + redact(dsn) + ")"
}

func redact(dsn string) string {
	for i := 0; i < len(dsn); i++ {
		if dsn[i] == '@' {
			for j := 0; j < i; j++ {
				if dsn[j] == ':' {
					return dsn[:j] + ":***" + dsn[i:]
				}
			}
			return dsn
		}
	}
	return dsn
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	cfg, specs, err := parseArgs(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 2
	}
	if cfg.showVersion {
		fmt.Fprintln(stdout, "mariadb-schema-diff-vi", version)
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.timeout)
	defer cancel()
	var schemas [2]*ddl.Schema
	for i, spec := range specs {
		s, err := loadSchema(ctx, spec, stdin)
		if err != nil {
			fmt.Fprintf(stderr, "error: %s: %v\n", label(spec), err)
			return 2
		}
		for _, w := range s.Warnings {
			fmt.Fprintf(stderr, "warning: %s: %s\n", label(spec), w)
		}
		schemas[i] = s
	}
	plan := diff.Compare(schemas[0], schemas[1])
	script := diff.Render(plan, diff.Options{
		Lang: diff.Lang(cfg.lang),
		Safe: cfg.safe,
		From: label(specs[0]),
		To:   label(specs[1]),
	})
	out := stdout
	if cfg.output != "" {
		f, err := os.Create(cfg.output)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 2
		}
		defer f.Close()
		out = f
	}
	if _, err := io.WriteString(out, script); err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 2
	}
	if cfg.failOnDestructive && len(plan.Destructive()) > 0 {
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
