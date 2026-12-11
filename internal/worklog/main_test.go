package worklog

import (
	"os"
	"testing"
	"time"
)

// TestMain runs the tests in UTC. The store keeps local wall clock time and
// the fixtures are written in UTC, so the two have to agree; tests that are
// about time zones set time.Local themselves.
func TestMain(m *testing.M) {
	time.Local = time.UTC
	os.Exit(m.Run())
}

// openStore opens a store in a fresh directory and closes it with the test.
func openStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}
