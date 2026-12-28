> **English** | [Tiếng Việt](README.vi.md)

# mariadb-schema-diff-vi

[![CI](https://github.com/thanhan92f1/mariadb-schema-diff-vi/actions/workflows/ci.yml/badge.svg)](https://github.com/thanhan92f1/mariadb-schema-diff-vi/actions/workflows/ci.yml)

> An independent personal project. Not an official product of, and not endorsed by,
> the MariaDB Foundation or MariaDB plc. MariaDB is a trademark of MariaDB plc / MariaDB Foundation.

Compare two MariaDB schemas and get the **ordered `ALTER` statements** that turn
the first into the second. Each side can be a DDL file (`CREATE TABLE …` as
written by `SHOW CREATE TABLE`, `mariadb-dump --no-data` or by hand) or a **live
database** (tables listed from `information_schema.TABLES`, definitions read
with `SHOW CREATE TABLE`).

* Tables, columns (with `AFTER` positions), indexes (including prefix, `DESC`,
  `FULLTEXT`, `SPATIAL`, `VECTOR`), foreign keys, `CHECK` constraints, engine,
  character set/collation and table comment.
* Safe order: drop changed foreign keys → create new tables → alter existing
  tables (one combined `ALTER TABLE` for safe changes) → add foreign keys →
  drop removed tables (referencing tables first).
* Normalises cosmetic differences (`int(11)` vs `int`, `DEFAULT NULL`,
  `CHARSET` vs `CHARACTER SET`, `CURRENT_TIMESTAMP` vs `current_timestamp()`,
  `'0'` vs `0`, generated index and constraint names) so a hand-written file
  and `SHOW CREATE TABLE` compare equal.
* **Risky changes are flagged**: dropping tables or columns, narrowing or
  changing types (widening `varchar`, integer, `text`/`blob` and `decimal` is
  recognised as safe), adding `NOT NULL`, converting the character set,
  changing the engine. Each gets its own statement with a warning; `--safe`
  comments them out and `--fail-on-destructive` exits with status 1.
* Comments in Vietnamese (default) or English. Single static binary.

## Install

Download a binary for Linux, macOS or Windows from the
[releases page](https://github.com/thanhan92f1/mariadb-schema-diff-vi/releases)
(check `SHA256SUMS`), or with Go 1.23+:

```sh
go install github.com/thanhan92f1/mariadb-schema-diff-vi/cmd/mariadb-schema-diff-vi@v0.1.0
```

## Quick start

```console
$ mariadb-schema-diff-vi -lang en testdata/v1.sql testdata/v2.sql
-- mariadb-schema-diff-vi
-- From: testdata/v1.sql
-- To: testdata/v2.sql
-- 9 statements, 3 risky.

ALTER TABLE `orders` DROP FOREIGN KEY `fk_orders_customer`;

CREATE TABLE `order_items` ( … );

ALTER TABLE `customers`
  DROP KEY `idx_phone`,
  ADD COLUMN `province` varchar(50) DEFAULT NULL AFTER `full_name`,
  MODIFY COLUMN `phone` varchar(30) DEFAULT NULL,
  ADD KEY `idx_province` (`province`),
  COMMENT='Khách hàng';

-- WARNING: changes the type of `customers`.`email` (values may be truncated or converted)
ALTER TABLE `customers` MODIFY COLUMN `email` varchar(80) NOT NULL;
…
-- WARNING: drops table `legacy_log` (all rows are lost)
DROP TABLE `legacy_log`;
```

Compare a live database with the schema in your repository:

```sh
export MARIADB_PASSWORD='…'          # or put it in the URL
mariadb-schema-diff-vi -safe "mariadb://app@<your-db-host>:3306/shop?tls=true" schema.sql > migrate.sql
```

## Usage

```text
mariadb-schema-diff-vi [flags] FROM TO

FROM, TO   DDL file, "-" (stdin) or mariadb://user[:password]@host[:port]/database[?tls=true|skip-verify|preferred]

-safe                  comment out risky statements
-fail-on-destructive   exit 1 when risky statements exist (for CI)
-lang vi|en            language of comments (default vi)
-o FILE                write the script to FILE
-timeout 30s           timeout for live connections
-version               print the version
```

Exit codes: 0 success, 1 risky statements with `-fail-on-destructive`, 2 error.

### Limitations

* Column renames cannot be detected and appear as drop + add (flagged).
  Write `ALTER TABLE … RENAME COLUMN` yourself in that case.
* Column order of existing columns is not changed; partitions, `PERIOD`,
  triggers, views and routines are not compared.
* Only `CREATE TABLE` statements of a file are read; `ALTER TABLE` / `CREATE
  INDEX` in the file produce a warning. Run your migrations on a scratch
  database and compare live instead.
* Always review the script and test it on a copy before running it on
  production. For big tables consider an online schema change tool.

## Development

```sh
gofmt -l . && go vet ./... && go test ./...
# integration round trip against a server:
MARIADB_TEST_DSN='root:<password>@tcp(127.0.0.1:3306)/' go test ./internal/live -v
```

CI runs the round trip on MariaDB 10.11, 11.4 and 11.8: load `v1.sql`, check
that the file and `SHOW CREATE TABLE` compare equal, apply the generated
migration to `v2.sql`, read the database again and require no differences.

## License

[MIT](LICENSE)
