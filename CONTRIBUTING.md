# Contributing

Thanks for your interest in contributing.

## Before you start

- For bug fixes, open a pull request directly, or an issue first if the fix is not obvious.
- For new features or design changes, open an issue to discuss them first.
  [docs/design-decisions.md](docs/design-decisions.md) explains why the current design is the way it is.

## Development

Requirements: Go (version in `go.mod`), Docker with Compose, Python 3.9+, `dig`.

```bash
make test             # unit tests
make lint             # golangci-lint (pinned version, no install needed)
make generate         # regenerate internal/api/gen.go after editing api/openapi.yaml

make playground-up    # PostgreSQL, API, XFRer and BIND9 in Docker
make playground-test  # E2E test through to name resolution with dig
make playground-down
```

## Pull requests

- Keep `make test`, `make lint` and `make playground-test` passing. CI runs all three.
- `api/openapi.yaml` is the source of truth for the API. Change it first, then run `make generate`
  and commit the generated code.
- Schema changes go into a new migration under `migrations/postgres/` with both `up` and `down`.
- Update `docs/` when behavior or a design decision changes.
- Keep comments short, and write the reason itself rather than a reference to another place.

## License

By contributing, you agree that your contributions are licensed under the [MIT License](LICENSE).
