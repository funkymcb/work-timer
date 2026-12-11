package worklog

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// writeFile drops a file into dir the way an earlier version would have.
func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// All fixtures below are synthetic.
func TestOpenImportsTheJSONFilesOfEarlierVersions(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "2026-03-09.json", `{"date": "2026-03-09", "sessions": [
		{"start": "2026-03-09T08:00:00Z", "end": "2026-03-09T17:00:00Z",
		 "breaks": [{"start": "2026-03-09T12:00:00Z", "end": "2026-03-09T12:30:00Z"}]}]}`)
	writeFile(t, dir, "2026-03-10.json", `{"date": "2026-03-10", "sessions": [
		{"start": "2026-03-10T08:00:00Z", "end": "2026-03-10T12:00:00Z"},
		{"start": "2026-03-10T13:00:00Z"}]}`)
	writeFile(t, dir, "2026-03-11.json", `{"date": "2026-03-11"}`)
	writeFile(t, dir, "config.json", `{"weekly_hours": 37.5, "overtime_since": "2026-03-02",
		"overtime_used": [{"date": "2026-03-05", "hours": 8}, {"date": "2026-03-06", "hours": -2}],
		"days_off": ["2026-03-12", "2026-03-13"]}`)
	writeFile(t, dir, "week-2026-03-09.json", `{"start": "2026-03-09"}`)
	writeFile(t, dir, "notes.txt", "not ours")

	s, err := Open(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	imported := s.Imported()
	if imported.Days != 2 || imported.Files != 5 || imported.MoveErr != nil || len(imported.Misdated) != 0 {
		t.Errorf("imported = %+v, want 2 days from 5 files and nothing to report", imported)
	}

	days, err := s.Days("", "")
	if err != nil {
		t.Fatalf("days: %v", err)
	}
	if got, want := len(days), 2; got != want {
		t.Fatalf("days = %d, want %d - the empty day has nothing to store", got, want)
	}
	if got, want := days[0].Worked(at(23, 0)), 8*time.Hour+30*time.Minute; got != want {
		t.Errorf("worked on the 9th = %v, want %v", got, want)
	}
	if got, want := days[1].State(), Working; got != want {
		t.Errorf("state of the 10th = %v, want %v - its second session is still open", got, want)
	}

	config, err := s.Config()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if config.WeeklyHours != 37.5 || config.OvertimeSince != "2026-03-02" {
		t.Errorf("config = %+v, want 37.5 hours since 2026-03-02", config)
	}
	if got, want := config.Used(), 6*time.Hour; got != want {
		t.Errorf("used = %v, want %v - withdrawals are summed in order", got, want)
	}
	if got, want := config.DaysOff, []string{"2026-03-12", "2026-03-13"}; !slices.Equal(got, want) {
		t.Errorf("days off = %v, want %v", got, want)
	}

	// The JSON files are moved out of the way, anything else is left alone.
	left, _ := filepath.Glob(filepath.Join(dir, "*"))
	if got, want := names(left), []string{BackupDir, "notes.txt", DBFile}; !slices.Equal(got, want) {
		t.Errorf("data directory = %v, want %v", got, want)
	}
	backup, _ := filepath.Glob(filepath.Join(dir, BackupDir, "*.json"))
	if got, want := len(backup), 5; got != want {
		t.Errorf("backed up files = %d, want %d", got, want)
	}

	// Opening again finds the schema in place and imports nothing.
	s.Close()
	writeFile(t, dir, "2026-03-16.json", `{"date": "2026-03-16", "sessions": [{"start": "2026-03-16T08:00:00Z"}]}`)
	again, err := Open(dir)
	if err != nil {
		t.Fatalf("open again: %v", err)
	}
	defer again.Close()
	if got := again.Imported(); got.Files != 0 {
		t.Errorf("second open imported %+v, want nothing", got)
	}
}

func TestImportNamesDayFilesWithSessionsFromAnotherDate(t *testing.T) {
	dir := t.TempDir()
	// A file copied by hand whose timestamps still carry the day before.
	writeFile(t, dir, "2026-03-10.json", `{"date": "2026-03-10", "sessions": [
		{"start": "2026-03-09T08:00:00Z", "end": "2026-03-09T16:00:00Z"}]}`)
	writeFile(t, dir, "2026-03-11.json", `{"date": "2026-03-11", "sessions": [
		{"start": "2026-03-11T08:00:00Z", "end": "2026-03-11T16:00:00Z"}]}`)

	s, err := Open(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	if got, want := s.Imported().Misdated, []string{"2026-03-10.json"}; !slices.Equal(got, want) {
		t.Errorf("misdated = %v, want %v", got, want)
	}
	// The timestamp decides the day.
	days, err := s.Days("", "")
	if err != nil {
		t.Fatalf("days: %v", err)
	}
	if got, want := []string{days[0].Date, days[1].Date}, []string{"2026-03-09", "2026-03-11"}; !slices.Equal(got, want) {
		t.Errorf("days = %v, want %v", got, want)
	}
}

func TestAFailedImportLeavesTheFilesAndTriesAgain(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "2026-03-09.json", `{"date": "2026-03-09", "sessions": [{"start": "2026-03-09T08:00:00Z"}]}`)
	writeFile(t, dir, "2026-03-10.json", `{"sessions": [`)

	if s, err := Open(dir); err == nil {
		s.Close()
		t.Fatal("open succeeded on a broken day file, want an error")
	}
	if _, err := os.Stat(filepath.Join(dir, "2026-03-09.json")); err != nil {
		t.Errorf("a file was moved although the import failed: %v", err)
	}

	writeFile(t, dir, "2026-03-10.json", `{"date": "2026-03-10"}`)
	s, err := Open(dir)
	if err != nil {
		t.Fatalf("open after fixing the file: %v", err)
	}
	defer s.Close()
	days, err := s.Days("", "")
	if err != nil {
		t.Fatalf("days: %v", err)
	}
	if got, want := len(days), 1; got != want {
		t.Errorf("days = %d, want %d - the first attempt must not have left a half import", got, want)
	}
}

func TestTimestampsAreStoredAsLocalWallClockTime(t *testing.T) {
	defer func(old *time.Location) { time.Local = old }(time.Local)
	time.Local = time.FixedZone("CET", 3600)

	s := openStore(t)
	start := time.Date(2026, 3, 10, 8, 0, 0, 0, time.Local)
	day := NewDay(start)
	mustDo(t, day.Start(start))
	mustDo(t, day.Stop(start.Add(9*time.Hour+500*time.Millisecond)))
	mustDo(t, s.Save(day))

	var startAt, endAt string
	if err := s.db.QueryRow(`SELECT start_at, end_at FROM sessions`).Scan(&startAt, &endAt); err != nil {
		t.Fatal(err)
	}
	if startAt != "2026-03-10 08:00:00" || endAt != "2026-03-10 17:00:00" {
		t.Errorf("stored %q - %q, want local time to the second", startAt, endAt)
	}

	loaded, err := s.Load(start)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !loaded.FirstStart().Equal(start) {
		t.Errorf("first start = %v, want %v", loaded.FirstStart(), start)
	}
}

func TestRowsWrittenByHandAreNormalised(t *testing.T) {
	s := openStore(t)
	// What the README suggests for a day that was never logged.
	res, err := s.db.Exec(`INSERT INTO sessions (start_at, end_at) VALUES ('2026-03-09 08:00', '2026-03-09T17:15')`)
	if err != nil {
		t.Fatalf("insert session: %v", err)
	}
	id, _ := res.LastInsertId()
	if _, err := s.db.Exec(`INSERT INTO breaks (session_id, start_at, end_at) VALUES (?, '2026-03-09 12:00', '2026-03-09 12:45')`, id); err != nil {
		t.Fatalf("insert break: %v", err)
	}

	var startAt, endAt string
	mustDo(t, s.db.QueryRow(`SELECT start_at, end_at FROM sessions`).Scan(&startAt, &endAt))
	if startAt != "2026-03-09 08:00:00" || endAt != "2026-03-09 17:15:00" {
		t.Errorf("stored %q - %q, want them normalised", startAt, endAt)
	}

	day, err := s.Load(onDay(9, 0))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got, want := day.Worked(onDay(10, 0)), 8*time.Hour+30*time.Minute; got != want {
		t.Errorf("worked = %v, want %v", got, want)
	}

	var worked, breaks int
	mustDo(t, s.db.QueryRow(`SELECT worked_minutes, break_minutes FROM day_totals WHERE day = '2026-03-09'`).Scan(&worked, &breaks))
	if worked != 510 || breaks != 45 {
		t.Errorf("day_totals = %d worked, %d on breaks, want 510 and 45", worked, breaks)
	}
}

func TestRowsThatWouldCorruptTheLogAreRefused(t *testing.T) {
	s := openStore(t)
	for _, tc := range []struct{ name, start, end string }{
		{"a time zone offset", "2026-03-09T08:00:00+01:00", "2026-03-09 17:00"},
		{"a time without a date", "08:00", "2026-03-09 17:00"},
		{"not a time at all", "2026-03-09 8 am", "2026-03-09 17:00"},
		{"an end before the start", "2026-03-09 17:00", "2026-03-09 08:00"},
		{"an end that is not a time", "2026-03-09 08:00", "five"},
	} {
		if _, err := s.db.Exec(`INSERT INTO sessions (start_at, end_at) VALUES (?, ?)`, tc.start, tc.end); err == nil {
			t.Errorf("%s: insert succeeded, want it refused", tc.name)
		}
	}
	if _, err := s.db.Exec(`INSERT INTO days_off (date) VALUES ('2026-03-14')`); err == nil {
		t.Error("a Saturday was accepted as a day off")
	}
}

func TestSaveKeepsRowIDsAndDeletingASessionTakesItsBreaks(t *testing.T) {
	s := openStore(t)
	day := NewDay(at(8, 0))
	mustDo(t, day.Start(at(8, 0)))
	mustDo(t, day.Pause(at(12, 0)))
	mustDo(t, s.Save(day))

	var sessionID, breakID int64
	mustDo(t, s.db.QueryRow(`SELECT id FROM sessions`).Scan(&sessionID))
	mustDo(t, s.db.QueryRow(`SELECT id FROM breaks`).Scan(&breakID))

	// What a later command does: load, change, save.
	loaded, err := s.Load(at(12, 30))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	mustDo(t, loaded.Resume(at(12, 30)))
	mustDo(t, loaded.Stop(at(17, 0)))
	mustDo(t, s.Save(loaded))

	var sessions, breaks int
	var gotSession, gotBreak int64
	mustDo(t, s.db.QueryRow(`SELECT count(*), max(id) FROM sessions`).Scan(&sessions, &gotSession))
	mustDo(t, s.db.QueryRow(`SELECT count(*), max(id) FROM breaks`).Scan(&breaks, &gotBreak))
	if sessions != 1 || breaks != 1 || gotSession != sessionID || gotBreak != breakID {
		t.Errorf("rows after a second save: %d sessions (id %d), %d breaks (id %d), want the same single rows %d and %d",
			sessions, gotSession, breaks, gotBreak, sessionID, breakID)
	}

	if _, err := s.db.Exec(`DELETE FROM sessions WHERE id = ?`, sessionID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	mustDo(t, s.db.QueryRow(`SELECT count(*) FROM breaks`).Scan(&breaks))
	if breaks != 0 {
		t.Errorf("breaks = %d after deleting their session, want 0", breaks)
	}
}

func TestOpenRefusesADatabaseFromANewerVersion(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := s.db.Exec(`PRAGMA user_version = 99`); err != nil {
		t.Fatal(err)
	}
	s.Close()

	if s, err := Open(dir); err == nil {
		s.Close()
		t.Error("open succeeded on a newer schema, want an error")
	}
}

func names(paths []string) []string {
	var out []string
	for _, p := range paths {
		out = append(out, filepath.Base(p))
	}
	slices.Sort(out)
	return out
}
