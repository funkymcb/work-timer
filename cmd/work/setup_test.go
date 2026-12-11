package main

import (
	"os"
	"testing"
	"time"

	"github.com/funkymcb/work-timer/internal/worklog"
)

// TestMain runs the tests in UTC, the zone the fixtures are written in, so a
// time read back from the store prints the same as the one that went in.
func TestMain(m *testing.M) {
	time.Local = time.UTC
	os.Exit(m.Run())
}

// openStore opens a store in a fresh directory and closes it with the test.
func openStore(t *testing.T) *worklog.Store {
	t.Helper()
	s, err := worklog.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}
