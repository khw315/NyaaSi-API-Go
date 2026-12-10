# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [2.2.0] - 2026-12-10

### Added
- Added `filter` query parameter (`none`, `no_remakes`, `trusted_only`, or `0`, `1`, `2`) on search endpoints (`GET /nyaa`, `GET /sukebei`, and user search routes) backed by `scraper.ParseFilter`.
- Added bounded in-memory TTL cache (`httpapi.CachedTorrentService`) configurable via `CACHE_TTL` (defaults to `15m`; set `0` to disable).
- Added `NYAA_BASE_URL` and `SUKEBEI_BASE_URL` environment variables for configuring mirror or proxy base URLs.
- Added `GET /health` liveness endpoint (`{"status":"ok"}`) and Docker `HEALTHCHECK` instruction.
- Added `curl` request examples, sample JSON responses, and environment variable documentation to `README.md`.

### Changed
- Mapped upstream scraping errors to `502 Bad Gateway` and upstream timeouts (`context.DeadlineExceeded`) to `504 Gateway Timeout`, reserving `404 Not Found` for missing torrents and empty search results.
- Added HTTP server `ReadTimeout`, `WriteTimeout`, `IdleTimeout`, and graceful shutdown handling for `SIGINT`/`SIGTERM` in `main.go`.
- Synchronized API version reporting via `httpapi.WithVersion` and build-time `-ldflags` (`VERSION` build arg in `Dockerfile`), and regenerated Swagger docs.

### Security
- Upgraded Go module dependencies (`golang.org/x/net`, `golang.org/x/tools`, `github.com/PuerkitoBio/goquery`, `github.com/swaggo/swag`, and transitive OpenAPI packages) to resolve reported moderate vulnerabilities.

## [2.1.0] - 2026-12-06

### Added
- Added configurable `PORT` environment variable support (defaults to `88`) and `ReadHeaderTimeout` hardening on the HTTP server.
- Added data-driven `Site` and `CategoryTaxonomy` types (`NyaaSite`, `SukebeiSite`), injectable `HTTPDoer` and `Parser` interfaces, functional client options (`WithBaseURL`, `WithHTTPClient`, `WithParser`, `WithUserAgent`), and `context.Context` propagation in `pkg/scraper`.
- Added segregated HTTP API layer (`internal/httpapi`) with typed JSON response DTOs and consumer-side `TorrentService` interfaces.

### Changed
- Upgraded Go toolchain, Docker builder image, and CI workflows to Go 1.27.4.
- Refactored `pkg/scraper` and `main.go` to follow SOLID and idiomatic Go OOP principles (**breaking for direct Go importers of `pkg/scraper`**; all HTTP REST endpoints and JSON responses remain 100% backward compatible).

### Fixed
- Fixed CSS attribute selector quoting in the torrent detail HTML parser (`a[href^="/download/"]`, `a[href^="magnet:"]`, `a[href^="/user/"]`) so download links, magnet links, and comment usernames are extracted reliably.

## [2.0.0] - 2026-08-16

### 🚀 Major Rewrite & Features
- **Golang Migration**: Complete rewrite of the Nyaa & Sukebei API service from Python (FastAPI/BeautifulSoup4) to Golang (`net/http`, `goquery`).
- **Interactive Swagger UI**: Integrated Swagger/OpenAPI documentation automatically generated via `swag` and hosted interactively at `/docs`.
- **Repository Renaming**: Renamed module, Docker images, and repository references to **`NyaaSi-API-Go`**.
- **High Performance & Low Footprint**: Reduced memory footprint to ~10MB RAM with sub-millisecond routing overhead.
- **Multi-Stage Docker**: Multi-architecture Alpine runtime (`amd64`/`arm64`) with non-root security compliance (`USER appuser`).

### 🏗️ Architecture & Documentation
- **System Architecture Diagrams**: Added Mermaid component topology, sequence flow diagrams, and module responsibility breakdowns to `README.md`.
- **API Documentation**: Detailed query parameters, response structures, and taxonomy mapping for both `nyaa.si` and `sukebei.nyaa.si`.

### ⚡ Code Quality & CI/CD
- **SonarCloud Quality Gate**: Resolved 100% of SonarCloud issues (Cognitive Complexity, Duplicate Code, String Constants, Docker Non-Root User).
- **High Test Coverage**: Comprehensive unit test suite (`main_test.go`, `pkg/scraper/api_test.go`, `pkg/scraper/parsers_test.go`) achieving **>85% overall statement coverage** (91.4% in `pkg/scraper`).
- **Automated Workflows**: GitHub Actions workflows for Go linting (`golangci-lint`), SonarQube analysis, and SemVer tag releases (`v*`).

### 🐛 Fixes
- **CORS Support**: Added global CORS middleware supporting `OPTIONS` preflight requests and `Access-Control-Allow-Origin: *`.
- **Endpoint Parity**: Corrected `handleGetSukebeiID` handler call to target `sukebeiAPI` scraper.

[Unreleased]: https://github.com/khw315/NyaaSi-API-Go/compare/v2.2.0...HEAD
[2.2.0]: https://github.com/khw315/NyaaSi-API-Go/compare/v2.1.0...v2.2.0
[2.1.0]: https://github.com/khw315/NyaaSi-API-Go/compare/v2.0.0...v2.1.0
[2.0.0]: https://github.com/khw315/NyaaSi-API-Go/releases/tag/v2.0.0
