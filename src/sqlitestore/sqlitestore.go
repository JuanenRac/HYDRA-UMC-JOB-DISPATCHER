// HYDRA-UMC-JOB-DISPATCHER - sqlitestore package
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
//
// The real dispatcher.Store implementation: SQLite via modernc.org/sqlite
// (pure Go, no CGO) - this ecosystem cross-compiles this binary for the
// CM5 (arm64 Linux) from Windows/other dev machines, and a CGO-based
// driver (e.g. mattn/go-sqlite3) would need a matching C cross-toolchain
// for every target instead of `GOOS=linux GOARCH=arm64 go build` alone.
// One real file on disk (or ":memory:" for tests) is the whole
// deployment story - no separate database server/container to run
// alongside this one process.
package sqlitestore

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/JuanenRac/HYDRA-UMC-JOB-DISPATCHER/src/dispatcher"
)

// Store is a dispatcher.Store backed by one real SQLite database.
type Store struct {
	db *sql.DB
	// fastJobs, when set, lets the commits that carry jobs skip the fsync as the heartbeats do (see SetDurableJobs).
	fastJobs bool
	// durable counts the commits that were forced to disk.
	durable int
}

// SetDurableJobs chooses whether a commit that carries a job, a stop acknowledgement or the hold waits until it is on disk
// (the default). Off, a power cut can lose the last assignments, and a job already handed to a robot can be given out again.
func (s *Store) SetDurableJobs(durable bool) { s.fastJobs = !durable }

// durably runs write with synchronous=FULL and goes back to NORMAL, so only what must survive a power cut pays for the fsync.
func (s *Store) durably(write func() error) error {
	if s.fastJobs {
		return write()
	}
	if _, err := s.db.Exec("PRAGMA synchronous = FULL"); err != nil {
		return fmt.Errorf("asking for a durable commit: %w", err)
	}
	s.durable++
	err := write()
	if _, restore := s.db.Exec("PRAGMA synchronous = NORMAL"); restore != nil && err == nil {
		return fmt.Errorf("after a durable commit: %w", restore)
	}
	return err
}

// Open creates (if needed) and migrates a real SQLite database at path,
// returning a ready-to-use Store. path may be ":memory:" for a real,
// private, non-persistent database - useful for tests that want the
// real SQL code path without a real file on disk.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("opening sqlite database %q: %w", path, err)
	}
	// This engine's own Engine already serializes every mutation behind
	// one mutex - one real DB connection is enough, and avoids SQLite's
	// own well-known "database is locked" error under concurrent writers
	// that a connection pool would otherwise invite.
	db.SetMaxOpenConns(1)

	if path != ":memory:" && !strings.HasPrefix(path, "file::memory:") {
		// WAL: a commit appends to a log instead of rewriting the journal, and with
		// synchronous=NORMAL it does not wait for a second fsync (a power cut can lose the last
		// commits, never corrupt the file) - what an SD card or eMMC needs; busy_timeout makes a
		// second process (a backup tool) wait instead of failing at once.
		for _, pragma := range []string{"PRAGMA journal_mode = WAL", "PRAGMA synchronous = NORMAL", "PRAGMA busy_timeout = 5000"} {
			if _, err := db.Exec(pragma); err != nil {
				db.Close()
				return nil, fmt.Errorf("configuring sqlite database %q: %w", path, err)
			}
		}
	}

	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrating sqlite database %q: %w", path, err)
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrating sqlite database %q: %w", path, err)
	}
	return &Store{db: db}, nil
}

// Close releases the underlying database connection.
func (s *Store) Close() error {
	return s.db.Close()
}

const schema = `
CREATE TABLE IF NOT EXISTS jobs (
	id             TEXT PRIMARY KEY,
	priority       INTEGER NOT NULL,
	required_tool  TEXT NOT NULL,
	depends_on     TEXT NOT NULL, -- JSON array of job IDs
	status         TEXT NOT NULL,
	assigned_robot TEXT NOT NULL,
	dedup_key      TEXT NOT NULL,
	seq            INTEGER NOT NULL,
	location       TEXT NOT NULL DEFAULT '',
	submitted_at_ms INTEGER NOT NULL DEFAULT 0,
	assigned_at_ms  INTEGER NOT NULL DEFAULT 0,
	completed_at_ms INTEGER NOT NULL DEFAULT 0,
	attempt         INTEGER NOT NULL DEFAULT 0,
	archived_at_ms  INTEGER NOT NULL DEFAULT 0, -- 0 = in the live queue; otherwise when the job was archived (see ArchiveJobs)
	expected_robot  TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS robots (
	id        TEXT PRIMARY KEY,
	location  TEXT NOT NULL,
	tool      TEXT NOT NULL,
	available INTEGER NOT NULL,
	load      INTEGER NOT NULL,
	last_heartbeat_ns INTEGER NOT NULL DEFAULT 0,
	stop_capable     INTEGER NOT NULL DEFAULT 0,
	self_unavailable INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS stop_acks (
	job_id   TEXT NOT NULL,
	attempt  INTEGER NOT NULL,
	robot_id TEXT NOT NULL,
	at_ms    INTEGER NOT NULL,
	PRIMARY KEY (job_id, attempt)
);
CREATE TABLE IF NOT EXISTS settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
`

// migrations bring a database created by an older version up to the current schema: CREATE TABLE
// IF NOT EXISTS leaves an existing table alone, so a column added later has to be added here.
var migrations = []struct{ table, column, ddl string }{
	{"jobs", "location", "ALTER TABLE jobs ADD COLUMN location TEXT NOT NULL DEFAULT ''"},
	{"robots", "last_heartbeat_ns", "ALTER TABLE robots ADD COLUMN last_heartbeat_ns INTEGER NOT NULL DEFAULT 0"},
	{"jobs", "submitted_at_ms", "ALTER TABLE jobs ADD COLUMN submitted_at_ms INTEGER NOT NULL DEFAULT 0"},
	{"jobs", "assigned_at_ms", "ALTER TABLE jobs ADD COLUMN assigned_at_ms INTEGER NOT NULL DEFAULT 0"},
	{"jobs", "completed_at_ms", "ALTER TABLE jobs ADD COLUMN completed_at_ms INTEGER NOT NULL DEFAULT 0"},
	{"jobs", "attempt", "ALTER TABLE jobs ADD COLUMN attempt INTEGER NOT NULL DEFAULT 0"},
	{"jobs", "archived_at_ms", "ALTER TABLE jobs ADD COLUMN archived_at_ms INTEGER NOT NULL DEFAULT 0"},
	{"jobs", "expected_robot", "ALTER TABLE jobs ADD COLUMN expected_robot TEXT NOT NULL DEFAULT ''"},
	{"robots", "stop_capable", "ALTER TABLE robots ADD COLUMN stop_capable INTEGER NOT NULL DEFAULT 0"},
	{"robots", "self_unavailable", "ALTER TABLE robots ADD COLUMN self_unavailable INTEGER NOT NULL DEFAULT 0"},
}

func migrate(db *sql.DB) error {
	for _, m := range migrations {
		rows, err := db.Query("PRAGMA table_info(" + m.table + ")")
		if err != nil {
			return fmt.Errorf("reading the columns of %s: %w", m.table, err)
		}
		found := false
		for rows.Next() {
			var (
				cid        int
				name, kind string
				notNull    int
				defaultVal sql.NullString
				pk         int
			)
			if err := rows.Scan(&cid, &name, &kind, &notNull, &defaultVal, &pk); err != nil {
				rows.Close()
				return fmt.Errorf("reading a column of %s: %w", m.table, err)
			}
			if name == m.column {
				found = true
			}
		}
		rows.Close()
		if !found {
			if _, err := db.Exec(m.ddl); err != nil {
				return fmt.Errorf("adding %s.%s: %w", m.table, m.column, err)
			}
		}
	}
	return nil
}

// execer is what SaveJob and SaveRobot need: a *sql.DB for a single write, a *sql.Tx inside SaveBatch.
type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

// SaveJob implements dispatcher.Store.
func (s *Store) SaveJob(record dispatcher.JobRecord) error {
	if err := s.durably(func() error { return saveJob(s.db, record) }); err != nil {
		return fmt.Errorf("storing job %q: %w", record.ID, err)
	}
	return nil
}

// SaveRobot implements dispatcher.Store.
func (s *Store) SaveRobot(r dispatcher.Robot) error {
	return saveRobot(s.db, r)
}

// SaveBatch implements dispatcher.BatchStore: every robot and job is written in ONE transaction,
// so a crash or an error leaves either all of them or none.
func (s *Store) SaveBatch(jobs []dispatcher.JobRecord, robots []dispatcher.Robot) error {
	if len(jobs) > 0 {
		return s.durably(func() error { return s.saveBatch(jobs, robots) })
	}
	return s.saveBatch(jobs, robots)
}

func (s *Store) saveBatch(jobs []dispatcher.JobRecord, robots []dispatcher.Robot) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("starting a transaction: %w", err)
	}
	for _, r := range robots {
		if err := saveRobot(tx, r); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	for _, j := range jobs {
		if err := saveJob(tx, j); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing %d jobs and %d robots: %w", len(jobs), len(robots), err)
	}
	return nil
}

// DeleteRobot implements dispatcher.RobotDeleter.
func (s *Store) DeleteRobot(id string) error {
	if _, err := s.db.Exec(`DELETE FROM robots WHERE id = ?`, id); err != nil {
		return fmt.Errorf("deleting robot %q: %w", id, err)
	}
	return nil
}

func saveJob(db execer, record dispatcher.JobRecord) error {
	dependsOnJSON, err := json.Marshal(record.DependsOn)
	if err != nil {
		return fmt.Errorf("encoding DependsOn for job %q: %w", record.ID, err)
	}
	// an archived job keeps its row: a new job that reuses its id must not overwrite the history
	if _, err := db.Exec(`UPDATE jobs SET id = id || '~' || archived_at_ms, dedup_key = '' WHERE id = ? AND archived_at_ms > 0`, record.ID); err != nil {
		return fmt.Errorf("keeping the archived job %q: %w", record.ID, err)
	}
	_, err = db.Exec(
		`INSERT INTO jobs (id, priority, required_tool, depends_on, status, assigned_robot, dedup_key, seq, location,
			submitted_at_ms, assigned_at_ms, completed_at_ms, attempt, expected_robot)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
			priority = excluded.priority,
			required_tool = excluded.required_tool,
			depends_on = excluded.depends_on,
			status = excluded.status,
			assigned_robot = excluded.assigned_robot,
			dedup_key = excluded.dedup_key,
			seq = excluded.seq,
			location = excluded.location,
			submitted_at_ms = excluded.submitted_at_ms,
			assigned_at_ms = excluded.assigned_at_ms,
			completed_at_ms = excluded.completed_at_ms,
			attempt = excluded.attempt,
			expected_robot = excluded.expected_robot,
			archived_at_ms = 0`,
		record.ID, record.Priority, record.RequiredTool, string(dependsOnJSON), string(record.Status), record.AssignedRobot, record.DedupKey, record.Seq, record.Location,
		record.SubmittedAtMs, record.AssignedAtMs, record.CompletedAtMs, record.Attempt, record.ExpectedRobot,
	)
	if err != nil {
		return fmt.Errorf("saving job %q: %w", record.ID, err)
	}
	return nil
}

func saveRobot(db execer, r dispatcher.Robot) error {
	available := 0
	if r.Available {
		available = 1
	}
	_, err := db.Exec(
		`INSERT INTO robots (id, location, tool, available, load, last_heartbeat_ns, stop_capable, self_unavailable)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
			location = excluded.location,
			tool = excluded.tool,
			available = excluded.available,
			load = excluded.load,
			last_heartbeat_ns = excluded.last_heartbeat_ns,
			stop_capable = excluded.stop_capable,
			self_unavailable = excluded.self_unavailable`,
		r.ID, r.Location, r.Tool, available, r.Load, heartbeatNanos(r.LastHeartbeat), r.StopCapable, r.SelfReportedUnavailable,
	)
	if err != nil {
		return fmt.Errorf("saving robot %q: %w", r.ID, err)
	}
	return nil
}

// LoadAll implements dispatcher.Store.
func (s *Store) LoadAll() ([]dispatcher.JobRecord, []dispatcher.Robot, error) {
	jobs, err := s.loadJobs()
	if err != nil {
		return nil, nil, err
	}
	robots, err := s.loadRobots()
	if err != nil {
		return nil, nil, err
	}
	return jobs, robots, nil
}

func (s *Store) loadJobs() ([]dispatcher.JobRecord, error) {
	rows, err := s.db.Query(`SELECT id, priority, required_tool, depends_on, status, assigned_robot, dedup_key, seq, location,
		submitted_at_ms, assigned_at_ms, completed_at_ms, attempt, expected_robot FROM jobs WHERE archived_at_ms = 0`)
	if err != nil {
		return nil, fmt.Errorf("loading jobs: %w", err)
	}
	defer rows.Close()
	return scanJobs(rows)
}

// scanJobs reads the rows of a query that selects the columns of a job in the order loadJobs does.
func scanJobs(rows *sql.Rows) ([]dispatcher.JobRecord, error) {
	var records []dispatcher.JobRecord
	for rows.Next() {
		var (
			record        dispatcher.JobRecord
			dependsOnJSON string
			status        string
		)
		if err := rows.Scan(&record.ID, &record.Priority, &record.RequiredTool, &dependsOnJSON, &status, &record.AssignedRobot, &record.DedupKey, &record.Seq, &record.Location,
			&record.SubmittedAtMs, &record.AssignedAtMs, &record.CompletedAtMs, &record.Attempt, &record.ExpectedRobot); err != nil {
			return nil, fmt.Errorf("scanning job row: %w", err)
		}
		if err := json.Unmarshal([]byte(dependsOnJSON), &record.DependsOn); err != nil {
			return nil, fmt.Errorf("decoding DependsOn for job %q: %w", record.ID, err)
		}
		record.Status = dispatcher.JobStatus(status)
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading jobs: %w", err)
	}
	return records, nil
}

func (s *Store) loadRobots() ([]dispatcher.Robot, error) {
	rows, err := s.db.Query(`SELECT id, location, tool, available, load, last_heartbeat_ns, stop_capable, self_unavailable FROM robots`)
	if err != nil {
		return nil, fmt.Errorf("loading robots: %w", err)
	}
	defer rows.Close()

	var robots []dispatcher.Robot
	for rows.Next() {
		var (
			r         dispatcher.Robot
			available int
			heartbeat int64
		)
		if err := rows.Scan(&r.ID, &r.Location, &r.Tool, &available, &r.Load, &heartbeat, &r.StopCapable, &r.SelfReportedUnavailable); err != nil {
			return nil, fmt.Errorf("scanning robot row: %w", err)
		}
		r.Available = available != 0
		if heartbeat != 0 {
			r.LastHeartbeat = time.Unix(0, heartbeat)
		}
		robots = append(robots, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading robots: %w", err)
	}
	return robots, nil
}

// heartbeatNanos is the storable form of a heartbeat time: 0 for "never" (the zero time).
func heartbeatNanos(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixNano()
}

var (
	_ dispatcher.Store        = (*Store)(nil)
	_ dispatcher.BatchStore   = (*Store)(nil)
	_ dispatcher.RobotDeleter = (*Store)(nil)
)

// ArchiveJobs implements dispatcher.ArchiveStore: the jobs are marked archived at atMs in one transaction. They stay in the database,
// are not loaded back into the queue at the next start and are read with LoadArchived. An id that is not in the database, or that is
// archived already, is left as it is.
func (s *Store) ArchiveJobs(ids []string, atMs int64) error {
	if len(ids) == 0 {
		return nil
	}
	if atMs <= 0 {
		return fmt.Errorf("archiving jobs: the time of the archive must be positive")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("archiving jobs: %w", err)
	}
	for _, id := range ids {
		if _, err := tx.Exec(`UPDATE jobs SET archived_at_ms = ? WHERE id = ? AND archived_at_ms = 0`, atMs, id); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("archiving job %q: %w", id, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("archiving jobs: %w", err)
	}
	return nil
}

// LoadArchived implements dispatcher.ArchiveStore: the archived jobs, oldest finished first, skipping offset and returning at most
// limit (0 = all), and how many are archived in total.
func (s *Store) LoadArchived(offset, limit int) ([]dispatcher.JobRecord, int, error) {
	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM jobs WHERE archived_at_ms > 0`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting archived jobs: %w", err)
	}
	if offset < 0 {
		offset = 0
	}
	sqlLimit := -1 // SQLite: a negative LIMIT means no limit
	if limit > 0 {
		sqlLimit = limit
	}
	rows, err := s.db.Query(`SELECT id, priority, required_tool, depends_on, status, assigned_robot, dedup_key, seq, location,
		submitted_at_ms, assigned_at_ms, completed_at_ms, attempt, expected_robot FROM jobs WHERE archived_at_ms > 0
		ORDER BY completed_at_ms, seq LIMIT ? OFFSET ?`, sqlLimit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("loading archived jobs: %w", err)
	}
	defer rows.Close()
	records, err := scanJobs(rows)
	if err != nil {
		return nil, 0, err
	}
	return records, total, nil
}

// SaveStopAck implements dispatcher.StopAckStore: one acknowledgement per job and attempt.
func (s *Store) SaveStopAck(a dispatcher.StopAckRecord) error {
	if err := s.durably(func() error {
		_, err := s.db.Exec(`INSERT INTO stop_acks (job_id, attempt, robot_id, at_ms) VALUES (?, ?, ?, ?)
		ON CONFLICT(job_id, attempt) DO UPDATE SET robot_id = excluded.robot_id, at_ms = excluded.at_ms`,
			a.JobID, a.Attempt, a.RobotID, a.AtMs)
		return err
	}); err != nil {
		return fmt.Errorf("saving the stop acknowledgement of job %q: %w", a.JobID, err)
	}
	return nil
}

// SaveHold implements dispatcher.HoldStore.
func (s *Store) SaveHold(held bool) error {
	value := "0"
	if held {
		value = "1"
	}
	if err := s.durably(func() error {
		_, err := s.db.Exec(`INSERT INTO settings (key, value) VALUES ('hold', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, value)
		return err
	}); err != nil {
		return fmt.Errorf("saving the hold: %w", err)
	}
	return nil
}

// LoadHold implements dispatcher.HoldStore: a store that never saw a hold holds nothing.
func (s *Store) LoadHold() (bool, error) {
	var value string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = 'hold'`).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading the hold: %w", err)
	}
	return value == "1", nil
}

// LoadStopAcks implements dispatcher.StopAckStore.
func (s *Store) LoadStopAcks() ([]dispatcher.StopAckRecord, error) {
	rows, err := s.db.Query(`SELECT job_id, attempt, robot_id, at_ms FROM stop_acks ORDER BY job_id, attempt`)
	if err != nil {
		return nil, fmt.Errorf("reading the stop acknowledgements: %w", err)
	}
	defer rows.Close()
	out := []dispatcher.StopAckRecord{}
	for rows.Next() {
		var a dispatcher.StopAckRecord
		if err := rows.Scan(&a.JobID, &a.Attempt, &a.RobotID, &a.AtMs); err != nil {
			return nil, fmt.Errorf("reading a stop acknowledgement: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
