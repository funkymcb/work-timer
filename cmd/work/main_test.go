package main

import (
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/funkymcb/work-timer/internal/worklog"
)

func at(hour, min int) time.Time {
	return time.Date(2026, 3, 10, hour, min, 0, 0, time.UTC)
}

func TestTmuxStatus(t *testing.T) {
	tests := []struct {
		name  string
		build func() *worklog.Day
		now   time.Time
		want  string
	}{
		{
			name:  "not started says so instead of leaving the segment blank",
			build: func() *worklog.Day { return worklog.NewDay(at(8, 0)) },
			now:   at(9, 0),
			want:  "⏹ 󰒲",
		},
		{
			name: "working shows play and net worked time",
			build: func() *worklog.Day {
				d := worklog.NewDay(at(8, 0))
				d.Start(at(8, 12))
				return d
			},
			now:  at(12, 30),
			want: "▶ 4h18m",
		},
		{
			name: "on break shows pause and the length of this break",
			build: func() *worklog.Day {
				d := worklog.NewDay(at(8, 0))
				d.Start(at(8, 12))
				d.Pause(at(12, 30))
				return d
			},
			now:  at(12, 42),
			want: "⏸ 12m",
		},
		{
			name: "stopped shows stop and the day total",
			build: func() *worklog.Day {
				d := worklog.NewDay(at(8, 0))
				d.Start(at(8, 12))
				d.Pause(at(12, 30))
				d.Resume(at(13, 12))
				d.Stop(at(17, 30))
				return d
			},
			now:  at(19, 0),
			want: "⏹ 8h36m",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tmuxStatus(tc.build(), tc.now); got != tc.want {
				t.Errorf("tmuxStatus() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseAt(t *testing.T) {
	now := at(14, 30)
	tests := []struct {
		name    string
		value   string
		want    time.Time
		wantErr bool
	}{
		{name: "earlier today", value: "13:07", want: at(13, 7)},
		{name: "seconds are allowed", value: "13:07:45", want: at(13, 7).Add(45 * time.Second)},
		{name: "now itself", value: "14:30", want: now},
		// A time that has not come round yet today can only mean yesterday,
		// which is what a shift across midnight needs.
		{name: "later today means yesterday", value: "23:50", want: at(23, 50).AddDate(0, 0, -1)},
		{name: "not a time", value: "lunch", wantErr: true},
		{name: "no colon", value: "1307", wantErr: true},
		{name: "not on the clock", value: "25:00", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseAt(tc.value, now)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parseAt(%q) = %v, want an error", tc.value, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseAt(%q): %v", tc.value, err)
			}
			if !got.Equal(tc.want) {
				t.Errorf("parseAt(%q) = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}

func TestParseAtFlag(t *testing.T) {
	now := at(14, 30)

	got, err := parseAtFlag("resume", nil, now, io.Discard)
	if err != nil {
		t.Fatalf("without --at: %v", err)
	}
	if !got.Equal(now) {
		t.Errorf("without --at = %v, want now %v", got, now)
	}

	got, err = parseAtFlag("resume", []string{"--at", "13:07"}, now, io.Discard)
	if err != nil {
		t.Fatalf("with --at: %v", err)
	}
	if want := at(13, 7); !got.Equal(want) {
		t.Errorf("with --at = %v, want %v", got, want)
	}

	if _, err := parseAtFlag("resume", []string{"13:07"}, now, io.Discard); err == nil {
		t.Error("a bare time argument was accepted, want an error pointing at --at")
	}
}

func TestTimeRange(t *testing.T) {
	end := at(17, 24)
	nextDay := at(1, 30).AddDate(0, 0, 1)

	tests := []struct {
		name  string
		start time.Time
		end   *time.Time
		want  string
	}{
		{"finished", at(8, 12), &end, "08:12 - 17:24"},
		{"still running", at(8, 12), nil, "08:12 - open"},
		{"over midnight", at(21, 0), &nextDay, "21:00 - 01:30+1d"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := timeRange(tc.start, tc.end); got != tc.want {
				t.Errorf("timeRange() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseDate(t *testing.T) {
	oct1 := time.Date(2024, 10, 1, 0, 0, 0, 0, time.Local)

	tests := []struct {
		name    string
		value   string
		want    time.Time
		wantErr bool
	}{
		{name: "iso", value: "2024-10-01", want: oct1},
		{name: "iso without padding", value: "2024-10-1", want: oct1},
		{name: "day first with dots", value: "01.10.2024", want: oct1},
		{name: "day first, short year", value: "01.10.24", want: oct1},
		{name: "day first without padding", value: "1.10.2024", want: oct1},
		{name: "month first with slashes", value: "10/01/2024", want: oct1},
		{name: "month first, short year", value: "10/1/24", want: oct1},
		{name: "year first with slashes", value: "2024/10/01", want: oct1},
		// A four digit year must never be read as a day or a month.
		{name: "year first is not day first", value: "2024/10/1", want: oct1},
		{name: "no date at all", value: "october", wantErr: true},
		{name: "not a day of that month", value: "31.02.2024", wantErr: true},
		{name: "month out of range", value: "01.13.2024", wantErr: true},
		{name: "empty", value: "", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseDate("since", tc.value)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parseDate(%q) = %v, want an error", tc.value, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseDate(%q): %v", tc.value, err)
			}
			if !got.Equal(tc.want) {
				t.Errorf("parseDate(%q) = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}

func TestHistoryListsEverythingOnRecord(t *testing.T) {
	store := worklog.NewStore(t.TempDir())
	// It is Wednesday evening; work is still running from the afternoon.
	now := at(19, 30).AddDate(0, 0, 1)

	// The Sunday before, which falls in the week before this one.
	sunday := worklog.NewDay(at(10, 0).AddDate(0, 0, -2))
	mustDo(t, sunday.Start(at(10, 0).AddDate(0, 0, -2)))
	mustDo(t, sunday.Stop(at(12, 10).AddDate(0, 0, -2)))
	mustDo(t, store.Save(sunday))

	// Tuesday: one session with a break in it.
	tue := worklog.NewDay(at(8, 0))
	mustDo(t, tue.Start(at(8, 0)))
	mustDo(t, tue.Pause(at(12, 0)))
	mustDo(t, tue.Resume(at(12, 30)))
	mustDo(t, tue.Stop(at(17, 0)))
	mustDo(t, store.Save(tue))

	// Wednesday: a morning session, then an evening one that is still open.
	wed := worklog.NewDay(at(8, 0).AddDate(0, 0, 1))
	mustDo(t, wed.Start(at(8, 0).AddDate(0, 0, 1)))
	mustDo(t, wed.Stop(at(12, 0).AddDate(0, 0, 1)))
	mustDo(t, wed.Start(at(18, 0).AddDate(0, 0, 1)))
	mustDo(t, store.Save(wed))

	var out strings.Builder
	if err := history(store, now, &out, nil); err != nil {
		t.Fatalf("history: %v", err)
	}

	want := strings.Join([]string{
		"⏹ Week Mon 02 - Sun 08 Mar · 0 of 5 weekdays + 1 weekend day",
		"",
		"  Day          │ Entry              │   Worked │  Breaks",
		"  ─────────────┼────────────────────┼──────────┼────────",
		"  Sun 08 Mar   │ ▶ 10:00 - 12:10    │   2h 10m │      0m",
		"  ─────────────┼────────────────────┼──────────┼────────",
		"  Total        │                    │   2h 10m │      0m",
		"  Average      │                    │   2h 10m │",
		"",
		"▶ Week Mon 09 - Sun 15 Mar · 2 of 5 weekdays",
		"",
		"  Day          │ Entry              │   Worked │  Breaks",
		"  ─────────────┼────────────────────┼──────────┼────────",
		"  Tue 10 Mar   │ ▶ 08:00 - 17:00    │   8h 30m │     30m",
		"               │ ⏸ 12:00 - 12:30    │          │",
		"  Wed 11 Mar   │ ▶ 08:00 - 12:00    │   5h 30m │      0m   ▶ now",
		"               │ ▶ 18:00 - open     │          │",
		"  ─────────────┼────────────────────┼──────────┼────────",
		"  Total        │                    │  14h 00m │     30m",
		"  Average      │                    │   7h 00m │",
		"",
		"All time · 2 weeks · 3 working days · 16h 10m worked · 30m on breaks",
		"",
	}, "\n")

	if got := out.String(); got != want {
		t.Errorf("history output:\n%s\nwant:\n%s", got, want)
	}
}

func TestHistorySinceMarksAWeekItCutsThrough(t *testing.T) {
	store := worklog.NewStore(t.TempDir())
	now := at(19, 0).AddDate(0, 0, 1)

	for _, offset := range []int{0, 1} {
		d := worklog.NewDay(at(8, 0).AddDate(0, 0, offset))
		mustDo(t, d.Start(at(8, 0).AddDate(0, 0, offset)))
		mustDo(t, d.Stop(at(16, 0).AddDate(0, 0, offset)))
		mustDo(t, store.Save(d))
	}
	// Cutting into the week hides its first day, so the header has to say
	// that the days and totals below cover only part of it.
	var cut strings.Builder
	if err := history(store, now, &cut, []string{"--since", "11.03.2026"}); err != nil {
		t.Fatalf("history: %v", err)
	}
	want := "▶ Week Mon 09 - Sun 15 Mar · 1 of 5 weekdays · from Wed 11 Mar on\n"
	if !strings.HasPrefix(cut.String(), want) {
		t.Errorf("history starts with:\n%s\nwant it to start with:\n%s", cut.String(), want)
	}

	// A cutoff on the Monday the week starts on leaves it whole, and unmarked,
	// even though nothing was logged that day.
	var whole strings.Builder
	if err := history(store, now, &whole, []string{"--since", "09.03.2026"}); err != nil {
		t.Fatalf("history: %v", err)
	}
	if strings.Contains(whole.String(), " on\n") {
		t.Errorf("a week that is shown in full is marked as cut:\n%s", whole.String())
	}
}

func mustDo(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCompactAndDuration(t *testing.T) {
	tests := []struct {
		in           time.Duration
		wantDuration string
		wantCompact  string
	}{
		{0, "0m", "0m"},
		{45 * time.Second, "0m", "0m"},
		{12 * time.Minute, "12m", "12m"},
		{time.Hour + 5*time.Minute, "1h 05m", "1h05m"},
		{8*time.Hour + 36*time.Minute + 59*time.Second, "8h 36m", "8h36m"},
		{-time.Hour, "0m", "0m"},
	}

	for _, tc := range tests {
		if got := duration(tc.in); got != tc.wantDuration {
			t.Errorf("duration(%v) = %q, want %q", tc.in, got, tc.wantDuration)
		}
		if got := compact(tc.in); got != tc.wantCompact {
			t.Errorf("compact(%v) = %q, want %q", tc.in, got, tc.wantCompact)
		}
	}
}

func TestStartPointsOutTheDaysThatWereSkipped(t *testing.T) {
	// at() sits on Tuesday 10 March 2026; the Friday before is the 6th.
	friday := at(8, 0).AddDate(0, 0, -4)

	tests := []struct {
		name   string
		logged []time.Time
		start  time.Time
		want   string
	}{
		{
			name:   "back on tuesday with no monday",
			logged: []time.Time{friday},
			start:  at(8, 0),
			want:   "  Nothing logged on Mon 09 Mar.\n",
		},
		{
			// The weekend is not a gap, so nothing is said.
			name:   "straight from friday to monday",
			logged: []time.Time{friday},
			start:  at(8, 0).AddDate(0, 0, -1),
			want:   "",
		},
		{
			name:   "two days off",
			logged: []time.Time{friday},
			start:  at(8, 0).AddDate(0, 0, 1),
			want:   "  Nothing logged on Mon 09 Mar and Tue 10 Mar.\n",
		},
		{
			name:   "a longer absence is summarised",
			logged: []time.Time{friday},
			start:  at(8, 0).AddDate(0, 0, 7),
			want:   "  Nothing logged on the 6 weekdays since Fri 06 Mar.\n",
		},
		{
			name:   "nothing on record yet",
			logged: nil,
			start:  at(8, 0),
			want:   "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := worklog.NewStore(t.TempDir())
			for _, when := range tc.logged {
				d := worklog.NewDay(when)
				mustDo(t, d.Start(when))
				mustDo(t, d.Stop(when.Add(8*time.Hour)))
				mustDo(t, store.Save(d))
			}

			var out strings.Builder
			if err := start(store, tc.start, tc.start, &out); err != nil {
				t.Fatalf("start: %v", err)
			}

			got := out.String()
			if tc.want == "" {
				if strings.Contains(got, "Nothing logged") {
					t.Errorf("start said something about a gap:\n%s", got)
				}
				return
			}
			if !strings.HasSuffix(got, tc.want) {
				t.Errorf("start printed:\n%s\nwant it to end with:\n%s", got, tc.want)
			}
		})
	}
}

func TestStartStaysQuietOnASecondSessionOfTheSameDay(t *testing.T) {
	store := worklog.NewStore(t.TempDir())
	friday := at(8, 0).AddDate(0, 0, -4)
	d := worklog.NewDay(friday)
	mustDo(t, d.Start(friday))
	mustDo(t, d.Stop(friday.Add(8*time.Hour)))
	mustDo(t, store.Save(d))

	// The morning session reports the skipped Monday.
	var morning strings.Builder
	mustDo(t, start(store, at(8, 0), at(8, 0), &morning))
	if !strings.Contains(morning.String(), "Nothing logged on Mon 09 Mar.") {
		t.Fatalf("the first session said nothing about the gap:\n%s", morning.String())
	}
	mustDo(t, mutateStop(store, at(12, 0)))

	// Picking the day back up in the evening does not repeat it.
	var evening strings.Builder
	mustDo(t, start(store, at(18, 0), at(18, 0), &evening))
	if strings.Contains(evening.String(), "Nothing logged") {
		t.Errorf("the second session repeated the gap:\n%s", evening.String())
	}
}

func TestStartOnABreakPointsAtResume(t *testing.T) {
	tests := []struct {
		name   string
		pause  bool
		want   string
		unwant string
	}{
		{
			name:   "while working",
			want:   "work has already been started (since 08:00, 4h 00m worked so far)",
			unwant: "work resume",
		},
		{
			name:  "while on a break",
			pause: true,
			want:  "work has already been started (since 08:00, 3h 30m worked so far) and you are on a break since 11:30 - run `work resume`",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := worklog.NewStore(t.TempDir())
			mustDo(t, start(store, at(8, 0), at(8, 0), io.Discard))
			if tc.pause {
				mustDo(t, mutatePause(store, at(11, 30)))
			}

			err := start(store, at(12, 0), at(12, 0), io.Discard)
			if err == nil {
				t.Fatal("start on a running day did not fail")
			}
			if got := err.Error(); got != tc.want {
				t.Errorf("start said:\n%s\nwant:\n%s", got, tc.want)
			}
			if tc.unwant != "" && strings.Contains(err.Error(), tc.unwant) {
				t.Errorf("start suggested %q while working:\n%s", tc.unwant, err)
			}
		})
	}
}

// mutateStop ends the running day, for tests that need a second session.
func mutateStop(store *worklog.Store, at time.Time) error {
	_, err := mutate(store, at, at, io.Discard, (*worklog.Day).Stop, reportStop)
	return err
}

// mutatePause starts a break, for tests that need the timer paused.
func mutatePause(store *worklog.Store, at time.Time) error {
	_, err := mutate(store, at, at, io.Discard, (*worklog.Day).Pause, reportPause)
	return err
}

func TestTargetAndBalance(t *testing.T) {
	tests := []struct {
		in          time.Duration
		wantTarget  string
		wantBalance string
	}{
		{40 * time.Hour, "40h", "+40h 00m"},
		{37*time.Hour + 30*time.Minute, "37h 30m", "+37h 30m"},
		{0, "0h", "0m"},
		{-3 * time.Hour, "0h", "-3h 00m"},
		{-(2*time.Hour + 30*time.Minute + 20*time.Second), "0h", "-2h 30m"},
		{45 * time.Second, "0h", "0m"},
	}

	for _, tc := range tests {
		if got := target(tc.in); got != tc.wantTarget {
			t.Errorf("target(%v) = %q, want %q", tc.in, got, tc.wantTarget)
		}
		if got := balance(tc.in); got != tc.wantBalance {
			t.Errorf("balance(%v) = %q, want %q", tc.in, got, tc.wantBalance)
		}
	}
}

// workedDay records a finished day of the given length, starting at 08:00 the
// given number of days off the Tuesday the other tests sit on.
func workedDay(t *testing.T, store *worklog.Store, offset, hours int) {
	t.Helper()
	day := worklog.NewDay(at(8, 0).AddDate(0, 0, offset))
	mustDo(t, day.Start(at(8, 0).AddDate(0, 0, offset)))
	mustDo(t, day.Stop(at(8+hours, 0).AddDate(0, 0, offset)))
	mustDo(t, store.Save(day))
}

func TestStatusMeasuresTheWeekAgainstTheContractedHours(t *testing.T) {
	store := worklog.NewStore(t.TempDir())
	workedDay(t, store, -5, 8) // Thursday of the week before
	workedDay(t, store, -1, 8) // Monday
	workedDay(t, store, 0, 8)  // Tuesday, the day being reported

	var out strings.Builder
	if err := status(store, at(17, 0), &out, nil); err != nil {
		t.Fatalf("status: %v", err)
	}

	// The 16 hours of the week that is running are on their own line and not
	// in the balance, which is the finished week before it: 8 of 40 hours.
	want := strings.Join([]string{
		"⏹ Done at 16:00 · 8h 00m worked · 0m on breaks",
		"  This week: 16h 00m / 40h over 2 of 5 weekdays (Mon 09 - Sun 15 Mar)",
		"  Overtime:  -32h 00m over 1 week",
		"",
	}, "\n")

	if got := out.String(); got != want {
		t.Errorf("status output:\n%s\nwant:\n%s", got, want)
	}
}

func TestStatusLeavesOutABalanceWithNoFinishedWeekBehindIt(t *testing.T) {
	store := worklog.NewStore(t.TempDir())
	workedDay(t, store, 0, 8) // the only day on record, in the week that runs

	var out strings.Builder
	if err := status(store, at(17, 0), &out, nil); err != nil {
		t.Fatalf("status: %v", err)
	}

	if got := out.String(); strings.Contains(got, "Overtime") {
		t.Errorf("status output:\n%s\nwant no overtime line while the first week is still running", got)
	}
}

func TestStatusOvertimeFollowsTheContractedHours(t *testing.T) {
	store := worklog.NewStore(t.TempDir())
	for _, offset := range []int{-1, 0, 1, 2, 3} { // Monday to Friday, 8h each
		workedDay(t, store, offset, 8)
	}
	mustDo(t, store.SaveConfig(worklog.Config{WeeklyHours: 37.5}))

	var out strings.Builder
	if err := status(store, at(17, 0).AddDate(0, 0, 7), &out, nil); err != nil {
		t.Fatalf("status: %v", err)
	}

	want := "  Overtime:  +2h 30m over 1 week\n"
	if got := out.String(); !strings.Contains(got, want) {
		t.Errorf("status output:\n%s\nwant a line %q", got, want)
	}
}

func TestOvertimeReportsWhatTheBalanceIsMadeOf(t *testing.T) {
	store := worklog.NewStore(t.TempDir())
	workedDay(t, store, -5, 8) // Thursday of the week before
	workedDay(t, store, -4, 8) // Friday of the week before
	workedDay(t, store, 0, 8)  // Tuesday of the week that is running

	var out strings.Builder
	if err := overtime(store, at(17, 0), &out, nil); err != nil {
		t.Fatalf("overtime: %v", err)
	}

	want := strings.Join([]string{
		"Overtime: -24h 00m over 1 week (Mon 02 Mar - Sun 08 Mar)",
		"  Worked:      16h 00m",
		"  Contracted:  40h 00m   at 40h per week",
		"  The week that is running does not count yet.",
		"",
	}, "\n")

	if got := out.String(); got != want {
		t.Errorf("overtime output:\n%s\nwant:\n%s", got, want)
	}
}

func TestOvertimeUseUpTakesHoursOutOfTheBalance(t *testing.T) {
	store := worklog.NewStore(t.TempDir())
	workedDay(t, store, -5, 8)
	workedDay(t, store, -4, 8)

	var out strings.Builder
	if err := overtime(store, at(17, 0), &out, []string{"--use-up", "8"}); err != nil {
		t.Fatalf("overtime: %v", err)
	}

	want := strings.Join([]string{
		"Used up 8h 00m of overtime.",
		"Overtime: -32h 00m over 1 week (Mon 02 Mar - Sun 08 Mar)",
		"  Worked:      16h 00m",
		"  Contracted:  40h 00m   at 40h per week",
		"  Used up:      8h 00m   taken out of the balance",
		"  The week that is running does not count yet.",
		"",
	}, "\n")

	if got := out.String(); got != want {
		t.Errorf("overtime output:\n%s\nwant:\n%s", got, want)
	}

	// The withdrawal is on record, dated the day it was made.
	config, err := store.Config()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if got, want := config.OvertimeUsed, []worklog.UsedUp{{Date: "2026-03-10", Hours: 8}}; len(got) != 1 || got[0] != want[0] {
		t.Errorf("withdrawals = %+v, want %+v", got, want)
	}
}

func TestOvertimeUseUpTakesANegativeToPutHoursBack(t *testing.T) {
	store := worklog.NewStore(t.TempDir())
	workedDay(t, store, -5, 8)

	var out strings.Builder
	mustDo(t, overtime(store, at(17, 0), &out, []string{"--use-up", "8"}))
	out.Reset()
	mustDo(t, overtime(store, at(17, 0), &out, []string{"--use-up", "-8"}))

	if got, want := out.String(), "Put 8h 00m back into the balance.\n"; !strings.HasPrefix(got, want) {
		t.Errorf("overtime output:\n%s\nwant it to open with %q", got, want)
	}
	if got := out.String(); strings.Contains(got, "Used up") {
		t.Errorf("overtime output:\n%s\nwant no withdrawal left once it is undone", got)
	}
}

func TestOvertimeResetCountsAgainFromThisWeek(t *testing.T) {
	store := worklog.NewStore(t.TempDir())
	workedDay(t, store, -5, 8) // Thursday of the week before
	workedDay(t, store, 0, 8)  // Tuesday of this one

	var out strings.Builder
	mustDo(t, overtime(store, at(17, 0), &out, []string{"--use-up", "2"}))
	out.Reset()

	if err := overtime(store, at(17, 0), &out, []string{"--reset"}); err != nil {
		t.Fatalf("overtime: %v", err)
	}

	want := strings.Join([]string{
		"Overtime reset. Counting again from Mon 09 Mar.",
		"Overtime: 0m over no finished week (since Mon 09 Mar)",
		"  Nothing counts until the week that is running is over.",
		"",
	}, "\n")

	if got := out.String(); got != want {
		t.Errorf("overtime output:\n%s\nwant:\n%s", got, want)
	}

	config, err := store.Config()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if got, want := config.OvertimeSince, "2026-03-09"; got != want {
		t.Errorf("overtime since = %q, want %q - the reset has to outlive the command", got, want)
	}
	if config.OvertimeUsed != nil {
		t.Errorf("withdrawals = %+v, want none after a reset", config.OvertimeUsed)
	}
}

func TestOvertimeRefusesToResetAndUseUpAtOnce(t *testing.T) {
	store := worklog.NewStore(t.TempDir())
	var out strings.Builder
	if err := overtime(store, at(17, 0), &out, []string{"--reset", "--use-up", "8"}); err == nil {
		t.Error("overtime() = nil, want an error - a reset already zeroes the balance")
	}
}

func TestHoursShowsAndSetsTheContractedWeek(t *testing.T) {
	store := worklog.NewStore(t.TempDir())

	var out strings.Builder
	mustDo(t, contract(store, &out, nil))
	if got, want := out.String(), "Contracted hours: 40h per week\n"; got != want {
		t.Errorf("contract() = %q, want %q", got, want)
	}

	out.Reset()
	mustDo(t, contract(store, &out, []string{"37.5"}))
	if got, want := out.String(), "Contracted hours set to 37h 30m per week.\n"; got != want {
		t.Errorf("contract(37.5) = %q, want %q", got, want)
	}

	out.Reset()
	mustDo(t, contract(store, &out, nil))
	if got, want := out.String(), "Contracted hours: 37h 30m per week\n"; got != want {
		t.Errorf("contract() after setting = %q, want %q", got, want)
	}
}

func TestParseWeeklyHours(t *testing.T) {
	tests := []struct {
		value   string
		want    float64
		wantErr bool
	}{
		{value: "40", want: 40},
		{value: "37.5", want: 37.5},
		{value: "35h", want: 35},
		{value: "0", wantErr: true},
		{value: "-8", wantErr: true},
		{value: "200", wantErr: true},
		{value: "", wantErr: true},
		{value: "part time", wantErr: true},
	}

	for _, tc := range tests {
		got, err := parseWeeklyHours(tc.value)
		if (err != nil) != tc.wantErr {
			t.Errorf("parseWeeklyHours(%q) error = %v, want error %v", tc.value, err, tc.wantErr)
			continue
		}
		if err == nil && got != tc.want {
			t.Errorf("parseWeeklyHours(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}
}

func TestParseUsedHours(t *testing.T) {
	tests := []struct {
		value   string
		want    float64
		wantErr bool
	}{
		{value: "8", want: 8},
		{value: "7.5", want: 7.5},
		{value: "4h", want: 4},
		{value: "-8", want: -8}, // puts hours back
		{value: "0", wantErr: true},
		{value: "200", wantErr: true},
		{value: "", wantErr: true},
		{value: "a day", wantErr: true},
	}

	for _, tc := range tests {
		got, err := parseUsedHours(tc.value)
		if (err != nil) != tc.wantErr {
			t.Errorf("parseUsedHours(%q) error = %v, want error %v", tc.value, err, tc.wantErr)
			continue
		}
		if err == nil && got != tc.want {
			t.Errorf("parseUsedHours(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}
}

func TestOffRecordsDaysTheBalanceDoesNotOwe(t *testing.T) {
	store := worklog.NewStore(t.TempDir())
	for _, offset := range []int{-8, -7, -6} { // Monday to Wednesday the week before
		workedDay(t, store, offset, 8)
	}

	var out strings.Builder
	if err := daysOff(store, &out, []string{"05.03.2026", "2026-03-06"}); err != nil {
		t.Fatalf("off: %v", err)
	}
	if got, want := out.String(), "Off on Thu 05 Mar 2026 and Fri 06 Mar 2026.\n"; got != want {
		t.Errorf("off output = %q, want %q", got, want)
	}

	out.Reset()
	mustDo(t, overtime(store, at(17, 0), &out, nil))
	want := strings.Join([]string{
		"Overtime: 0m over 1 week (Mon 02 Mar - Sun 08 Mar)",
		"  Worked:      24h 00m",
		"  Contracted:  24h 00m   at 40h per week, less 2 days off",
		"  The week that is running does not count yet.",
		"",
	}, "\n")
	if got := out.String(); got != want {
		t.Errorf("overtime output:\n%s\nwant:\n%s", got, want)
	}

	out.Reset()
	mustDo(t, daysOff(store, &out, []string{"05.03.2026"}))
	if got, want := out.String(), "Already a day off: Thu 05 Mar 2026.\n"; got != want {
		t.Errorf("off output = %q, want %q", got, want)
	}

	out.Reset()
	mustDo(t, daysOff(store, &out, nil))
	want = "Days off: 2\n  Thu 05 Mar 2026\n  Fri 06 Mar 2026\n"
	if got := out.String(); got != want {
		t.Errorf("off listing:\n%s\nwant:\n%s", got, want)
	}
}

func TestOffRemoveTakesADayBack(t *testing.T) {
	store := worklog.NewStore(t.TempDir())
	var out strings.Builder
	mustDo(t, daysOff(store, &out, []string{"05.03.2026"}))

	out.Reset()
	mustDo(t, daysOff(store, &out, []string{"--remove", "05.03.2026", "06.03.2026"}))
	want := "No longer off on Thu 05 Mar 2026.\nNot a day off: Fri 06 Mar 2026.\n"
	if got := out.String(); got != want {
		t.Errorf("off --remove output:\n%s\nwant:\n%s", got, want)
	}

	out.Reset()
	mustDo(t, daysOff(store, &out, nil))
	if got, want := out.String(), "No days off recorded.\n"; got != want {
		t.Errorf("off listing = %q, want %q", got, want)
	}
}

func TestOffRefusesWhatIsNotAWeekday(t *testing.T) {
	for _, args := range [][]string{
		{"07.03.2026"},               // a Saturday
		{"05.03.2026", "31.02.2026"}, // a date that does not exist
		{"--remove"},
	} {
		store := worklog.NewStore(t.TempDir())
		var out strings.Builder
		if err := daysOff(store, &out, args); err == nil {
			t.Errorf("off %v = nil, want an error", args)
		}
		config, err := store.Config()
		if err != nil {
			t.Fatalf("config: %v", err)
		}
		if len(config.DaysOff) != 0 {
			t.Errorf("off %v saved %v, want nothing saved when a date is refused", args, config.DaysOff)
		}
	}
}

func TestStatusMeasuresTheWeekLessItsDaysOff(t *testing.T) {
	store := worklog.NewStore(t.TempDir())
	workedDay(t, store, -1, 8) // Monday
	workedDay(t, store, 0, 8)  // Tuesday
	mustDo(t, daysOff(store, io.Discard, []string{"12.03.2026"}))

	var out strings.Builder
	mustDo(t, status(store, at(17, 0), &out, nil))

	want := "  This week: 16h 00m / 32h over 2 of 5 weekdays + 1 day off (Mon 09 - Sun 15 Mar)\n"
	if got := out.String(); !strings.Contains(got, want) {
		t.Errorf("status output:\n%s\nwant a line %q", got, want)
	}
}

func TestStartLeavesDaysOffOutOfTheGap(t *testing.T) {
	store := worklog.NewStore(t.TempDir())
	workedDay(t, store, -4, 8) // Friday, then Monday off and Tuesday forgotten
	mustDo(t, daysOff(store, io.Discard, []string{"09.03.2026"}))

	var out strings.Builder
	mustDo(t, start(store, at(8, 0).AddDate(0, 0, 1), at(8, 0).AddDate(0, 0, 1), &out))
	if got, want := out.String(), "  Nothing logged on Tue 10 Mar.\n"; !strings.HasSuffix(got, want) {
		t.Errorf("start printed:\n%s\nwant it to end with:\n%s", got, want)
	}
}

func TestOffTakesTheWeekdaysOfARange(t *testing.T) {
	store := worklog.NewStore(t.TempDir())

	// Thursday 05 to Wednesday 11 March: the weekend in between is skipped.
	var out strings.Builder
	mustDo(t, daysOff(store, &out, []string{"05.03.2026..11.03.2026"}))
	want := "Off on 5 weekdays from Thu 05 Mar 2026 to Wed 11 Mar 2026.\n"
	if got := out.String(); got != want {
		t.Errorf("off output = %q, want %q", got, want)
	}

	config, err := store.Config()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	wantDays := []string{"2026-03-05", "2026-03-06", "2026-03-09", "2026-03-10", "2026-03-11"}
	if got := config.DaysOff; !slices.Equal(got, wantDays) {
		t.Errorf("days off = %v, want %v", got, wantDays)
	}

	// A range may start or end on a weekend, and mix with single dates.
	out.Reset()
	mustDo(t, daysOff(store, &out, []string{"--remove", "2026-03-07..2026-03-09", "11.03.2026"}))
	want = "No longer off on Mon 09 Mar 2026 and Wed 11 Mar 2026.\n"
	if got := out.String(); got != want {
		t.Errorf("off --remove output = %q, want %q", got, want)
	}
}

func TestOffRefusesABrokenRange(t *testing.T) {
	for _, arg := range []string{
		"06.03.2026..05.03.2026", // backwards by a day
		"05.03.2026..06.03.2027", // longer than a year
		"07.03.2026..08.03.2026", // a weekend and nothing else
		"05.03.2026..",           // no end
		"05.03.2026..31.02.2026", // an end that does not exist
	} {
		store := worklog.NewStore(t.TempDir())
		if err := daysOff(store, io.Discard, []string{arg}); err == nil {
			t.Errorf("off %q = nil, want an error", arg)
		}
		config, err := store.Config()
		if err != nil {
			t.Fatalf("config: %v", err)
		}
		if len(config.DaysOff) != 0 {
			t.Errorf("off %q saved %v, want nothing", arg, config.DaysOff)
		}
	}
}
