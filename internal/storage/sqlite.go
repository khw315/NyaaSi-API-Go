package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/khw315/NyaaSi-API-Go/pkg/scraper"
	_ "modernc.org/sqlite" // Pure-Go CGO-free SQLite driver.
)

const (
	defaultListLimit = 75
	maxListLimit     = 200
)

const schemaSQL = `
CREATE TABLE IF NOT EXISTS torrents (
	site          TEXT NOT NULL,
	id            INTEGER NOT NULL,
	title         TEXT NOT NULL,
	category      TEXT NOT NULL DEFAULT '',
	state         TEXT NOT NULL DEFAULT 'normal',
	view_url      TEXT NOT NULL DEFAULT '',
	download_link TEXT NOT NULL DEFAULT '',
	magnet_link   TEXT NOT NULL DEFAULT '',
	size          TEXT NOT NULL DEFAULT '',
	timestamp     INTEGER NOT NULL DEFAULT 0,
	seeders       INTEGER NOT NULL DEFAULT 0,
	leechers      INTEGER NOT NULL DEFAULT 0,
	completed     INTEGER NOT NULL DEFAULT 0,
	comment_count INTEGER NOT NULL DEFAULT 0,
	uploader      TEXT NOT NULL DEFAULT '',
	description   TEXT NOT NULL DEFAULT '',
	information   TEXT NOT NULL DEFAULT '',
	info_hash     TEXT NOT NULL DEFAULT '',
	files_json    TEXT NOT NULL DEFAULT '',
	updated_at    DATETIME NOT NULL,
	PRIMARY KEY (site, id)
);

CREATE INDEX IF NOT EXISTS idx_torrents_site_updated ON torrents (site, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_torrents_uploader ON torrents (site, uploader);

CREATE TABLE IF NOT EXISTS torrent_comments (
	site         TEXT NOT NULL,
	torrent_id   INTEGER NOT NULL,
	comment_id   INTEGER NOT NULL,
	username     TEXT NOT NULL DEFAULT '',
	is_trusted   INTEGER NOT NULL DEFAULT 0,
	avatar       TEXT NOT NULL DEFAULT '',
	commented_at INTEGER NOT NULL DEFAULT 0,
	text         TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (site, torrent_id, comment_id),
	FOREIGN KEY (site, torrent_id) REFERENCES torrents(site, id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS search_snapshots (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	site          TEXT NOT NULL,
	query_term    TEXT NOT NULL DEFAULT '',
	category_code TEXT NOT NULL DEFAULT '',
	filter_level  INTEGER NOT NULL DEFAULT 0,
	user_name     TEXT NOT NULL DEFAULT '',
	page          INTEGER NOT NULL DEFAULT 1,
	sort_by       TEXT NOT NULL DEFAULT '',
	ordering      TEXT NOT NULL DEFAULT '',
	result_count  INTEGER NOT NULL DEFAULT 0,
	total_results INTEGER NOT NULL DEFAULT 0,
	total_pages   INTEGER NOT NULL DEFAULT 0,
	has_next      INTEGER NOT NULL DEFAULT 0,
	has_prev      INTEGER NOT NULL DEFAULT 0,
	capped        INTEGER NOT NULL DEFAULT 0,
	user_trusted  INTEGER,
	created_at    DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_snapshots_lookup ON search_snapshots (
	site, query_term, category_code, filter_level, user_name, page, sort_by, ordering, id DESC
);

CREATE TABLE IF NOT EXISTS snapshot_torrents (
	snapshot_id INTEGER NOT NULL,
	site        TEXT NOT NULL,
	torrent_id  INTEGER NOT NULL,
	position    INTEGER NOT NULL,
	PRIMARY KEY (snapshot_id, site, torrent_id),
	FOREIGN KEY (snapshot_id) REFERENCES search_snapshots(id) ON DELETE CASCADE,
	FOREIGN KEY (site, torrent_id) REFERENCES torrents(site, id) ON DELETE CASCADE
);
`

// SQLiteStore persists scraped torrents and search snapshots in an embedded SQLite database.
type SQLiteStore struct {
	db *sql.DB
}

// NewSQLiteStore opens (or creates) a SQLite database at dbPath and initializes the schema.
// Pass ":memory:" for an ephemeral in-memory database.
func NewSQLiteStore(dbPath string) (*SQLiteStore, error) {
	if dbPath == "" {
		return nil, fmt.Errorf("database path must not be empty")
	}

	if dbPath != ":memory:" && !strings.HasPrefix(dbPath, "file:") {
		dir := filepath.Dir(dbPath)
		if dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create database directory: %w", err)
			}
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}

	// Single writer connection prevents SQLITE_BUSY under concurrent HTTP POSTs.
	db.SetMaxOpenConns(1)

	pragmas := []string{
		"PRAGMA foreign_keys = ON;",
		"PRAGMA busy_timeout = 5000;",
	}
	if dbPath != ":memory:" {
		pragmas = append(pragmas, "PRAGMA journal_mode = WAL;")
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply sqlite pragma %q: %w", p, err)
		}
	}

	if _, err := db.Exec(schemaSQL); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("initialize sqlite schema: %w", err)
	}
	if err := ensureColumnMigrations(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate sqlite schema: %w", err)
	}

	return &SQLiteStore{db: db}, nil
}

func ensureColumnMigrations(db *sql.DB) error {
	migrations := []struct {
		table  string
		column string
		ddl    string
	}{
		{"torrents", "files_json", "ALTER TABLE torrents ADD COLUMN files_json TEXT NOT NULL DEFAULT '';"},
		{"torrent_comments", "avatar", "ALTER TABLE torrent_comments ADD COLUMN avatar TEXT NOT NULL DEFAULT '';"},
	}
	for _, m := range migrations {
		exists, err := columnExists(db, m.table, m.column)
		if err != nil {
			return err
		}
		if !exists {
			if _, err := db.Exec(m.ddl); err != nil {
				return err
			}
		}
	}
	return nil
}

func columnExists(db *sql.DB, table, column string) (bool, error) {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s);", table))
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var (
			cid        int
			name       string
			colType    string
			notNull    int
			defaultVal sql.NullString
			pk         int
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &defaultVal, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

// Close closes the underlying SQLite database connection.
func (s *SQLiteStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// SaveSearchSnapshot upserts all returned torrent previews and records a search snapshot atomically.
func (s *SQLiteStore) SaveSearchSnapshot(
	ctx context.Context,
	site string,
	req scraper.SearchRequest,
	page *scraper.SearchPage,
) (int64, error) {
	if page == nil {
		return 0, nil
	}
	items := page.Items

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	catCode := ""
	if req.Category != nil {
		catCode = req.Category.QueryCode()
	}

	var totalResults, totalPages, hasNext, hasPrev, capped int
	if page.Pagination != nil {
		totalResults = page.Pagination.TotalResults
		totalPages = page.Pagination.TotalPages
		if page.Pagination.HasNext {
			hasNext = 1
		}
		if page.Pagination.HasPrev {
			hasPrev = 1
		}
		if page.Pagination.Capped {
			capped = 1
		}
	}
	var userTrusted sql.NullInt64
	if page.UserTrusted != nil {
		userTrusted.Valid = true
		if *page.UserTrusted {
			userTrusted.Int64 = 1
		}
	}

	res, err := tx.ExecContext(
		ctx,
		`INSERT INTO search_snapshots (
			site, query_term, category_code, filter_level, user_name, page, sort_by, ordering,
			result_count, total_results, total_pages, has_next, has_prev, capped, user_trusted, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		site, req.Term, catCode, int(req.Filter), req.User, req.Page, string(req.SortedBy), string(req.Ordering),
		len(items), totalResults, totalPages, hasNext, hasPrev, capped, userTrusted, now,
	)
	if err != nil {
		return 0, err
	}
	snapshotID, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}

	for idx, item := range items {
		ts := int64(0)
		if !item.Date.IsZero() {
			ts = item.Date.Unix()
		}
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO torrents (
				site, id, title, category, state, view_url, download_link, magnet_link,
				size, timestamp, seeders, leechers, completed, comment_count, uploader, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(site, id) DO UPDATE SET
				title = excluded.title,
				category = excluded.category,
				state = excluded.state,
				view_url = excluded.view_url,
				download_link = excluded.download_link,
				magnet_link = excluded.magnet_link,
				size = excluded.size,
				timestamp = excluded.timestamp,
				seeders = excluded.seeders,
				leechers = excluded.leechers,
				completed = excluded.completed,
				comment_count = excluded.comment_count,
				uploader = CASE WHEN excluded.uploader != '' THEN excluded.uploader ELSE torrents.uploader END,
				updated_at = excluded.updated_at`,
			site, item.ID, item.Title, item.Category.String(), string(item.TorrentState),
			item.ViewURL, item.DownloadLink, item.MagnetLink, item.Size, ts,
			item.Seeders, item.Leechers, item.Completed, item.CommentCount, req.User, now,
		); err != nil {
			return 0, err
		}

		if item.ID > 0 {
			if _, err := tx.ExecContext(
				ctx,
				`INSERT OR REPLACE INTO snapshot_torrents (snapshot_id, site, torrent_id, position) VALUES (?, ?, ?, ?)`,
				snapshotID, site, item.ID, idx,
			); err != nil {
				return 0, err
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return snapshotID, nil
}

// FindSearchSnapshot returns the most recent persisted SearchPage matching req if within maxAge.
func (s *SQLiteStore) FindSearchSnapshot(
	ctx context.Context,
	site string,
	req scraper.SearchRequest,
	maxAge time.Duration,
) (*scraper.SearchPage, bool, error) {
	catCode := ""
	if req.Category != nil {
		catCode = req.Category.QueryCode()
	}

	var (
		snapID       int64
		totalResults int
		totalPages   int
		hasNext      int
		hasPrev      int
		capped       int
		userTrusted  sql.NullInt64
		createdAt    time.Time
	)
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, total_results, total_pages, has_next, has_prev, capped, user_trusted, created_at
		 FROM search_snapshots
		 WHERE site = ? AND query_term = ? AND category_code = ? AND filter_level = ?
		   AND user_name = ? AND page = ? AND sort_by = ? AND ordering = ?
		 ORDER BY id DESC LIMIT 1`,
		site, req.Term, catCode, int(req.Filter), req.User, req.Page, string(req.SortedBy), string(req.Ordering),
	).Scan(&snapID, &totalResults, &totalPages, &hasNext, &hasPrev, &capped, &userTrusted, &createdAt)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if maxAge > 0 && time.Since(createdAt) > maxAge {
		return nil, false, nil
	}

	rows, err := s.db.QueryContext(
		ctx,
		`SELECT t.id, t.title, t.category, t.state, t.view_url, t.download_link, t.magnet_link,
		        t.size, t.timestamp, t.seeders, t.leechers, t.completed, t.comment_count
		 FROM snapshot_torrents st
		 JOIN torrents t ON t.site = st.site AND t.id = st.torrent_id
		 WHERE st.snapshot_id = ?
		 ORDER BY st.position ASC`,
		snapID,
	)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = rows.Close() }()

	var items scraper.SearchResult
	for rows.Next() {
		var (
			p        scraper.TorrentPreview
			catStr   string
			stateStr string
			ts       int64
		)
		if err := rows.Scan(
			&p.ID, &p.Title, &catStr, &stateStr, &p.ViewURL, &p.DownloadLink, &p.MagnetLink,
			&p.Size, &ts, &p.Seeders, &p.Leechers, &p.Completed, &p.CommentCount,
		); err != nil {
			return nil, false, err
		}
		p.TorrentState = scraper.TorrentState(stateStr)
		p.Category = categoryFromString(catStr)
		if ts > 0 {
			p.Date = time.Unix(ts, 0).UTC()
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if len(items) == 0 {
		return nil, false, nil
	}

	page := &scraper.SearchPage{Items: items}
	if totalResults > 0 || totalPages > 0 {
		page.Pagination = &scraper.PaginationInfo{
			Page:         req.Page,
			PerPage:      75,
			TotalResults: totalResults,
			TotalPages:   totalPages,
			HasNext:      hasNext == 1,
			HasPrev:      hasPrev == 1,
			Capped:       capped == 1,
		}
	}
	if userTrusted.Valid {
		trusted := userTrusted.Int64 == 1
		page.UserTrusted = &trusted
	}
	return page, true, nil
}

// SaveTorrentDetail upserts full torrent metadata and its comments for a single torrent ID.
func (s *SQLiteStore) SaveTorrentDetail(ctx context.Context, site string, torrentID int, info *scraper.TorrentInfo) error {
	if info == nil {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	catName := ""
	if info.Category != nil {
		catName = info.Category.String()
	}
	ts := int64(0)
	if info.Date != nil && !info.Date.IsZero() {
		ts = info.Date.Unix()
	}

	filesJSON := ""
	if len(info.Files) > 0 {
		encoded, err := json.Marshal(info.Files)
		if err != nil {
			return err
		}
		filesJSON = string(encoded)
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO torrents (
			site, id, title, category, state, download_link, magnet_link,
			size, timestamp, seeders, leechers, completed, comment_count,
			uploader, description, information, info_hash, files_json, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(site, id) DO UPDATE SET
			title = excluded.title,
			category = excluded.category,
			state = excluded.state,
			download_link = excluded.download_link,
			magnet_link = excluded.magnet_link,
			size = excluded.size,
			timestamp = CASE WHEN excluded.timestamp > 0 THEN excluded.timestamp ELSE torrents.timestamp END,
			seeders = excluded.seeders,
			leechers = excluded.leechers,
			completed = excluded.completed,
			comment_count = excluded.comment_count,
			uploader = excluded.uploader,
			description = excluded.description,
			information = excluded.information,
			info_hash = excluded.info_hash,
			files_json = excluded.files_json,
			updated_at = excluded.updated_at`,
		site, torrentID, info.Title, catName, string(info.TorrentState),
		info.DownloadLink, info.MagnetLink, info.Size, ts,
		info.Seeders, info.Leechers, info.Completed, len(info.Comments),
		info.Uploader, info.Description, info.Information, info.Hash, filesJSON, now,
	); err != nil {
		return err
	}

	for idx, c := range info.Comments {
		commentID := c.CommentID
		if commentID == 0 {
			commentID = idx + 1
		}
		commentTS := int64(0)
		if !c.Date.IsZero() {
			commentTS = c.Date.Unix()
		}
		trustedInt := 0
		if c.IsTrusted {
			trustedInt = 1
		}
		if _, err := tx.ExecContext(
			ctx,
			`INSERT OR REPLACE INTO torrent_comments (
				site, torrent_id, comment_id, username, is_trusted, avatar, commented_at, text
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			site, torrentID, commentID, c.Username, trustedInt, c.Avatar, commentTS, c.Text,
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// FindTorrentDetail returns persisted full torrent details and comments if present and within maxAge.
func (s *SQLiteStore) FindTorrentDetail(
	ctx context.Context,
	site string,
	torrentID int,
	maxAge time.Duration,
) (*scraper.TorrentInfo, bool, error) {
	var (
		info      scraper.TorrentInfo
		catStr    string
		stateStr  string
		filesJSON string
		ts        int64
		updatedAt time.Time
	)
	err := s.db.QueryRowContext(
		ctx,
		`SELECT title, description, category, state, size, timestamp, uploader,
		        seeders, leechers, completed, information, info_hash, download_link, magnet_link, files_json, updated_at
		 FROM torrents
		 WHERE site = ? AND id = ? AND (info_hash != '' OR description != '')`,
		site, torrentID,
	).Scan(
		&info.Title, &info.Description, &catStr, &stateStr, &info.Size, &ts, &info.Uploader,
		&info.Seeders, &info.Leechers, &info.Completed, &info.Information, &info.Hash,
		&info.DownloadLink, &info.MagnetLink, &filesJSON, &updatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if maxAge > 0 && time.Since(updatedAt) > maxAge {
		return nil, false, nil
	}

	info.TorrentState = scraper.TorrentState(stateStr)
	if catStr != "" {
		cat := categoryFromString(catStr)
		info.Category = &cat
	}
	if ts > 0 {
		t := time.Unix(ts, 0).UTC()
		info.Date = &t
	}
	if filesJSON != "" {
		if err := json.Unmarshal([]byte(filesJSON), &info.Files); err != nil {
			return nil, false, err
		}
	}

	cRows, err := s.db.QueryContext(
		ctx,
		`SELECT comment_id, username, is_trusted, avatar, commented_at, text
		 FROM torrent_comments
		 WHERE site = ? AND torrent_id = ?
		 ORDER BY comment_id ASC`,
		site, torrentID,
	)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = cRows.Close() }()

	for cRows.Next() {
		var (
			c          scraper.TorrentComment
			trustedInt int
			cTS        int64
		)
		if err := cRows.Scan(&c.CommentID, &c.Username, &trustedInt, &c.Avatar, &cTS, &c.Text); err != nil {
			return nil, false, err
		}
		c.IsTrusted = trustedInt == 1
		if cTS > 0 {
			c.Date = time.Unix(cTS, 0).UTC()
		}
		info.Comments = append(info.Comments, c)
	}
	if err := cRows.Err(); err != nil {
		return nil, false, err
	}

	return &info, true, nil
}

func categoryFromString(raw string) scraper.Category {
	parts := strings.SplitN(raw, " - ", 2)
	if len(parts) == 2 {
		return scraper.Category{MainName: parts[0], SubName: parts[1]}
	}
	return scraper.Category{MainName: raw}
}

// ListTorrents queries persisted torrents from SQLite with optional site, query, and uploader filters.
func (s *SQLiteStore) ListTorrents(ctx context.Context, filter TorrentFilter) ([]SavedTorrent, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	var conditions []string
	var args []any

	if filter.Site != "" {
		conditions = append(conditions, "site = ?")
		args = append(args, filter.Site)
	}
	if filter.Query != "" {
		conditions = append(conditions, "LOWER(title) LIKE ?")
		args = append(args, "%"+strings.ToLower(filter.Query)+"%")
	}
	if filter.Uploader != "" {
		conditions = append(conditions, "LOWER(uploader) = ?")
		args = append(args, strings.ToLower(filter.Uploader))
	}

	query := `SELECT site, id, title, category, state, view_url, download_link, magnet_link,
		size, timestamp, seeders, leechers, completed, comment_count, uploader,
		description, information, info_hash, updated_at
		FROM torrents`
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY updated_at DESC, id DESC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	results := make([]SavedTorrent, 0)
	for rows.Next() {
		var t SavedTorrent
		if err := rows.Scan(
			&t.Site, &t.ID, &t.Title, &t.Category, &t.State, &t.ViewURL, &t.DownloadLink,
			&t.MagnetLink, &t.Size, &t.Timestamp, &t.Seeders, &t.Leechers, &t.Completed,
			&t.CommentCount, &t.Uploader, &t.Description, &t.Information, &t.InfoHash, &t.UpdatedAt,
		); err != nil {
			return nil, err
		}
		results = append(results, t)
	}
	return results, rows.Err()
}

// ListSnapshots returns recent persisted search snapshots ordered newest-first.
func (s *SQLiteStore) ListSnapshots(ctx context.Context, site string, limit int) ([]SavedSnapshot, error) {
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}

	query := `SELECT id, site, query_term, category_code, filter_level, user_name, page, sort_by, ordering, result_count, created_at
		FROM search_snapshots`
	var args []any
	if site != "" {
		query += " WHERE site = ?"
		args = append(args, site)
	}
	query += " ORDER BY id DESC LIMIT ?"
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	results := make([]SavedSnapshot, 0)
	for rows.Next() {
		var snap SavedSnapshot
		if err := rows.Scan(
			&snap.ID, &snap.Site, &snap.QueryTerm, &snap.CategoryCode, &snap.FilterLevel,
			&snap.UserName, &snap.Page, &snap.SortBy, &snap.Ordering, &snap.ResultCount, &snap.CreatedAt,
		); err != nil {
			return nil, err
		}
		results = append(results, snap)
	}
	return results, rows.Err()
}
