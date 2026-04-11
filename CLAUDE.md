# CLAUDE.md — Package Scanner

## Project Overview

Go CLI tool that scans packages for vulnerabilities using the [OSV](https://osv.dev) API. Supports single-package queries and directory-based scanning. Results can be stored in PostgreSQL and displayed via a Bubbletea TUI or console reporter.

**Module:** `github.com/squarehole/package-scanner`
**Go version:** 1.24.1

## Architecture

```
main.go                     # Entry point — TUI or CLI mode
pkg/
  cli/config.go             # CLI flags + env var config
  db/postgres.go            # PostgreSQL integration
  logging/logger.go         # slog-based structured logging (lumberjack rotation)
  models/vulnerability.go   # Domain types
  osv/client.go             # OSV API HTTP client
  reporting/console.go      # Console output formatter
  scanner/
    controller.go           # Orchestrates scan flow
    scanner.go              # Core scanning logic
  tui/tui.go                # Bubbletea TUI (single-package or directory mode)
test/extraction/main.go     # Manual extraction test harness
```

## Common Commands

```bash
make build        # Build binary to ./bin/
make test         # Run tests with race detector
make lint         # Run golangci-lint
make lint-fix     # Run golangci-lint with auto-fix
make coverage     # Generate coverage report (cover.html)
make audit        # Audit deps with nancy
make outdated     # Check for outdated direct dependencies
make tools        # Install dev tools (reflex, gotest, golangci-lint, etc.)
```

## Configuration

Configuration is read from CLI flags, environment variables, and `.env` file (via `godotenv`).

Key env vars:
- `USE_DB` — enable PostgreSQL storage
- `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DB_SSLMODE`
- `LOG_FORMAT` — `json` or `text`
- `LOG_LEVEL` — `debug`, `info`, `warn`, `error`

## Coding Standards

- Follow idiomatic Go: `gofmt`, `go vet`, `golangci-lint`
- Functions should be small and single-responsibility
- Always handle errors explicitly; wrap with `fmt.Errorf("context: %w", err)`
- Use `context.Context` for cancellation/timeouts in concurrent code
- Table-driven tests in `*_test.go` files colocated with source
- Interface names end in `-er` (e.g., `Scanner`, `Reporter`)
- CamelCase for exported names, mixedCaps for unexported
- GoDoc comments on all public types and functions
- Keep CHANGELOG.md updated

## Key Dependencies

| Package | Purpose |
|---|---|
| `charmbracelet/bubbletea` | TUI framework |
| `charmbracelet/bubbles` | TUI components |
| `charmbracelet/lipgloss` | TUI styling |
| `lib/pq` | PostgreSQL driver |
| `joho/godotenv` | .env file loading |
| `lumberjack.v2` | Log file rotation |
