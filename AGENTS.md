---
description: Project-specific architecture, scraper parity, verification, and CI/release rules for NyaaSi-API-Go.
---

# NyaaSi-API-Go Agent Guidelines

## Architecture & Tech Stack
- **Go Version**: Target Go `1.27.4` consistently across `go.mod`, `Dockerfile`, and `.github/workflows/*.yml`.
- **Design**: Follow idiomatic OOP & SOLID with stdlib-first dependencies:
  - `pkg/scraper`: Use data-driven `Site` value objects (`NyaaSite`, `SukebeiSite`) and `CategoryTaxonomy` lookup tables—never `isSukebei` booleans or nested `switch` statements. Keep `Parser` (`HTMLParser`) and `HTTPDoer` decoupled via interfaces and functional options on `Client`.
  - `internal/httpapi`: Depend on consumer-side interfaces (`TorrentSearcher`, `TorrentFetcher`, `TorrentService`), map domain models to typed DTOs (`dto.go`), and share private handler helpers across routes.
  - `internal/storage`: Use embedded pure-Go SQLite (`modernc.org/sqlite`) so `CGO_ENABLED=0` static builds succeed without CGO or external DBMS containers. Keep schema migrations (`ensureColumnMigrations`) idempotent on startup, and keep DB read/write-through automatic on `GET` endpoints (do not add extra `?from=` selector params).
  - `internal/mcp`: Read-only MCP tools/resources over stdio (`--mcp`) and Streamable HTTP (`/mcp`). In `--mcp` mode, always redirect `log.SetOutput(os.Stderr)` so `stdout` carries only JSON-RPC 2.0 frames. Note that opening `/mcp` directly in a browser with `GET` (without MCP headers) returns a JSON-RPC protocol error by design.

## Scraper & Live-Site Parity
- When verifying or extending Nyaa/Sukebei features, inspect live `https://nyaa.si/` and `https://sukebei.nyaa.si/` using `/browser` rather than guessing DOM structure.
- Always quote CSS attribute selectors in `goquery`/cascadia (e.g., `a[href^="/download/"]`, `a[href^="magnet:"]`, `a[href^="/user/"]`).
- Match download and magnet links by attribute selector (`a[href^="/download/"], a[href$=".torrent"]` and `a[href^="magnet:"]`) instead of positional index so magnet-only rows parse cleanly.
- `Site.ResolveLink` must return `magnet:` URIs unchanged without prefixing `BaseURL`.
- Fall back to plain cell text when the Submitter cell has no `<a>` tag (preserving `"Anonymous"`), extract comment `img.avatar` URLs, and recursively parse `.torrent-file-list` entries.

## Runtime, Docs & Verification Gates
- **Defaults**: HTTP port `88` (`PORT`), SQLite path `./data/nyaa.db` (`DB_PATH`), cache TTL `15m` (`CACHE_TTL`).
- **Swagger**: Whenever HTTP endpoints, query parameters, or DTOs change, regenerate Swagger docs (`swag init`) before committing.
- **Pre-commit checks**: Run and verify all of the following pass after final edits:
  - `go mod verify`
  - `go vet ./...`
  - `go test ./...`
  - `golangci-lint run`
  - `CGO_ENABLED=0 go build .`

## Changelog, Releases & CI/CD
- **Changelog**: Follow Keep a Changelog 1.1.0 (`CHANGELOG.md`). Do **not** create separate `## [vX.Y.Z-rc.N]` sections for pre-release `rc` tags—keep pre-release changes under `## [Unreleased]`, which `prerelease.yml` reads automatically.
- **Pre-releases**: `v*-*` tags must publish with `prerelease: true` (never marked `Latest`), and must not overwrite `:latest` Docker tags.
- **GitHub Actions**:
  - Never reference `secrets.*` directly inside step-level `if:` expressions (causes `0s` workflow parser failure).
  - Use `branches: ['**']` in CI triggers (e.g., `golangci-lint.yml`) so slash-named branches like `feat/...` run CI.
  - Keep `master` protected: push work on feature branches and merge via PRs.
