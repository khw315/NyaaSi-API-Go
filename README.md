# NyaaSi-API-Go (Go Port + REST API)

A high-performance, **pure-Go** rewrite of NyaaSi-API. This project provides a robust, containerized REST API built with Go `net/http` standard library that mirrors the Nyaa-API structure while offering fast execution and low memory consumption (~10MB RAM).

Scrapes **https://nyaa.si/** and **https://sukebei.nyaa.si/** directly.

---

### Features

- **High Performance**: Built with Go 1.27.4 for sub-millisecond overhead and minimal memory footprint.
- **Dual Scraper Support**: Seamlessly search both [nyaa.si](https://nyaa.si/) and [sukebei.nyaa.si](https://sukebei.nyaa.si/).
- **Full REST Implementation**: Includes search (with trust filtering), user uploads, detailed torrent lookups, and `/health` liveness check.
- **Built-in TTL Caching**: Bounded pure-Go in-memory cache (`CACHE_TTL`, default `15m`) to lower latency and reduce upstream load.
- **Standardized Output**: Returns consistent JSON schemas for easy integration: `{"count": X, "data": [...]}`.
- **Interactive Documentation**: Built-in Swagger UI at `/docs`.
- **Microservice Ready**: Multi-stage lightweight Docker image (`alpine`) with `HEALTHCHECK`, mirror URL overrides, and graceful shutdown.

---

### Getting Started

#### Docker (Recommended)
The simplest way to get the API up and running is by using Docker or Docker Compose.

**Option A: Docker Compose**
1. **Clone the repository**:
   ```bash
   git clone https://github.com/khw315/NyaaSi-API-Go.git
   cd NyaaSi-API-Go
   ```
2. **Start the service**:
   ```bash
   docker compose up --build -d
   ```
3. **Access the API**:
   - **Documentation**: [http://localhost:8383/docs](http://localhost:8383/docs)
   - **Health Check**: [http://localhost:8383/health](http://localhost:8383/health)
   - **Base URL**: `http://localhost:8383`

**Option B: Pre-built Binary (No Docker Required)**
1. Download the archive for your OS/architecture (`linux`, `darwin`, or `windows`) from the [GitHub Releases](https://github.com/khw315/NyaaSi-API-Go/releases) page.
2. Extract and run the binary:
   ```bash
   PORT=8383 ./nyaa-api
   ```

#### Environment Variables

| Variable | Default | Description |
| :--- | :--- | :--- |
| `PORT` | `88` | HTTP server listen port inside the container/process. |
| `CACHE_TTL` | `15m` | In-memory TTL cache duration (e.g., `15m`, `2m`, `0` to disable). |
| `NYAA_BASE_URL` | `https://nyaa.si` | Optional override for a Nyaa mirror or proxy URL. |
| `SUKEBEI_BASE_URL` | `https://sukebei.nyaa.si` | Optional override for a Sukebei mirror or proxy URL. |
| `DB_PATH` | `./data/nyaa.db` | Embedded SQLite database path for `POST` persistence (`off` or empty to disable). |

---

### API Reference

#### Search
`GET /nyaa` or `GET /sukebei`

| Parameter | Type | Description | Example |
| :--- | :--- | :--- | :--- |
| `q` | `str` | The search query string. | `Sword Art Online` |
| `category` | `str` | Main category filter (see Taxonomy table). | `anime` |
| `sub_category` | `str` | Detailed subcategory filter. | `english` |
| `filter` | `str` | Trust filter: `none`, `no_remakes`, `trusted_only` (or `0`, `1`, `2`). | `trusted_only` |
| `sort` | `str` | Sort by: `comments`, `size`, `date`, `seeders`, `leechers`, `downloads`. | `seeders` |
| `order` | `str` | Sorting order: `asc` or `desc`. | `desc` |
| `page` | `int` | Pagination page number. | `1` |

```bash
curl "http://localhost:8383/nyaa?q=Sword+Art+Online&category=anime&sub_category=english&filter=trusted_only&sort=seeders&order=desc"
```

```json
{
  "count": 75,
  "data": [
    {
      "id": 1234567,
      "category": "Anime - English-translated",
      "title": "[SubsPlease] Sword Art Online - 01 (1080p) [ABC12345].mkv",
      "state": "trusted",
      "link": "https://nyaa.si/view/1234567",
      "torrent": "https://nyaa.si/download/1234567.torrent",
      "magnet": "magnet:?xt=urn:btih:...",
      "size": "1.4 GiB",
      "time": "2024-01-15 12:30",
      "timestamp": 1705321800,
      "comments": 2,
      "seeders": 420,
      "leechers": 18,
      "downloads": 15200
    }
  ],
  "pagination": {
    "page": 1,
    "per_page": 75,
    "total_results": 75,
    "total_pages": 1,
    "has_next": false,
    "has_prev": false
  }
}
```

#### Torrent Lookup
`GET /nyaa/id/{torrent_id}` or `GET /sukebei/id/{torrent_id}`

Fetches full details including description, magnet link, hash, and comments.

```bash
curl "http://localhost:8383/nyaa/id/1234567"
```

```json
{
  "title": "[SubsPlease] Sword Art Online - 01 (1080p) [ABC12345].mkv",
  "description": "1080p English-translated release.",
  "category": "Anime - English-translated",
  "state": "trusted",
  "size": "1.4 GiB",
  "date": "2024-01-15 12:30:00",
  "uploader": "SubsPlease",
  "seeders": 420,
  "leechers": 18,
  "completed": 15200,
  "information": "https://subsplease.org",
  "hash": "0123456789abcdef0123456789abcdef01234567",
  "download_link": "https://nyaa.si/download/1234567.torrent",
  "magnet_link": "magnet:?xt=urn:btih:...",
  "files": [
    {
      "path": "[SubsPlease] Sword Art Online - 01 (1080p) [ABC12345].mkv",
      "name": "[SubsPlease] Sword Art Online - 01 (1080p) [ABC12345].mkv",
      "size": "1.4 GiB"
    }
  ],
  "comments": [
    {
      "comment_id": 1,
      "user": "viewer01",
      "is_trusted": false,
      "avatar": "https://nyaa.si/static/img/avatar/default.png",
      "date": "2024-01-15 13:05:12",
      "text": "Thanks for the release!"
    }
  ]
}
```

#### User Search
`GET /nyaa/user/{user_name}` or `GET /sukebei/user/{user_name}`

Search for torrents uploaded by a specific user. Supports the same query parameters (including raw `c=2_2` category codes and `u`/`user`) and returns the same JSON schema as global search, plus `user` trust metadata and `pagination`.

```bash
curl "http://localhost:8383/nyaa/user/SubsPlease?q=1080p&filter=no_remakes&sort=date&order=desc"
```

#### RSS Feeds
`GET /nyaa/rss`, `GET /sukebei/rss`, `GET /nyaa/user/{user_name}/rss`, `GET /sukebei/user/{user_name}/rss`

Returns raw `application/rss+xml` from upstream (or parsed JSON with `?format=json`).

#### Scrape & Persist (`POST`) + Offline Query
- `POST /nyaa`, `POST /sukebei`, `POST /nyaa/user/{user_name}`, `POST /sukebei/user/{user_name}`, `POST /nyaa/id/{torrent_id}`, `POST /sukebei/id/{torrent_id}`: Accepts URL query parameters and/or an optional JSON body, scrapes upstream, and persists results into the embedded SQLite database (`DB_PATH`).
- `GET /saved/torrents` (`site`, `q`, `user`, `limit`, `offset`) and `GET /saved/snapshots` (`site`, `limit`): Query persisted records from SQLite without hitting upstream.

#### MCP Server (`--mcp` & `/mcp`)
Expose `search_torrents`, `get_torrent_detail`, `get_rss_feed`, `list_saved_torrents`, `list_saved_snapshots`, and `nyaa://taxonomy` / `sukebei://taxonomy` resources to AI clients via Model Context Protocol:
- **Stdio mode** (for local desktop/IDE MCP clients):
  ```bash
  ./nyaa-api --mcp
  ```
- **Streamable HTTP mode** (automatically mounted on the HTTP server):
  `http://localhost:8383/mcp`

#### Health Check
`GET /health`

Returns service liveness status without scraping upstream sites.

```bash
curl "http://localhost:8383/health"
```

```json
{
  "status": "ok"
}
```

#### Error Responses
All errors return a consistent JSON payload (`{"detail": "..."}`):

- `404 Not Found`: No matching torrents found or torrent ID does not exist.
- `502 Bad Gateway`: Upstream site (`nyaa.si` / `sukebei.nyaa.si`) returned an error or could not be reached.
- `504 Gateway Timeout`: Upstream request timed out.

```json
{
  "detail": "Upstream request timed out"
}
```

---

### Taxonomy Reference

| Site | Categories | Subcategories |
| :--- | :--- | :--- |
| **Nyaa** | `anime`, `audio`, `literature`, `live_action`, `pictures`, `software` | `amv`, `english`, `raw`, `non-english`, `lossless`, `lossy`, `idol_pv`, `graphics`, `photos`, `applications`, `games` |
| **Sukebei** | `art`, `real` | `anime`, `doujinshi`, `games`, `manga`, `pictures`, `photobooks`, `videos` |

---

### System Architecture & Data Flow

<details>
<summary><strong>Component Architecture</strong></summary>

```mermaid
graph TD
    Client["Client / Browser / REST Consumer"] -->|HTTP GET| Middleware["CORS Middleware (internal/httpapi/middleware.go)"]
    Middleware --> Router["ServeMux Router (internal/httpapi/handler.go)"]
    Router --> Handlers["HTTP Handlers & Health Endpoint (internal/httpapi)"]
    Handlers -->|Typed DTOs / 404, 502, 504| Client

    subgraph HTTP Layer ["internal/httpapi"]
        Handlers --> ReqParser["ParseSearchRequest (request.go)"]
        Handlers --> DTO["Typed JSON DTOs (dto.go)"]
        Handlers -.->|depends on| SvcIface["TorrentService Interface (service.go)"]
        Cache["CachedTorrentService (cache.go)"] -.->|decorates| SvcIface
    end

    subgraph Scraper Layer ["pkg/scraper"]
        ScraperClient["Client (client.go)"] -.->|implements| SvcIface
        Cache -->|cache miss| ScraperClient
        ScraperClient -->|HTTP GET| Target["Target Servers / Mirrors (nyaa.si / sukebei.nyaa.si)"]
        Target -->|HTML Stream| Parser["HTMLParser (parser.go)"]
        Parser -->|Domain Models| Models["Models, Filter & Taxonomy (models.go, site.go)"]
    end
```

</details>

<details>
<summary><strong>Request &amp; Scraping Sequence</strong></summary>

```mermaid
sequenceDiagram
    autonumber
    actor Client
    participant Router as internal/httpapi.Handler
    participant Cache as CachedTorrentService
    participant Service as pkg/scraper.Client
    participant Target as nyaa.si / sukebei.nyaa.si
    participant Parser as HTMLParser

    Client->>Router: GET /nyaa?q=sword&category=anime&filter=trusted_only
    Router->>Cache: Search(ctx, SearchRequest)
    alt Cache Hit (within CACHE_TTL)
        Cache-->>Router: Cached SearchResult
    else Cache Miss
        Cache->>Service: Search(ctx, SearchRequest)
        Service->>Target: HTTP GET https://nyaa.si/?c=1_0&f=2&p=1&q=sword
        Target-->>Service: 200 OK HTML Document
        Service->>Parser: ParseTorrentList(io.Reader)
        Parser-->>Service: SearchResult ([]TorrentPreview)
        Service-->>Cache: SearchResult
        Cache-->>Router: SearchResult (stored with TTL)
    end
    Router-->>Client: 200 OK JSON {"count": X, "data": [...]}
```

</details>

#### Module Responsibilities
- **[main.go](main.go)**: Composition root loading environment configuration (`PORT`, `CACHE_TTL`, `NYAA_BASE_URL`, `SUKEBEI_BASE_URL`), wiring `scraper.Client` and `httpapi.CachedTorrentService` into `httpapi.Handler`, and running `http.Server` with graceful shutdown.
- **[internal/httpapi/service.go](internal/httpapi/service.go)**: Segregated consumer-side interfaces (`TorrentSearcher`, `TorrentFetcher`, `TorrentService`).
- **[internal/httpapi/cache.go](internal/httpapi/cache.go)**: Bounded in-memory TTL cache decorator (`CachedTorrentService`) wrapping `TorrentService`.
- **[internal/httpapi/handler.go](internal/httpapi/handler.go)**: Route registration (`net/http.ServeMux`), `/health` liveness endpoint, shared search/detail handler logic with `404`/`502`/`504` error mapping, and Swagger UI integration at `/docs`.
- **[internal/httpapi/request.go](internal/httpapi/request.go)**: HTTP query parameter parsing (`q`, `category`, `sub_category`, `filter`, `sort`, `order`, `page`) into `scraper.SearchRequest`.
- **[internal/httpapi/dto.go](internal/httpapi/dto.go)**: Typed JSON response DTOs and mappers decoupled from domain models.
- **[internal/httpapi/middleware.go](internal/httpapi/middleware.go)**: Global CORS middleware and `OPTIONS` preflight handling.
- **[pkg/scraper/site.go](pkg/scraper/site.go)**: Data-driven `Site` configurations (`NyaaSite`, `SukebeiSite`), `Category`, and `CategoryTaxonomy` lookup tables.
- **[pkg/scraper/models.go](pkg/scraper/models.go)**: Pure domain models (`SearchRequest`, `TorrentPreview`, `TorrentInfo`, `TorrentComment`) and filter/sort/ordering value objects.
- **[pkg/scraper/parser.go](pkg/scraper/parser.go)**: `Parser` interface and `goquery`-backed `HTMLParser` bound to a `Site`.
- **[pkg/scraper/client.go](pkg/scraper/client.go)**: Context-aware scraping `Client` with injectable `HTTPDoer` and `Parser` via functional options.

---

### Disclaimer
This project is for educational and research purposes only. The API solely scrapes publicly available metadata from third-party websites and does **not** host, store, or distribute any torrent files or copyrighted content itself.

---

### License
[GPL-3.0 License](LICENSE)