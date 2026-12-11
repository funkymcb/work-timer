package worklog

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite" // registers the pure Go "sqlite" driver
)

// Store persists the work log in a single SQLite database. Weeks are not
// stored: they are the calendar weeks the recorded days fall in, and days are
// not stored either: they are the dates the sessions start on.
type Store struct {
	db   *sql.DB
	dir  string
	path string

	imported Import
}

// DBFile is the name of the database inside the data directory.
const DBFile = "worklog.db"

// BackupDir is where the JSON files of earlier versions are moved once they
// have been imported into the database.
const BackupDir = "json-backup"

// DefaultDir returns the directory the work log is stored in. It honours
// WORK_TIMER_DIR and XDG_DATA_HOME, defaulting to ~/kycnow/Documents/Workhours.
func DefaultDir() (string, error) {
	if dir := os.Getenv("WORK_TIMER_DIR"); dir != "" {
		return dir, nil
	}
	if dir := os.Getenv("XDG_DATA_HOME"); dir != "" {
		return filepath.Join(dir, "work-timer"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate home directory: %w", err)
	}
	return filepath.Join(home, "kycnow", "Documents", "Workhours"), nil
}

// DBPath is the path of the database inside dir.
func DBPath(dir string) string { return filepath.Join(dir, DBFile) }

// Open opens the database in dir, creating the directory and the database if
// needed. A new database takes over the JSON files earlier versions wrote into
// the same directory; see Imported.
func Open(dir string) (*Store, error) {
	if strings.ContainsRune(dir, '?') {
		return nil, fmt.Errorf("data directory %q: a '?' in the path is not supported", dir)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create data directory %s: %w", dir, err)
	}
	path := DBPath(dir)
	// Create the file up front so it never exists with looser permissions
	// than the work log should have.
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	f.Close()

	// Foreign keys make deleting a session take its breaks with it, the busy
	// timeout lets a tmux status refresh and a command overlap, and immediate
	// transactions take the write lock up front so two first runs cannot
	// both create the schema.
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	// One connection: the CLI does one thing at a time, and it keeps every
	// statement on the connection the pragmas above were applied to.
	db.SetMaxOpenConns(1)

	s := &Store{db: db, dir: dir, path: path}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Path returns the path of the database file.
func (s *Store) Path() string { return s.path }

// Import describes the JSON files a new database took over when it was
// created.
type Import struct {
	// Days is how many day files with work on them were imported.
	Days int
	// Files is how many JSON files were imported or, like the week files of
	// older versions, recognised as obsolete. They are moved into Backup.
	Files int
	// Backup is the directory the files were moved into.
	Backup string
	// MoveErr is set if the files were imported but could not all be moved
	// out of the way. The database is complete either way.
	MoveErr error
	// Misdated are the day files holding a session that starts on another
	// date, which earlier versions filed under the file's date regardless.
	// The database goes by the timestamp, so those hours now show up on the
	// date they carry; the names are worth checking by hand.
	Misdated []string
}

// Imported reports what Open took over from the JSON files of an earlier
// version. It is empty unless this Open created the database.
func (s *Store) Imported() Import { return s.imported }

// schemaVersion is stored in PRAGMA user_version.
const schemaVersion = 1

// schema is the whole database. Timestamps are local wall clock time written
// as 'YYYY-MM-DD HH:MM:SS', which keeps hand written queries simple. The
// triggers normalise whatever SQLite reads as a date and time, so
// '2026-12-10 08:00' is stored as '2026-12-10 08:00:00', and the checks
// reject anything with a time zone offset or without a date.
const schema = `
CREATE TABLE sessions (
	id       INTEGER PRIMARY KEY,
	start_at TEXT NOT NULL
		CHECK (start_at GLOB '????-??-??[ T]??:??*' AND length(start_at) <= 19
		       AND julianday(start_at) IS NOT NULL),
	end_at   TEXT
		CHECK (end_at IS NULL OR (end_at GLOB '????-??-??[ T]??:??*' AND length(end_at) <= 19
		       AND julianday(end_at) >= julianday(start_at)))
);
CREATE INDEX sessions_start_at ON sessions (start_at);

CREATE TABLE breaks (
	id         INTEGER PRIMARY KEY,
	session_id INTEGER NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
	start_at   TEXT NOT NULL
		CHECK (start_at GLOB '????-??-??[ T]??:??*' AND length(start_at) <= 19
		       AND julianday(start_at) IS NOT NULL),
	end_at     TEXT
		CHECK (end_at IS NULL OR (end_at GLOB '????-??-??[ T]??:??*' AND length(end_at) <= 19
		       AND julianday(end_at) >= julianday(start_at)))
);
CREATE INDEX breaks_session_id ON breaks (session_id);

CREATE TRIGGER sessions_normalise_insert AFTER INSERT ON sessions BEGIN
	UPDATE sessions SET start_at = datetime(NEW.start_at), end_at = datetime(NEW.end_at) WHERE id = NEW.id;
END;
CREATE TRIGGER sessions_normalise_update AFTER UPDATE OF start_at, end_at ON sessions BEGIN
	UPDATE sessions SET start_at = datetime(NEW.start_at), end_at = datetime(NEW.end_at) WHERE id = NEW.id;
END;
CREATE TRIGGER breaks_normalise_insert AFTER INSERT ON breaks BEGIN
	UPDATE breaks SET start_at = datetime(NEW.start_at), end_at = datetime(NEW.end_at) WHERE id = NEW.id;
END;
CREATE TRIGGER breaks_normalise_update AFTER UPDATE OF start_at, end_at ON breaks BEGIN
	UPDATE breaks SET start_at = datetime(NEW.start_at), end_at = datetime(NEW.end_at) WHERE id = NEW.id;
END;

CREATE TABLE settings (
	id             INTEGER PRIMARY KEY CHECK (id = 1),
	weekly_hours   REAL NOT NULL,
	overtime_since TEXT CHECK (overtime_since IS NULL OR overtime_since IS date(overtime_since))
);

CREATE TABLE overtime_used (
	id    INTEGER PRIMARY KEY,
	date  TEXT NOT NULL CHECK (date IS date(date)),
	hours REAL NOT NULL
);

CREATE TABLE days_off (
	date TEXT PRIMARY KEY CHECK (date IS date(date) AND strftime('%w', date) NOT IN ('0', '6'))
);

-- Read only convenience for queries by hand; the CLI does its own sums.
-- Running sessions and breaks are counted up to now.
CREATE VIEW day_totals AS
WITH break_seconds AS (
	SELECT session_id,
	       sum(unixepoch(coalesce(end_at, datetime('now', 'localtime'))) - unixepoch(start_at)) AS seconds
	FROM breaks
	GROUP BY session_id
)
SELECT date(s.start_at)                                         AS day,
       count(*)                                                 AS sessions,
       time(min(s.start_at))                                    AS first_start,
       CASE WHEN count(s.end_at) = count(*) THEN time(max(s.end_at)) END AS last_end,
       sum(unixepoch(coalesce(s.end_at, datetime('now', 'localtime'))) - unixepoch(s.start_at)
           - coalesce(b.seconds, 0)) / 60                       AS worked_minutes,
       sum(coalesce(b.seconds, 0)) / 60                         AS break_minutes
FROM sessions s
LEFT JOIN break_seconds b ON b.session_id = s.id
GROUP BY date(s.start_at);
`

// migrate creates the schema in a new database and imports the JSON files of
// earlier versions into it, all in one transaction, so a failed import leaves
// an empty database that the next run tries again.
func (s *Store) migrate() error {
	var version int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("read schema version of %s: %w", s.path, err)
	}
	if version == schemaVersion {
		return nil
	}
	if version > schemaVersion {
		return fmt.Errorf("%s was written by a newer version of work (schema %d, this one knows %d)", s.path, version, schemaVersion)
	}

	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	// Another process may have created the schema while this one waited
	// for the write lock.
	if err := tx.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("read schema version of %s: %w", s.path, err)
	}
	if version == schemaVersion {
		return nil
	}
	if _, err := tx.Exec(schema); err != nil {
		return fmt.Errorf("create schema: %w", err)
	}
	imported, files, err := importJSON(tx, s.dir)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
		return fmt.Errorf("set schema version: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	if len(files) > 0 {
		imported.Files = len(files)
		imported.Backup = filepath.Join(s.dir, BackupDir)
		imported.MoveErr = moveInto(imported.Backup, files)
		s.imported = imported
	}
	return nil
}

// importJSON reads the day files and config.json earlier versions wrote into
// dir and stores them through tx. It returns what it found together with every
// file it took over, the week files of even older versions included.
func importJSON(tx *sql.Tx, dir string) (imported Import, files []string, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Import{}, nil, fmt.Errorf("read data directory %s: %w", dir, err)
	}
	for _, entry := range entries {
		name := entry.Name()
		path := filepath.Join(dir, name)
		if entry.IsDir() || !strings.HasSuffix(name, ".json") {
			continue
		}
		switch {
		case name == "config.json":
			config := DefaultConfig()
			if err := readJSON(path, &config); err != nil {
				return Import{}, nil, err
			}
			if err := saveConfig(tx, config); err != nil {
				return Import{}, nil, fmt.Errorf("import %s: %w", name, err)
			}
		case strings.HasPrefix(name, "week-"):
			// Weeks are no longer recorded; nothing to import.
		default:
			date, ok := dayFileDate(name)
			if !ok {
				continue
			}
			var day Day
			if err := readJSON(path, &day); err != nil {
				return Import{}, nil, err
			}
			day.Date = date
			if err := saveDay(tx, &day); err != nil {
				return Import{}, nil, fmt.Errorf("import %s: %w", name, err)
			}
			if day.Started() {
				imported.Days++
			}
			for _, session := range day.Sessions {
				if session.Start.In(time.Local).Format(DateLayout) != date {
					imported.Misdated = append(imported.Misdated, name)
					break
				}
			}
		}
		files = append(files, path)
	}
	return imported, files, nil
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

// dayFileDate returns the date encoded in a day file name of earlier versions.
func dayFileDate(name string) (string, bool) {
	base, ok := strings.CutSuffix(name, ".json")
	if !ok || parseDate(base).IsZero() {
		return "", false
	}
	return base, true
}

// moveInto moves files into dir, creating it. It carries on past a file that
// cannot be moved and reports the first failure.
func moveInto(dir string, files []string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	var first error
	for _, file := range files {
		target := filepath.Join(dir, filepath.Base(file))
		if _, err := os.Stat(target); err == nil {
			if first == nil {
				first = fmt.Errorf("move %s: %s already exists", file, target)
			}
			continue
		}
		if err := os.Rename(file, target); err != nil && first == nil {
			first = fmt.Errorf("move %s: %w", file, err)
		}
	}
	return first
}

// timestampLayout is how times are written to the database: local wall clock
// time to the second.
const timestampLayout = "2006-01-02 15:04:05"

func formatTimestamp(t time.Time) string { return t.In(time.Local).Format(timestampLayout) }

func formatOptional(t *time.Time) any {
	if t == nil {
		return nil
	}
	return formatTimestamp(*t)
}

func parseTimestamp(s string) (time.Time, error) {
	t, err := time.ParseInLocation(timestampLayout, s, time.Local)
	if err != nil {
		return time.Time{}, fmt.Errorf("timestamp %q is not written as YYYY-MM-DD HH:MM:SS", s)
	}
	return t, nil
}

func parseOptional(s sql.NullString) (*time.Time, error) {
	if !s.Valid {
		return nil, nil
	}
	t, err := parseTimestamp(s.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// nullID turns the zero id of an entry that was never saved into NULL, which
// makes SQLite assign a new one.
func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// dayRange returns the bounds of the start_at values that fall on the dates
// from to to, both included. Empty dates leave that end open. Comparing the
// timestamps as strings works because they are all written the same way.
func dayRange(from, to string) (lower, upper string) {
	lower, upper = from, "9999"
	if to != "" {
		upper = parseDate(to).AddDate(0, 0, 1).Format(DateLayout)
	}
	return lower, upper
}

// Load reads the day for the calendar date of t. A day without anything
// recorded on it is returned empty, not as an error.
func (s *Store) Load(t time.Time) (*Day, error) {
	date := t.Format(DateLayout)
	days, err := s.Days(date, date)
	if err != nil {
		return nil, err
	}
	if len(days) == 0 {
		return NewDay(t), nil
	}
	return days[0], nil
}

// Current returns the day the commands should act on. That is normally today,
// but if today is idle and yesterday's session is still running (a shift that
// crossed midnight), yesterday's day is returned instead.
func (s *Store) Current(now time.Time) (*Day, error) {
	today, err := s.Load(now)
	if err != nil {
		return nil, err
	}
	if today.Started() {
		return today, nil
	}
	yesterday, err := s.Load(now.AddDate(0, 0, -1))
	if err != nil {
		return nil, err
	}
	if yesterday.State() != Idle {
		return yesterday, nil
	}
	return today, nil
}

// Save writes the day in one transaction. Sessions and breaks keep their ids,
// so rows looked up by hand stay where they were.
func (s *Store) Save(day *Day) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	if err := saveDay(tx, day); err != nil {
		return fmt.Errorf("save %s: %w", day.Date, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("save %s: %w", day.Date, err)
	}
	return nil
}

// saveDay makes the rows of the day match it: sessions and breaks are
// inserted or updated by id, and whatever else is stored on that date is
// removed.
func saveDay(tx *sql.Tx, day *Day) error {
	var sessionIDs []int64
	for i := range day.Sessions {
		session := &day.Sessions[i]
		err := tx.QueryRow(`
			INSERT INTO sessions (id, start_at, end_at) VALUES (?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET start_at = excluded.start_at, end_at = excluded.end_at
			RETURNING id`,
			nullID(session.id), formatTimestamp(session.Start), formatOptional(session.End),
		).Scan(&session.id)
		if err != nil {
			return fmt.Errorf("write session: %w", err)
		}
		sessionIDs = append(sessionIDs, session.id)

		var breakIDs []int64
		for j := range session.Breaks {
			b := &session.Breaks[j]
			err := tx.QueryRow(`
				INSERT INTO breaks (id, session_id, start_at, end_at) VALUES (?, ?, ?, ?)
				ON CONFLICT (id) DO UPDATE SET session_id = excluded.session_id,
					start_at = excluded.start_at, end_at = excluded.end_at
				RETURNING id`,
				nullID(b.id), session.id, formatTimestamp(b.Start), formatOptional(b.End),
			).Scan(&b.id)
			if err != nil {
				return fmt.Errorf("write break: %w", err)
			}
			breakIDs = append(breakIDs, b.id)
		}
		if _, err := tx.Exec(`DELETE FROM breaks WHERE session_id = ? AND id NOT IN (SELECT value FROM json_each(?))`,
			session.id, idList(breakIDs)); err != nil {
			return fmt.Errorf("remove breaks: %w", err)
		}
	}

	lower, upper := dayRange(day.Date, day.Date)
	if _, err := tx.Exec(`DELETE FROM sessions WHERE start_at >= ? AND start_at < ? AND id NOT IN (SELECT value FROM json_each(?))`,
		lower, upper, idList(sessionIDs)); err != nil {
		return fmt.Errorf("remove sessions: %w", err)
	}
	return nil
}

// idList encodes ids as a JSON array for json_each.
func idList(ids []int64) string {
	data, _ := json.Marshal(append([]int64{}, ids...))
	return string(data)
}

// Days returns every started day whose date lies between from and to
// inclusive, in chronological order. An empty from or to leaves that end open.
func (s *Store) Days(from, to string) ([]*Day, error) {
	lower, upper := dayRange(from, to)

	rows, err := s.db.Query(`
		SELECT id, start_at, end_at FROM sessions
		WHERE start_at >= ? AND start_at < ?
		ORDER BY start_at, id`, lower, upper)
	if err != nil {
		return nil, fmt.Errorf("read sessions: %w", err)
	}
	var (
		days     []*Day
		sessions = map[int64]*Session{}
	)
	for rows.Next() {
		var (
			session Session
			start   string
			end     sql.NullString
		)
		if err := rows.Scan(&session.id, &start, &end); err != nil {
			rows.Close()
			return nil, fmt.Errorf("read sessions: %w", err)
		}
		if session.Start, err = parseTimestamp(start); err == nil {
			session.End, err = parseOptional(end)
		}
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("session %d: %w", session.id, err)
		}
		date := start[:len(DateLayout)]
		if n := len(days); n == 0 || days[n-1].Date != date {
			days = append(days, &Day{Date: date})
		}
		day := days[len(days)-1]
		day.Sessions = append(day.Sessions, session)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read sessions: %w", err)
	}
	if len(days) == 0 {
		return nil, nil
	}
	// The pointers are taken once every day is complete, since appending
	// moves the sessions around.
	for _, day := range days {
		for i := range day.Sessions {
			sessions[day.Sessions[i].id] = &day.Sessions[i]
		}
	}

	rows, err = s.db.Query(`
		SELECT b.id, b.session_id, b.start_at, b.end_at FROM breaks b
		JOIN sessions s ON s.id = b.session_id
		WHERE s.start_at >= ? AND s.start_at < ?
		ORDER BY b.start_at, b.id`, lower, upper)
	if err != nil {
		return nil, fmt.Errorf("read breaks: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			b         Interval
			sessionID int64
			start     string
			end       sql.NullString
		)
		if err := rows.Scan(&b.id, &sessionID, &start, &end); err != nil {
			return nil, fmt.Errorf("read breaks: %w", err)
		}
		if b.Start, err = parseTimestamp(start); err == nil {
			b.End, err = parseOptional(end)
		}
		if err != nil {
			return nil, fmt.Errorf("break %d: %w", b.id, err)
		}
		session := sessions[sessionID]
		session.Breaks = append(session.Breaks, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read breaks: %w", err)
	}
	return days, nil
}

// Report loads the days of a calendar week and totals them up.
func (s *Store) Report(week Week, now time.Time) (WeekReport, error) {
	days, err := s.Days(week.Start, week.End)
	if err != nil {
		return WeekReport{}, err
	}
	return NewWeekReport(week, days, now), nil
}

// CurrentWeek reports the calendar week t falls in.
func (s *Store) CurrentWeek(now time.Time) (WeekReport, error) {
	return s.Report(WeekOf(now), now)
}

// History returns a report per calendar week that has days on record, oldest
// first. The ISO since and until dates limit it to the days between them, both
// included; either may be empty for no limit on that end. A week reaching past
// either one is reported with the days that are left of it.
func (s *Store) History(now time.Time, since, until string) ([]WeekReport, error) {
	days, err := s.Days(since, until)
	if err != nil {
		return nil, err
	}

	// Days arrive in chronological order, so a day either belongs to the week
	// the one before it did or opens the next one.
	var reports []WeekReport
	for _, day := range days {
		week := WeekOf(day.CalendarDate())
		if n := len(reports); n > 0 && reports[n-1].Week == week {
			reports[n-1].Days = append(reports[n-1].Days, day)
			continue
		}
		reports = append(reports, WeekReport{Week: week, Days: []*Day{day}})
	}
	for i, r := range reports {
		reports[i] = NewWeekReport(r.Week, r.Days, now)
	}
	return reports, nil
}

// Config reads the settings. A work log that was never configured runs on the
// defaults rather than failing.
func (s *Store) Config() (Config, error) {
	config := DefaultConfig()
	var since sql.NullString
	err := s.db.QueryRow(`SELECT weekly_hours, overtime_since FROM settings WHERE id = 1`).
		Scan(&config.WeeklyHours, &since)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Config{}, fmt.Errorf("read settings: %w", err)
	}
	config.OvertimeSince = since.String

	rows, err := s.db.Query(`SELECT date, hours FROM overtime_used ORDER BY id`)
	if err != nil {
		return Config{}, fmt.Errorf("read overtime used: %w", err)
	}
	for rows.Next() {
		var used UsedUp
		if err := rows.Scan(&used.Date, &used.Hours); err != nil {
			rows.Close()
			return Config{}, fmt.Errorf("read overtime used: %w", err)
		}
		config.OvertimeUsed = append(config.OvertimeUsed, used)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Config{}, fmt.Errorf("read overtime used: %w", err)
	}

	rows, err = s.db.Query(`SELECT date FROM days_off ORDER BY date`)
	if err != nil {
		return Config{}, fmt.Errorf("read days off: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var date string
		if err := rows.Scan(&date); err != nil {
			return Config{}, fmt.Errorf("read days off: %w", err)
		}
		config.DaysOff = append(config.DaysOff, date)
	}
	if err := rows.Err(); err != nil {
		return Config{}, fmt.Errorf("read days off: %w", err)
	}
	return config, nil
}

// SaveConfig writes the settings in one transaction.
func (s *Store) SaveConfig(config Config) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	if err := saveConfig(tx, config); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	return nil
}

func saveConfig(tx *sql.Tx, config Config) error {
	var since any
	if config.OvertimeSince != "" {
		since = config.OvertimeSince
	}
	if _, err := tx.Exec(`
		INSERT INTO settings (id, weekly_hours, overtime_since) VALUES (1, ?, ?)
		ON CONFLICT (id) DO UPDATE SET weekly_hours = excluded.weekly_hours, overtime_since = excluded.overtime_since`,
		config.WeeklyHours, since); err != nil {
		return fmt.Errorf("write settings: %w", err)
	}

	if _, err := tx.Exec(`DELETE FROM overtime_used`); err != nil {
		return fmt.Errorf("write overtime used: %w", err)
	}
	for _, used := range config.OvertimeUsed {
		if _, err := tx.Exec(`INSERT INTO overtime_used (date, hours) VALUES (?, ?)`, used.Date, used.Hours); err != nil {
			return fmt.Errorf("write overtime used on %s: %w", used.Date, err)
		}
	}

	if _, err := tx.Exec(`DELETE FROM days_off`); err != nil {
		return fmt.Errorf("write days off: %w", err)
	}
	for _, date := range config.DaysOff {
		if _, err := tx.Exec(`INSERT INTO days_off (date) VALUES (?)`, date); err != nil {
			return fmt.Errorf("write day off %s: %w", date, err)
		}
	}
	return nil
}

// Overtime totals the hours worked against the hours owed, a contracted week
// less its days off for every finished week that has anything on record, less
// whatever has been taken out of the balance.
//
// The week that is running is left out: it is only ever part worked, so
// counting it would show the whole of it as owed on a Monday morning and walk
// the balance back up over the week. `work status` reports it on its own line
// instead, and it joins the balance once it is over.
//
// Weeks with nothing logged at all are left out too: they are the holidays,
// the sick days and the stretch before this tool was picked up, none of which
// are hours that went missing. A week that is only half logged is still
// measured against the whole contracted week, so a day off inside a working
// week does read as a shortfall until it is recorded as one.
func (s *Store) Overtime(config Config, now time.Time) (OvertimeReport, error) {
	// Up to the Sunday before the week that is running.
	until := WeekOf(now).StartDate().AddDate(0, 0, -1).Format(DateLayout)
	weeks, err := s.History(now, config.OvertimeSince, until)
	if err != nil {
		return OvertimeReport{}, err
	}

	report := OvertimeReport{
		Since: config.OvertimeSince,
		Weeks: len(weeks),
		Used:  config.Used(),
	}
	for _, week := range weeks {
		report.Worked += week.Worked
		report.Target += config.TargetFor(week.Week)
		report.DaysOff += len(config.DaysOffIn(week.Week))
	}
	if len(weeks) > 0 {
		report.First, report.Last = weeks[0].Week, weeks[len(weeks)-1].Week
	}
	return report, nil
}

// gapLookback is how far back GapBefore looks for the last day on record.
// Coming back from a longer absence than this is not worth being reminded of.
const gapLookback = 31

// Gap is the stretch between the last day on record and the day being started.
type Gap struct {
	// Since is the last day that has anything recorded on it.
	Since time.Time
	// Weekdays are the days in between, weekends left out, that have nothing
	// recorded on them: the ones that were presumably worked but never logged.
	Weekdays []time.Time
}

// Empty reports whether nothing was skipped, which is also what a first ever
// day looks like.
func (g Gap) Empty() bool { return len(g.Weekdays) == 0 }

// GapBefore returns the weekdays between the last day on record and t, both
// excluded, that have nothing recorded on them. Anything already recorded on
// t itself is the day being started, not a gap.
func (s *Store) GapBefore(t time.Time) (Gap, error) {
	today := t.Format(DateLayout)
	days, err := s.Days(t.AddDate(0, 0, -gapLookback).Format(DateLayout), today)
	if err != nil {
		return Gap{}, err
	}
	for len(days) > 0 && days[len(days)-1].Date >= today {
		days = days[:len(days)-1]
	}
	if len(days) == 0 {
		return Gap{}, nil
	}

	gap := Gap{Since: days[len(days)-1].CalendarDate()}
	for day := gap.Since.AddDate(0, 0, 1); day.Format(DateLayout) < today; day = day.AddDate(0, 0, 1) {
		if !IsWeekend(day) {
			gap.Weekdays = append(gap.Weekdays, day)
		}
	}
	return gap, nil
}
