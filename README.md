# work-timer

A small CLI to track working hours, kept in a single SQLite file.

```console
$ work start
▶ Work started at 08:12. Have a good one.

$ work pause
⏸ Break started at 12:30.
  Worked today: 4h 18m

$ work resume
▶ Back to work at 13:12.
  Break lasted: 42m
  Worked today: 4h 18m

$ work stop
⏹ Work stopped at 17:30.
  Worked today: 8h 36m
  Breaks:       42m
  From 08:12 to 17:30 (9h 18m elapsed)
```

## Commands

| Command | Meaning |
| ----------------- | ---------------------------------------- |
| `work start` | begin the working day |
| `work pause` | begin a break |
| `work resume` | end the break and continue working |
| `work stop` | end the working day |
| `work status` | show what the timer is doing right now |
| `work week` | show the days and hours of this week |
| `work hours` | show or set the contracted hours per week |
| `work overtime` | show the overtime balance and what it is made of |
| `work off` | list or record days off: holidays, leave, sick days |
| `work history` | list every record down to single entries |
| `work where` | print the path of the work log database |

`work start`, `pause`, `resume` and `stop` take `--at HH:MM` to record the
entry at a time that has already passed, e.g. `work resume --at 13:07`.
`work history` takes `--since DATE`, `--until DATE` and `--out text|json|yaml`.

`work status` takes `--format text` (default) or `--format tmux` for a compact
line. `work overtime` takes `--reset` and `--use-up HOURS`.

Running `work start` again after a `work stop` opens a second session on the
same day, so an evening shift is added to the day's total. The gap between the
stop and the next start is not counted as a break.

## Recording a time you missed

`start`, `pause`, `resume` and `stop` all take `--at HH:MM`, for when you only
remember the timer once the moment has passed:

```console
$ work resume --at 13:07
▶ Back to work at 13:07.
  Break lasted: 37m
  Worked today: 5h 12m
```

The entry is written at 13:07, while the totals underneath it are still the
totals right now — so the worked time above already includes everything since
13:07.

Three rules keep the log honest:

- **`--at` only moves an entry backwards.** A clock time is read as the most
  recent one that has passed, so `--at 23:50` typed at 00:30 means last night,
  and typed at 15:00 it means yesterday (and is then almost certainly refused
  by the next rule).
- **Entries stay in order.** A time before the previous entry of the day is
  refused rather than recorded, because it would otherwise silently shorten a
  session or a break.
- **Only the day being recorded.** `--at` moves the time within that day; it
  cannot log hours onto an earlier date. For that, see
  [Correcting the log by hand](#correcting-the-log-by-hand).

Week boundaries are whole calendar days, so `work week` takes no `--at`.

## Work weeks

Weeks run Monday to Sunday and are not recorded anywhere: they are simply the
calendar weeks the recorded days fall in. There is no week to open, to close, or to
forget, and `work start` never refuses.

```console
$ work week
▶ Week Mon 14 - Sun 20 Sep · 3 of 5 weekdays

  Day          │   Worked │  Breaks
  ─────────────┼──────────┼────────
  Mon 14 Sep   │   8h 30m │      0m
  Tue 15 Sep   │   8h 50m │      0m
  Fri 18 Sep   │   8h 01m │      0m   ▶ now
  ─────────────┼──────────┼────────
  Total        │  25h 21m │      0m
  Average      │   8h 27m │
```

The count is of the five weekdays. A Saturday or Sunday still counts into the
totals and is called out separately (`· 2 of 5 weekdays + 1 weekend day`),
because it would otherwise go unmentioned.

`work status` prints the running week and the overtime balance underneath the
day:

```console
$ work status
▶ Working since 08:12 · 4h 18m worked · 0m on breaks
  This week: 25h 21m / 40h over 3 of 5 weekdays (Mon 14 - Sun 20 Sep)
  Overtime:  -3h 15m over 6 weeks
```

The week that is running is on the first line only. It joins the balance once
it is over, so the two lines never count the same hours twice.

### Days you forgot to log

Because the week is known without being declared, the days missing from it are
too. Starting a day names the weekdays since your last record that have nothing
on them:

```console
$ work start
▶ Work started at 08:05. Have a good one.
  Nothing logged on Wed 16 Sep and Thu 17 Sep.
```

It is a remark, not a refusal — nothing is blocked and nothing is invented. The
rule is one line: *weekdays between the last day on record and today*. So
coming back on a Tuesday names the Monday, coming back on a Monday names the
Friday before, and a Friday-to-Monday stretch names nothing, because a weekend
is not a gap. Past three days it counts them off instead of listing them
(`Nothing logged on the 6 weekdays since Fri 06 Mar.`), and a second session on
a day that already has one stays quiet.

Deliberate days off are named too, unless they were recorded with `work off`
(see below) — the tool cannot tell a holiday from an oversight on its own,
which is exactly why it remarks rather than decides.

## Contracted hours and overtime

The week you are contracted for is the yardstick the hours are measured
against. It defaults to 40 and is set once:

```console
$ work hours 37.5
Contracted hours set to 37h 30m per week.

$ work hours
Contracted hours: 37h 30m per week
```

Overtime is then the hours worked against a contracted week for every
**finished** week that has anything on record — worked 37 of 40 hours in a
week and the balance is 3 hours down. It accumulates for as long as you keep
the log:

```console
$ work overtime
Overtime: +4h 00m over 6 weeks (Mon 03 Aug - Sun 13 Sep)
  Worked:     244h 00m
  Contracted: 240h 00m   at 40h per week
  The week that is running does not count yet.
```

Two rules decide which weeks are owed:

- **The week that is running is left out** until it is over. It is only ever
  part worked, so counting it would show the whole of it as owed on a Monday
  morning and walk the balance back up over the week. `work status` reports it
  on its own line instead.
- **Weeks with nothing logged at all are left out** for good — holidays, sick
  leave and the stretch before you started keeping the log are not hours that
  went missing. A week that is only partly logged is still measured against the
  whole contracted week, so a single day off inside a working week does read as
  a shortfall — unless it is recorded with `work off`.

### Days off

Public holidays, leave and sick days inside a working week are recorded with
`work off`. Each one takes a fifth of the contracted week off the week it
falls in, so a week with Thursday and Friday off is owed 24 of 40 hours:

```console
$ work off 29.10.2026 30.10.2026
Off on Thu 29 Oct 2026 and Fri 30 Oct 2026.

$ work overtime
Overtime: -1h 04m over 1 week (Mon 26 Oct - Sun 01 Nov)
  Worked:      22h 56m
  Contracted:  24h 00m   at 40h per week, less 2 days off
  The week that is running does not count yet.

$ work off
Days off: 2
  Thu 29 Oct 2026
  Fri 30 Oct 2026
```

A longer stretch is written as a range, both ends included. Only its weekdays
are taken, so it can run across weekends and start or end on one:

```console
$ work off 12.10.2026..23.10.2026
Off on 10 weekdays from Mon 12 Oct 2026 to Fri 23 Oct 2026.
```

The tool does not guess them: a weekday with nothing on it may as well be a
day you forgot to log, and holidays differ between regions. Dates take the
same forms as `work history --since`, a single Saturday or Sunday is refused
because it is not owed anyway, and `work off --remove DATE...` takes days
back, ranges included. A day off can still be worked; its hours then simply count as overtime.
Days off are kept in the `days_off` table and survive `work overtime --reset`.

They are not the same as `--use-up`: a day off lowers what is owed, while
`--use-up` spends hours already built up, for a day off that is paid for out of
overtime.

### Taking a day off out of the balance

`work overtime --use-up HOURS` takes hours off the balance, which is what a day
off paid for out of built up overtime does to it:

```console
$ work overtime --use-up 8
Used up 8h 00m of overtime.
Overtime: -4h 00m over 6 weeks (Mon 03 Aug - Sun 13 Sep)
  Worked:     244h 00m
  Contracted: 240h 00m   at 40h per week
  Used up:      8h 00m   taken out of the balance
  The week that is running does not count yet.
```

Each withdrawal is kept in the `overtime_used` table with the date it was made. A negative
figure puts hours back, so `--use-up -8` undoes the line above.

### Starting the balance over

`work overtime --reset` sets the balance back to zero and counts again from the
Monday of the week that is running — the closing entry for a balance that has
been paid out or written off:

```console
$ work overtime --reset
Overtime reset. Counting again from Mon 14 Sep.
Overtime: 0m over no finished week (since Mon 14 Sep)
  Nothing counts until the week that is running is over.
```

The cut is made on a week boundary because whole weeks are what the balance is
built out of. The withdrawals go with it: they came out of a balance that no
longer exists.

## History

`work history` prints everything on record, oldest first: every week, every day
inside it, and every session and break inside those days.

```console
$ work history
⏹ Week Mon 07 - Sun 13 Sep · 5 of 5 weekdays

  Day          │ Entry              │   Worked │  Breaks
  ─────────────┼────────────────────┼──────────┼────────
  Mon 07 Sep   │ ▶ 08:12 - 17:24    │   8h 42m │     30m
               │ ⏸ 12:30 - 13:00    │          │
  Tue 08 Sep   │ ▶ 08:00 - 16:45    │   8h 15m │     30m
               │ ⏸ 12:00 - 12:30    │          │
  ...
  ─────────────┼────────────────────┼──────────┼────────
  Total        │                    │  39h 47m │  2h 15m
  Average      │                    │   7h 57m │

▶ Week Mon 14 - Sun 20 Sep · 2 of 5 weekdays

  Day          │ Entry              │   Worked │  Breaks
  ─────────────┼────────────────────┼──────────┼────────
  Thu 17 Sep   │ ▶ 08:15 - 17:12    │   8h 17m │     40m
               │ ⏸ 12:00 - 12:40    │          │
  Fri 18 Sep   │ ▶ 08:05 - 12:00    │   5h 10m │     54m   ⏸ on break
               │ ⏸ 09:30 - 09:45    │          │
               │ ▶ 13:00 - open     │          │
               │ ⏸ 14:30 - open     │          │
  ─────────────┼────────────────────┼──────────┼────────
  Total        │                    │  13h 27m │  1h 34m
  Average      │                    │   6h 43m │

All time · 2 weeks · 7 working days · 53h 14m worked · 3h 49m on breaks
```

Each `▶` entry is one session, and the `⏸` entries under it are the breaks
taken during it. The figures belong to the day, not to the entry beside them:
they are stated once, on the row the day starts on, and the entries below it
carry only their times. An entry still running reads `- open`, and one that
ended on a later date carries the offset (`21:00 - 01:30+1d`), so a shift over
midnight is never mistaken for a session that ran backwards.

Every day belongs to exactly one calendar week, so nothing falls outside the
listing. The table is plain text, one week after another; pipe it through
`less` once there is a lot of it.

### Only part of it

`--since DATE` and `--until DATE` limit the history to a stretch of days, both
dates included. Either can stand on its own:

```console
$ work history --since 15.09.2026
▶ Week Mon 14 - Sun 20 Sep · 2 of 5 weekdays · from Tue 15 Sep on

  Day          │ Entry              │   Worked │  Breaks
  ─────────────┼────────────────────┼──────────┼────────
  Thu 17 Sep   │ ▶ 08:15 - 17:12    │   8h 17m │     40m
               │ ⏸ 12:00 - 12:40    │          │
  Fri 18 Sep   │ ▶ 08:05 - 12:00    │   5h 10m │     54m   ⏸ on break
               │ ⏸ 09:30 - 09:45    │          │
               │ ▶ 13:00 - open     │          │
               │ ⏸ 14:30 - open     │          │
  ─────────────┼────────────────────┼──────────┼────────
  Total        │                    │  13h 27m │  1h 34m
  Average      │                    │   6h 43m │

Since Tue 15 Sep 2026 · 1 week · 2 working days · 13h 27m worked · 1h 34m on breaks
```

Three date orders are accepted, told apart by the separator:

| Written | Read as | Means |
| ----------------- | ---------------------- | ---------- |
| `01.10.2024` | day first, German | 1 Oct 2024 |
| `01.10.24`, `1.10.2024` | same, short year or unpadded | 1 Oct 2024 |
| `10/01/2024` | month first, US | 1 Oct 2024 |
| `10/1/24` | same, short year | 1 Oct 2024 |
| `2024-10-01`, `2024/10/01` | year first, ISO | 1 Oct 2024 |

A week that reaches past either end of the range is reported with the days that
are left of it, and its header says which end was cut:

```
· from Tue 15 Sep on             the days before the range are missing
· up to Wed 16 Sep               the days after it are
· from Tue 15 Sep to Wed 16 Sep   both ends were cut
```

Its totals and day count then cover only the part being shown, not the whole
week. Weeks lying entirely outside the range are left out, and so are the
totals of their days: the closing line counts exactly what is above it, which
is why it names the range instead of reading *All time*.

```console
$ work history --since 10.09.2026 --until 15.09.2026 | tail -1
Thu 10 Sep 2026 - Tue 15 Sep 2026 · 2 weeks · 4 working days · 30h 50m worked · 1h 45m on breaks
```

### Machine readable output

`work history --out json` and `--out yaml` print the same history as data, for
a timesheet or a `jq` one-liner (`--out text` is the default):

```console
$ work history --out yaml
generated_at: "2026-09-18T15:21:05+02:00"
weeks:
  - start: "2026-09-07"
    end: "2026-09-13"
    current: false
    worked_minutes: 2387
    break_minutes: 135
    days:
      - date: "2026-09-07"
        state: "idle"
        worked_minutes: 522
        break_minutes: 30
        sessions:
          - start: "2026-09-07T08:12:00+02:00"
            end: "2026-09-07T17:24:00+02:00"
            worked_minutes: 522
            break_minutes: 30
            breaks:
              - start: "2026-09-07T12:30:00+02:00"
                end: "2026-09-07T13:00:00+02:00"
                minutes: 30
      # ... the rest of the days, and the week after this one
totals:
  weeks: 2
  working_days: 7
  worked_minutes: 3194
  break_minutes: 286
```

Both formats carry exactly the same fields:

- **Durations are whole minutes**, truncated the same way the text output is,
  so all three outputs report the same numbers.
- **Timestamps are RFC 3339**, with your local offset. An entry that is
  still running simply has no `end`, and its minutes are measured against
  `generated_at`.
- **Lists are always present**, empty rather than missing, so
  `.weeks[].days[].sessions[]` never trips over a null.
- **`--since` and `--until` show up as `since` and `until` fields**, each left
  out when that end is open, so a filtered export says on its face that it is
  filtered.
- **`current` marks the week today falls in**, the only one whose totals are
  still moving.

```console
$ work history --out json | jq '[.weeks[] | select(.current | not) | .worked_minutes] | add / 60'
39.78
```

## Install

```sh
go install github.com/funkymcb/work-timer/cmd/work@latest
```

Or from a checkout: `make install` (installs into `$(go env GOPATH)/bin`).

The SQLite driver is [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite),
which is pure Go: no cgo and no C compiler needed.

## Storage

Everything lives in one SQLite database, `worklog.db`, created with `0600`
permissions:

| Table | Holds |
| --------------- | ------------------------------------------------------------- |
| `sessions` | one row per `start` … `stop`: `id`, `start_at`, `end_at` |
| `breaks` | one row per `pause` … `resume`: `id`, `session_id`, `start_at`, `end_at` |
| `settings` | the contracted `weekly_hours` and `overtime_since` (one row) |
| `overtime_used` | the withdrawals from the balance: `date`, `hours` |
| `days_off` | one `date` per day off |
| `day_totals` | a read-only view: worked and break minutes per day |

Sessions and breaks are the only record of hours there is. A session belongs
to the day it starts on, weeks are the calendar weeks those days fall in, and
the other tables only hold what cannot be worked out from them.

- **Times are local wall clock time**, written `YYYY-MM-DD HH:MM:SS` without a
  time zone. `2026-12-10 08:00` is fine to type: it is stored as
  `2026-12-10 08:00:00`.
- **A running session or break has `end_at` set to `NULL`.**
- **Broken rows are refused**, not stored: a time with a zone offset, a time
  without a date, an end before its start, or a day off on a weekend.

The directory follows `$WORK_TIMER_DIR`, then `$XDG_DATA_HOME/work-timer`, and
otherwise falls back to the default in `DefaultDir` (`internal/worklog/store.go`).
Run `work where` to see the database in use.

A session that crosses midnight keeps counting: if today has no entries yet and
yesterday's session is still open, the commands keep operating on yesterday.

### Coming from the JSON files

Earlier versions wrote one JSON file per day plus a `config.json`. The first
command run after the update imports all of them into `worklog.db` in one go,
moves them into a `json-backup/` folder next to it, and says so once:

```console
$ work status
Moved the work log into a database: 38 days imported from 39 JSON files.
  The files are in …/json-backup now and can be deleted once you are happy.
```

If the import fails, nothing is moved and the next command tries again. The
JSON files are never read again afterwards, so delete `json-backup/` whenever
you like.

A day file whose session carries a different date than the file name (a file
copied by hand and only half edited, typically) is named in that message. The
database goes by the timestamp, so those hours now show up on the date they
carry; move them with the query under *Move a session to another day* below
if the file name was right.

## Correcting the log by hand

Use the `sqlite3` shell that ships with macOS. Turn on foreign keys, so
deleting a session takes its breaks along, and box mode, so the output is
readable:

```sh
cp "$(work where)" "$(work where).bak"     # a copy to go back to, just in case
sqlite3 -box -cmd 'PRAGMA foreign_keys = ON' "$(work where)"
```

Always look the rows up first and then change them **by `id`**. A condition
like "the session on that date" easily matches more than you think.

### See what a day holds

```sql
SELECT s.id AS session, s.start_at, s.end_at, b.id AS break, b.start_at AS break_start, b.end_at AS break_end
FROM sessions s LEFT JOIN breaks b ON b.session_id = s.id
WHERE date(s.start_at) = '2026-12-10'
ORDER BY s.start_at, b.start_at;
```

Or the totals of a stretch of days, which counts running entries up to now:

```sql
SELECT * FROM day_totals WHERE day >= '2026-12-01';
```

### Log a day you forgot entirely

```sql
INSERT INTO sessions (start_at, end_at) VALUES ('2026-12-09 08:00', '2026-12-09 17:00');
INSERT INTO breaks (session_id, start_at, end_at)
VALUES (last_insert_rowid(), '2026-12-09 12:00', '2026-12-09 12:30');
```

`last_insert_rowid()` is the session inserted just before, so run the two
statements together. Leave the break out if you did not take one.

### Add a break you did not record

Look up the session of that day (see above), then:

```sql
INSERT INTO breaks (session_id, start_at, end_at) VALUES (42, '2026-12-10 12:15', '2026-12-10 12:45');
```

### Fix a start or a stop time

```sql
UPDATE sessions SET start_at = '2026-12-10 08:10' WHERE id = 42;   -- forgot to start
UPDATE sessions SET end_at   = '2026-12-10 17:30' WHERE id = 42;   -- forgot to stop
UPDATE breaks   SET end_at   = '2026-12-10 13:00' WHERE id = 7;    -- forgot to resume
```

### Move a session to another day

Shift the session and its breaks together, by the same amount:

```sql
UPDATE breaks   SET start_at = datetime(start_at, '+1 day'), end_at = datetime(end_at, '+1 day') WHERE session_id = 42;
UPDATE sessions SET start_at = datetime(start_at, '+1 day'), end_at = datetime(end_at, '+1 day') WHERE id = 42;
```

### Remove an entry

```sql
DELETE FROM breaks   WHERE id = 7;
DELETE FROM sessions WHERE id = 42;   -- takes its breaks along, with foreign keys on
```

### Settings

`work hours`, `work off` and `work overtime --use-up` cover these, but the
tables are plain:

```sql
SELECT * FROM settings;                          -- empty until `work hours N` was run once
INSERT INTO days_off (date) VALUES ('2026-12-24');
DELETE FROM overtime_used WHERE id = 3;
```

Check the result with `work history --since …` or `work week` once you are out
of `sqlite3` (`.quit`).

## tmux status bar

`work status --format tmux` prints a single short line:

```
▶ 4h18m       working, 4h18m worked so far
⏸ 12m         on a break that started 12 minutes ago
⏹ 8h36m       done for the day
⏹ 󰒲           the day has not been started
```

The symbols are `iconPlay`/`iconPause`/`iconStop` in `cmd/work/main.go`; swap
them for Nerd Font glyphs (`󰐊 󰏤 󰓛`) if you prefer.

Add it to the right status bar in `~/.tmux.conf`:

```tmux
set -g status-interval 60
set -g status-right "#(work status -f tmux) %H:%M "
```

The tmux server does not always inherit your login `PATH`, so use the absolute
path (`#(/Users/you/go/bin/work status -f tmux)`) if the segment stays empty.

## Development

```sh
go test ./...
```
