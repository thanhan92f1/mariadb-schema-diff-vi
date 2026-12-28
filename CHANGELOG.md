# Changelog

All notable changes to this project are documented in this file.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
and the project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.0] - 2026-12-29

### Added

- DDL reader for `CREATE TABLE` (mysqldump files, `SHOW CREATE TABLE` output,
  hand-written DDL) with normalisation of cosmetic differences.
- Live schema loading via `information_schema.TABLES` + `SHOW CREATE TABLE`
  from `mariadb://` URLs (password from URL or `MARIADB_PASSWORD`, TLS option).
- Ordered migration: foreign key drops, new tables, combined safe `ALTER
  TABLE`, separate risky statements, foreign key additions, table drops in
  dependency order.
- Risk detection (drop table/column, narrowing type change, NOT NULL, charset
  conversion, engine change), `-safe`, `-fail-on-destructive`.
- Vietnamese and English comments.
- Release binaries for Linux, macOS and Windows (amd64, arm64) with SHA256SUMS.

[Unreleased]: https://github.com/thanhan92f1/mariadb-schema-diff-vi/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/thanhan92f1/mariadb-schema-diff-vi/releases/tag/v0.1.0
