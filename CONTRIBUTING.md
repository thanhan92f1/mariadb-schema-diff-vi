# Contributing

Thanks for your interest in improving mariadb-schema-diff-vi!

* Open an issue first for larger changes.
* Every behaviour change needs a test; changes to normalisation should extend
  `testdata/` so the live round trip in CI covers them.
* Run `gofmt -l .`, `go vet ./...` and `go test ./...` (optionally with
  `MARIADB_TEST_DSN`) before opening a pull request.
* Keep Vietnamese and English texts in sync (`README*.md`, `internal/diff/render.go`).
* Update `CHANGELOG.md` under `[Unreleased]` for user-visible changes.
