# Contributing to Numen

Thanks for your interest in contributing to Numen.

## Development

Numen is written in Go and has no build-time code generation. You need Go 1.22 or newer.

```text
go build ./cmd/numen
go test ./...
go vet ./...
make docker-build
```

The test suite is offline by default. PostgreSQL-backed shared persistence tests use a mock driver and do not require a running database.

## Branch and Commit Conventions

- Use feature branches named after the feature, for example `015-visual-im-entrance`.
- Keep commits small and focused.
- Use conventional commit subjects such as `feat:`, `fix:`, `docs:`, `test:`, and `chore:`.
- Include tests with behavior changes and update `README.md` when user-facing commands or contracts change.

## Before Submitting

1. Run `go test ./...` and `go vet ./...`.
2. Run `go build ./cmd/numen`.
3. Run `make docker-build` when Docker is available.
4. Make sure no local credentials or machine-specific paths are added.
5. Open a pull request and describe the change and any acceptance criteria.
