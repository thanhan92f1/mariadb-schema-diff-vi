// Package live reads a schema from a running MariaDB server.
package live

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"

	"github.com/go-sql-driver/mysql"

	"github.com/thanhan92f1/mariadb-schema-diff-vi/internal/ddl"
)

// IsURL reports whether spec is a connection URL rather than a file.
func IsURL(spec string) bool {
	return strings.HasPrefix(spec, "mariadb://") || strings.HasPrefix(spec, "mysql://")
}

// DSN converts mariadb://user[:password]@host[:port]/database[?tls=...] into
// a Go MySQL driver DSN. Without a password in the URL, MARIADB_PASSWORD is used.
func DSN(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if u.Scheme != "mariadb" && u.Scheme != "mysql" {
		return "", fmt.Errorf("unsupported scheme %q", u.Scheme)
	}
	cfg := mysql.NewConfig()
	cfg.User = u.User.Username()
	if password, ok := u.User.Password(); ok {
		cfg.Passwd = password
	} else {
		cfg.Passwd = os.Getenv("MARIADB_PASSWORD")
	}
	port := u.Port()
	if port == "" {
		port = "3306"
	}
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(u.Hostname(), port)
	cfg.DBName = strings.TrimPrefix(u.Path, "/")
	if cfg.DBName == "" {
		return "", errors.New("the URL must name a database: mariadb://user@host:3306/database")
	}
	if tls := u.Query().Get("tls"); tls != "" {
		cfg.TLSConfig = tls
	}
	return cfg.FormatDSN(), nil
}

// Load reads every base table of the connection's database with
// information_schema.TABLES and SHOW CREATE TABLE.
func Load(ctx context.Context, dsn string) (*ddl.Schema, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	names, err := tableNames(ctx, db)
	if err != nil {
		return nil, err
	}
	var script strings.Builder
	for _, name := range names {
		var table, create string
		if err := db.QueryRowContext(ctx, "SHOW CREATE TABLE "+ddl.QuoteIdent(name)).Scan(&table, &create); err != nil {
			return nil, fmt.Errorf("SHOW CREATE TABLE %s: %w", name, err)
		}
		script.WriteString(create)
		script.WriteString(";\n")
	}
	return ddl.Parse(script.String())
}

func tableNames(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT TABLE_NAME FROM information_schema.TABLES
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_TYPE = 'BASE TABLE' ORDER BY TABLE_NAME`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}
