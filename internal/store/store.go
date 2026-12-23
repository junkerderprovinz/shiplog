// Package store persists per-container update status and version history in
// a local SQLite database (pure-Go modernc.org/sqlite driver).
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/junkerderprovinz/shiplog/internal/model"

	_ "modernc.org/sqlite"
)

// ErrNotFound is returned by Get when no status row matches the given id.
var ErrNotFound = errors.New("store: not found")

// Store is a SQLite-backed persistence layer for update status and history.
type Store struct {
	db *sql.DB
}

// HistoryEntry is a single recorded running-version change for a container.
type HistoryEntry struct {
	FromTag string
	ToTag   string
	SeenAt  time.Time
}

// AutoUpdateRecord is one auto-update ShipLog applied or tried to apply, as
// opposed to the observed version changes in History.
type AutoUpdateRecord struct {
	ID      int64 // set by the store, rising with every record
	Name    string
	FromVer string
	ToVer   string
	Level   string
	Success bool
	Err     string
	At      int64 // unix seconds
}

const schema = `
CREATE TABLE IF NOT EXISTS status (
	container_id    TEXT PRIMARY KEY,
	name            TEXT,
	repo            TEXT,
	image           TEXT,
	tag             TEXT,
	digest          TEXT,
	pinned_digest   TEXT,
	is_local        INTEGER,
	managed         INTEGER,
	running_version TEXT,
	newest_tag      TEXT,
	newest_digest   TEXT,
	kind            TEXT,
	risk            TEXT,
	risk_reason     TEXT,
	changelog_json  TEXT,
	checked_at      TEXT,
	error           TEXT,
	unmaintained        INTEGER,
	unmaintained_reason TEXT,
	ca_deprecated       INTEGER,
	ca_deprecated_note  TEXT,
	newer_version       TEXT,
	vulns_json          TEXT,
	state               TEXT,
	vuln_raised         INTEGER,
	risk_code           TEXT
);
CREATE TABLE IF NOT EXISTS history (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	container_id TEXT,
	name         TEXT,
	from_tag     TEXT,
	to_tag       TEXT,
	seen_at      TEXT
);
CREATE TABLE IF NOT EXISTS autoupdate_log (
	id       INTEGER PRIMARY KEY AUTOINCREMENT,
	name     TEXT,
	from_ver TEXT,
	to_ver   TEXT,
	level    TEXT,
	success  INTEGER,
	err      TEXT,
	at       INTEGER
);
CREATE TABLE IF NOT EXISTS meta (
	key   TEXT PRIMARY KEY,
	value TEXT
);
CREATE TABLE IF NOT EXISTS source_overrides (
	repo       TEXT PRIMARY KEY,
	source     TEXT NOT NULL,
	updated_at INTEGER
);
CREATE TABLE IF NOT EXISTS unmaintained_suppressions (
	repo       TEXT PRIMARY KEY,
	updated_at INTEGER
);
CREATE TABLE IF NOT EXISTS template_options (
	name   TEXT PRIMARY KEY,
	hidden TEXT,
	seen   TEXT
);
CREATE TABLE IF NOT EXISTS guards (
	name       TEXT PRIMARY KEY,
	state      TEXT NOT NULL,
	repository TEXT NOT NULL DEFAULT '',
	digest     TEXT NOT NULL DEFAULT '',
	snapshot   TEXT NOT NULL DEFAULT '',
	reason     TEXT NOT NULL DEFAULT '',
	at         INTEGER NOT NULL
);
`

// Open opens (creating if needed) the SQLite database at path, applies the
// pragmas, and ensures the schema exists.
func Open(path string) (*Store, error) {
	// The busy timeout goes in the DSN so the driver sets it on every pooled
	// connection before its first statement. A restart opens the store while
	// the previous daemon may still hold a lock, and without a busy handler the
	// first statement fails with SQLITE_BUSY and the new daemon exits.
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(`PRAGMA journal_mode=WAL;`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: set WAL: %w", err)
	}
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: create schema: %w", err)
	}
	// Databases created before these columns existed get them added; on a
	// current database the duplicate-column error is expected.
	_, _ = db.Exec(`ALTER TABLE status ADD COLUMN running_version TEXT`)
	_, _ = db.Exec(`ALTER TABLE status ADD COLUMN pinned_digest TEXT`)
	_, _ = db.Exec(`ALTER TABLE status ADD COLUMN is_local INTEGER`)
	_, _ = db.Exec(`ALTER TABLE status ADD COLUMN unmaintained INTEGER`)
	_, _ = db.Exec(`ALTER TABLE status ADD COLUMN unmaintained_reason TEXT`)
	_, _ = db.Exec(`ALTER TABLE status ADD COLUMN ca_deprecated INTEGER`)
	_, _ = db.Exec(`ALTER TABLE status ADD COLUMN ca_deprecated_note TEXT`)
	_, _ = db.Exec(`ALTER TABLE status ADD COLUMN newer_version TEXT`)
	_, _ = db.Exec(`ALTER TABLE status ADD COLUMN managed INTEGER`)
	_, _ = db.Exec(`ALTER TABLE status ADD COLUMN vulns_json TEXT`)
	_, _ = db.Exec(`ALTER TABLE status ADD COLUMN state TEXT`)
	_, _ = db.Exec(`ALTER TABLE status ADD COLUMN vuln_raised INTEGER`)
	_, _ = db.Exec(`ALTER TABLE status ADD COLUMN risk_code TEXT`)
	return &Store{db: db}, nil
}

// Close closes the underlying database.
func (s *Store) Close() error { return s.db.Close() }

// Upsert writes the status and records a history row when the running version
// changed. It compares versions rather than tags, so a ":latest" upgrade from
// 1.7.0 to 1.8.0 is recorded too.
func (s *Store) Upsert(st model.UpdateStatus) error {
	var priorVer string
	// A migrated row holds NULL here.
	err := s.db.QueryRow(`SELECT COALESCE(running_version, '') FROM status WHERE container_id = ?`, st.Container.ID).Scan(&priorVer)
	switch {
	case err == nil:
		if priorVer != "" && priorVer != st.RunningVersion && st.RunningVersion != "" {
			if _, err := s.db.Exec(
				`INSERT INTO history (container_id, name, from_tag, to_tag, seen_at) VALUES (?, ?, ?, ?, ?)`,
				st.Container.ID, st.Container.Name, priorVer, st.RunningVersion, st.CheckedAt.Format(time.RFC3339),
			); err != nil {
				return fmt.Errorf("store: append history: %w", err)
			}
		}
	case errors.Is(err, sql.ErrNoRows):
		// A new container has no history yet.
	default:
		return fmt.Errorf("store: read prior status: %w", err)
	}

	var changelogJSON string
	if st.Changelog != nil {
		b, err := json.Marshal(st.Changelog)
		if err != nil {
			return fmt.Errorf("store: marshal changelog: %w", err)
		}
		changelogJSON = string(b)
	}
	var codeJSON string
	if st.RiskCode.Code != "" {
		b, err := json.Marshal(st.RiskCode)
		if err != nil {
			return fmt.Errorf("store: marshal reason: %w", err)
		}
		codeJSON = string(b)
	}
	var vulnsJSON string
	if st.Vulns != nil {
		b, err := json.Marshal(st.Vulns)
		if err != nil {
			return fmt.Errorf("store: marshal vulns: %w", err)
		}
		vulnsJSON = string(b)
	}

	_, err = s.db.Exec(`
INSERT INTO status (
	container_id, name, repo, image, tag, digest, pinned_digest, is_local, managed, running_version,
	newest_tag, newest_digest, kind, risk, risk_reason,
	changelog_json, checked_at, error,
	unmaintained, unmaintained_reason, ca_deprecated, ca_deprecated_note, newer_version, vulns_json,
	state, vuln_raised, risk_code
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(container_id) DO UPDATE SET
	name                = excluded.name,
	repo                = excluded.repo,
	image               = excluded.image,
	tag                 = excluded.tag,
	digest              = excluded.digest,
	pinned_digest       = excluded.pinned_digest,
	is_local            = excluded.is_local,
	managed             = excluded.managed,
	running_version     = excluded.running_version,
	newest_tag          = excluded.newest_tag,
	newest_digest       = excluded.newest_digest,
	kind                = excluded.kind,
	risk                = excluded.risk,
	risk_reason         = excluded.risk_reason,
	changelog_json      = excluded.changelog_json,
	checked_at          = excluded.checked_at,
	error               = excluded.error,
	unmaintained        = excluded.unmaintained,
	unmaintained_reason = excluded.unmaintained_reason,
	ca_deprecated       = excluded.ca_deprecated,
	ca_deprecated_note  = excluded.ca_deprecated_note,
	newer_version       = excluded.newer_version,
	vulns_json          = excluded.vulns_json,
	state               = excluded.state,
	vuln_raised         = excluded.vuln_raised,
	risk_code           = excluded.risk_code`,
		st.Container.ID, st.Container.Name, st.Container.Repo, st.Container.Image, st.Container.Tag, st.Container.Digest, st.Container.PinnedDigest, st.Container.IsLocal, st.Container.Managed, st.RunningVersion,
		st.NewestTag, st.NewestDigest, string(st.Kind), string(st.Risk), st.RiskReason,
		changelogJSON, st.CheckedAt.Format(time.RFC3339), st.Error,
		st.Unmaintained, st.UnmaintainedReason, st.CADeprecated, st.CADeprecatedNote, st.NewerVersion, vulnsJSON,
		st.Container.State, st.VulnRaised, codeJSON,
	)
	if err != nil {
		return fmt.Errorf("store: upsert status: %w", err)
	}
	return nil
}

// orderClause sorts by risk severity (high>medium>low>unknown>none) descending,
// then by name ascending.
const orderClause = `
ORDER BY CASE risk
	WHEN 'high'    THEN 4
	WHEN 'medium'  THEN 3
	WHEN 'low'     THEN 2
	WHEN 'unknown' THEN 1
	ELSE 0
END DESC, name ASC`

const selectCols = `
SELECT container_id, name, repo, image, tag, digest,
	COALESCE(pinned_digest, ''), COALESCE(is_local, 0), COALESCE(managed, 0), COALESCE(running_version, ''),
	newest_tag, newest_digest, kind, risk, risk_reason,
	changelog_json, checked_at, error,
	COALESCE(unmaintained, 0), COALESCE(unmaintained_reason, ''),
	COALESCE(ca_deprecated, 0), COALESCE(ca_deprecated_note, ''), COALESCE(newer_version, ''),
	COALESCE(vulns_json, ''), COALESCE(state, ''), COALESCE(vuln_raised, 0),
	COALESCE(risk_code, '')
FROM status`

// List returns all status rows ordered by risk severity then name.
func (s *Store) List() ([]model.UpdateStatus, error) {
	rows, err := s.db.Query(selectCols + orderClause)
	if err != nil {
		return nil, fmt.Errorf("store: list: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []model.UpdateStatus
	for rows.Next() {
		st, err := scanStatus(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list iterate: %w", err)
	}
	return out, nil
}

// Get returns the status for id, or ErrNotFound.
func (s *Store) Get(id string) (model.UpdateStatus, error) {
	row := s.db.QueryRow(selectCols+` WHERE container_id = ?`, id)
	st, err := scanStatus(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.UpdateStatus{}, ErrNotFound
	}
	if err != nil {
		return model.UpdateStatus{}, err
	}
	return st, nil
}

// History returns the recorded version-change history for id, newest first.
func (s *Store) History(id string) ([]HistoryEntry, error) {
	rows, err := s.db.Query(
		`SELECT from_tag, to_tag, seen_at FROM history WHERE container_id = ? ORDER BY id DESC`, id)
	if err != nil {
		return nil, fmt.Errorf("store: history: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []HistoryEntry
	for rows.Next() {
		var e HistoryEntry
		var seenAt string
		if err := rows.Scan(&e.FromTag, &e.ToTag, &seenAt); err != nil {
			return nil, fmt.Errorf("store: scan history: %w", err)
		}
		e.SeenAt, _ = time.Parse(time.RFC3339, seenAt)
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: history iterate: %w", err)
	}
	return out, nil
}

// SetMeta stores a value that has to survive a restart, such as the time of
// the last scheduled auto-update run.
func (s *Store) SetMeta(key, value string) error {
	_, err := s.db.Exec(
		`INSERT INTO meta (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	if err != nil {
		return fmt.Errorf("store: set meta %q: %w", key, err)
	}
	return nil
}

// GetMeta returns the value for key, or "" when the key is absent.
func (s *Store) GetMeta(key string) (string, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM meta WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("store: get meta %q: %w", key, err)
	}
	return v, nil
}

// SetSourceOverride records the user's changelog source for a normalized image
// repo such as "lscr.io/linuxserver/radarr".
func (s *Store) SetSourceOverride(repo, source string) error {
	_, err := s.db.Exec(
		`INSERT INTO source_overrides (repo, source, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT(repo) DO UPDATE SET source = excluded.source, updated_at = excluded.updated_at`,
		repo, source, time.Now().Unix())
	if err != nil {
		return fmt.Errorf("store: set source override %q: %w", repo, err)
	}
	return nil
}

// Delete removes the status row for a container id.
func (s *Store) Delete(id string) error {
	if _, err := s.db.Exec(`DELETE FROM status WHERE container_id = ?`, id); err != nil {
		return fmt.Errorf("store: delete status %q: %w", id, err)
	}
	return nil
}

// DeleteSourceOverride removes any override for repo.
func (s *Store) DeleteSourceOverride(repo string) error {
	if _, err := s.db.Exec(`DELETE FROM source_overrides WHERE repo = ?`, repo); err != nil {
		return fmt.Errorf("store: delete source override %q: %w", repo, err)
	}
	return nil
}

// SourceOverrides returns all user overrides as a repo→source map.
func (s *Store) SourceOverrides() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT repo, source FROM source_overrides`)
	if err != nil {
		return nil, fmt.Errorf("store: list source overrides: %w", err)
	}
	defer func() { _ = rows.Close() }()
	m := map[string]string{}
	for rows.Next() {
		var repo, source string
		if err := rows.Scan(&repo, &source); err != nil {
			return nil, fmt.Errorf("store: scan source override: %w", err)
		}
		m[repo] = source
	}
	return m, rows.Err()
}

// SuppressUnmaintained silences the Unmaintained verdict for an image repo,
// whichever signal raised it.
func (s *Store) SuppressUnmaintained(repo string) error {
	_, err := s.db.Exec(
		`INSERT INTO unmaintained_suppressions (repo, updated_at) VALUES (?, ?)
		 ON CONFLICT(repo) DO UPDATE SET updated_at = excluded.updated_at`,
		repo, time.Now().Unix())
	if err != nil {
		return fmt.Errorf("store: suppress unmaintained %q: %w", repo, err)
	}
	return nil
}

// UnsuppressUnmaintained removes a suppression for repo.
func (s *Store) UnsuppressUnmaintained(repo string) error {
	if _, err := s.db.Exec(`DELETE FROM unmaintained_suppressions WHERE repo = ?`, repo); err != nil {
		return fmt.Errorf("store: unsuppress unmaintained %q: %w", repo, err)
	}
	return nil
}

// SuppressedUnmaintained returns the set of suppressed repos.
func (s *Store) SuppressedUnmaintained() (map[string]bool, error) {
	rows, err := s.db.Query(`SELECT repo FROM unmaintained_suppressions`)
	if err != nil {
		return nil, fmt.Errorf("store: list unmaintained suppressions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	m := map[string]bool{}
	for rows.Next() {
		var repo string
		if err := rows.Scan(&repo); err != nil {
			return nil, fmt.Errorf("store: scan unmaintained suppression: %w", err)
		}
		m[repo] = true
	}
	return m, rows.Err()
}

// LogAutoUpdate appends one auto-update action to the audit log.
func (s *Store) LogAutoUpdate(rec AutoUpdateRecord) error {
	succ := 0
	if rec.Success {
		succ = 1
	}
	_, err := s.db.Exec(
		`INSERT INTO autoupdate_log (name, from_ver, to_ver, level, success, err, at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		rec.Name, rec.FromVer, rec.ToVer, rec.Level, succ, rec.Err, rec.At)
	if err != nil {
		return fmt.Errorf("store: log auto-update: %w", err)
	}
	return nil
}

// AutoUpdateHistory returns up to limit recent auto-update actions, newest first.
func (s *Store) AutoUpdateHistory(limit int) ([]AutoUpdateRecord, error) {
	return s.autoUpdates(
		`SELECT id, name, from_ver, to_ver, level, success, err, at FROM autoupdate_log ORDER BY at DESC, id DESC LIMIT ?`, limit)
}

// AutoUpdatesAfter returns up to limit auto-update actions logged after the
// one with id after, oldest first. An after of 0 starts at the first.
func (s *Store) AutoUpdatesAfter(after int64, limit int) ([]AutoUpdateRecord, error) {
	return s.autoUpdates(
		`SELECT id, name, from_ver, to_ver, level, success, err, at FROM autoupdate_log WHERE id > ? ORDER BY id LIMIT ?`, after, limit)
}

// LatestAutoUpdates returns the last auto-update action of every container.
func (s *Store) LatestAutoUpdates() ([]AutoUpdateRecord, error) {
	return s.autoUpdates(
		`SELECT id, name, from_ver, to_ver, level, success, err, at FROM autoupdate_log
		 WHERE id IN (SELECT MAX(id) FROM autoupdate_log GROUP BY name) ORDER BY id`)
}

func (s *Store) autoUpdates(query string, args ...any) ([]AutoUpdateRecord, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: auto-updates: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []AutoUpdateRecord
	for rows.Next() {
		var r AutoUpdateRecord
		var succ int
		if err := rows.Scan(&r.ID, &r.Name, &r.FromVer, &r.ToVer, &r.Level, &succ, &r.Err, &r.At); err != nil {
			return nil, fmt.Errorf("store: scan auto-updates: %w", err)
		}
		r.Success = succ != 0
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: auto-updates iterate: %w", err)
	}
	return out, nil
}

// scanner is satisfied by both *sql.Row and *sql.Rows.
type scanner interface {
	Scan(dest ...any) error
}

func scanStatus(sc scanner) (model.UpdateStatus, error) {
	var (
		st                         model.UpdateStatus
		kind, risk                 string
		changelogJSON, vulnsJSON   string
		codeJSON                   string
		checkedAt                  string
		isLocal, managed           int64
		unmaintained, caDeprecated int64
		vulnRaised                 int64
	)
	err := sc.Scan(
		&st.Container.ID, &st.Container.Name, &st.Container.Repo, &st.Container.Image, &st.Container.Tag, &st.Container.Digest,
		&st.Container.PinnedDigest, &isLocal, &managed, &st.RunningVersion,
		&st.NewestTag, &st.NewestDigest, &kind, &risk, &st.RiskReason,
		&changelogJSON, &checkedAt, &st.Error,
		&unmaintained, &st.UnmaintainedReason, &caDeprecated, &st.CADeprecatedNote, &st.NewerVersion,
		&vulnsJSON, &st.Container.State, &vulnRaised, &codeJSON,
	)
	if err != nil {
		return model.UpdateStatus{}, err
	}
	st.Container.IsLocal = isLocal != 0
	st.Container.Managed = managed != 0
	st.Unmaintained = unmaintained != 0
	st.CADeprecated = caDeprecated != 0
	st.VulnRaised = vulnRaised != 0
	st.Kind = model.Kind(kind)
	st.Risk = model.RiskLevel(risk)
	if checkedAt != "" {
		st.CheckedAt, _ = time.Parse(time.RFC3339, checkedAt)
	}
	if changelogJSON != "" {
		var cl model.Changelog
		if err := json.Unmarshal([]byte(changelogJSON), &cl); err != nil {
			return model.UpdateStatus{}, fmt.Errorf("store: unmarshal changelog: %w", err)
		}
		st.Changelog = &cl
	}
	if codeJSON != "" {
		if err := json.Unmarshal([]byte(codeJSON), &st.RiskCode); err != nil {
			return model.UpdateStatus{}, fmt.Errorf("store: unmarshal reason: %w", err)
		}
	}
	if vulnsJSON != "" {
		var v model.Vulns
		if err := json.Unmarshal([]byte(vulnsJSON), &v); err != nil {
			return model.UpdateStatus{}, fmt.Errorf("store: unmarshal vulns: %w", err)
		}
		st.Vulns = &v
	}
	return st, nil
}
