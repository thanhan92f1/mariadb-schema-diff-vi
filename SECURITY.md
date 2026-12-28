# Security policy

## Supported versions

Only the latest released version receives fixes.

## Reporting a vulnerability

Please do **not** open a public issue for security problems. Report them
privately through GitHub's
[private vulnerability reporting](https://github.com/thanhan92f1/mariadb-schema-diff-vi/security/advisories/new)
("Security" tab, "Report a vulnerability"). You can expect an initial answer
within a week.

mariadb-schema-diff-vi only reads schemas and never executes the generated
statements. A migration that silently loses data without being flagged, a
leaked password in output or logs, or a crash on crafted DDL is considered a
security issue.
