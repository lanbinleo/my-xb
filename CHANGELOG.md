# Changelog

## v1.4.0 - 2026-12-06

### Features

- Added noninteractive JSON and plain text to day, week, now, next and attendance. Set an agent-wide default with `MYXB_FORMAT`.
- Save today's complete timetable with `myxb day today --json -o today.json`. GPA JSON and plain output now automatically skip prompts and update notices.

### Changes / Bug Fixes

- Fit weekly grids, daily timetables, GPA and attendance to the terminal width. Split wide weeks into date groups and preserve UTF-8 in formatted GPA tables.
- Show task categories as a tree with separate pending and ungraded states in the interactive GPA report.

## v1.3.0 - 2026-10-18

### Features

- Week selectors: `myxb week +1` / `-1` / `next` / `last` / `this` (and `本周`/`上周`), plus `+N`/`-N` day offsets for `myxb day`. On a Saturday/Sunday without classes, `myxb week` and `myxb ics` automatically show/export next week (make-up school days keep the current week; `myxb week this` forces it).
- `myxb next` now looks ahead up to 14 days once today is over instead of reporting "no classes today", and `myxb now`/`next` show live countdowns (`Ends in 20 min`, `Starts in 2 h 05 min`).
- Week-grid readability: period blocks carry their bell-schedule start times, back-to-back double periods merge into one cell, empty weekend columns are hidden, long course names are abbreviated before truncation (Chemistry → Chem, Computer Science → CS), and the header labels the week relative to today.
- New explicit `myxb gpa` command (alias `myxb g`); running bare `myxb` still calculates GPA, and the old root flags (`-t`, `-f`, ...) keep working but now document themselves under `myxb gpa --help`.

### Changes / Bug Fixes

- Routine commands no longer print "Authentication successful!" after the silent saved-credential login; a failed login now suggests re-running `myxb login`.
- The automatic update notice runs at most once every 24 hours (stamped in `~/.myxb/last_update_check`) instead of hitting GitHub on every command.
- Off-grid items (clubs, events) listed under the week grid collapse back-to-back sessions of the same item into one time range and show the room.

### Chores

- Added shortcuts `myxb n` (now), `myxb d` (day), and `myxb w` (week).
- Added regression tests for week offsets, weekend auto-advance, upcoming-entry lookahead, countdown rendering, and course-name abbreviation.
- Updated README for the new selectors, lookahead behavior, and the `gpa` command.

## v1.2.3 - 2026-09-24

### Changes / Bug Fixes

- Subjects rejected by the score-detail API with 「该课程成绩未同步到移动端，无法查看成绩详情」 are no longer skipped: myxb now rebuilds the subject's category tree from task-level scores (`LearningTask/GetList`) and category paths (`GetDetail`/`evaProjects`) and calculates an estimated score locally. Estimated subjects are summarized in a single calm info line (`Estimated N subjects from task-level scores ...`) instead of per-subject warnings; the official-score-only fallback now applies only when no graded task exists at all.
- Tasks whose scores have not been synced to the mobile API return `score=0` even before grading; they are now detected via `isSynchroToMobiled` and rendered as pending (`未出分`) instead of a graded 0, and are excluded from estimated category averages.

### Chores

- Added `pkg/gpa.BuildEvaluationFromTasks` with unit tests covering nested category proportions (e.g. Homework 33% + Classroom-Based Assessments 67% inside Continuous Assessments 40%), unsynced-task exclusion, and empty-tree NaN behavior.
- JSON export now reports estimated subjects under `summary.estimated_from_tasks`.
- Documented the mobile-sync error, the `isSynchroToMobiled` field, and the fallback estimation rules in `API_DOCUMENTATION.md`, `GPA_CALCULATION.md`, and `README.md`.

## v1.2.2 - 2026-09-15

### Features

- New `myxb ics [date-or-weekday]` command (also `myxb schedule ics`) exports a full Monday-Sunday week of the timetable as an `.ics` calendar file, ready to import into Apple Calendar, Google Calendar, or Outlook.
- Exports respect the saved schedule profile: the highschool profile applies the fixed bell-schedule times while standard keeps the times reported by Xiaobao.
- By default only regular classes (formal blocks 1-8) are exported; clubs, events, and off-grid items such as drama are excluded. Pass `--all` to include them.
- Files default to `myxb_schedule_<begin>_<end>.ics` on the Desktop; override with `--output/-o` (file or directory). Event UIDs are deterministic, so re-importing an updated week refreshes the same events instead of duplicating them.

### Chores

- Added an internal RFC 5545 writer package with tests covering text escaping, UTF-8-safe line folding, and UTC timestamp formatting.

## v1.2.1 - 2026-09-11

### Changes / Bug Fixes

- A subject whose score-detail fetch fails (for example when Xiaobao reports the course's scores have not been synced to the mobile API) no longer aborts the whole GPA report. The subject falls back to its official semester score with a warning; subjects without an official score are excluded from GPA calculation. Batch endpoints (subject list, semester-wide scores) remain fatal.
- Degraded runs still match the official GPA when score details are unavailable, because the official semester score was already preferred for final subject scores.
- Subject-level NaN scores now serialize as `null` in JSON output instead of failing JSON encoding.

### Chores

- Added regression tests for the official-score-only fallback and NaN-safe JSON output.
- Documented the degradation behavior in README and GPA_CALCULATION.md.

## v1.2.0 - 2026-09-08

### Features

- Added `myxb attendance` (alias `att`): overall attendance rate, per-state counts, and a per-subject attendance table for the current school year, sorted by absent count descending.
- Added the week timetable grid: `myxb week` (also `myxb schedule week`) renders Monday-Sunday by period with today's column highlighted, free blocks, and rooms — no extra API calls.
- Made the week grid the default view for `myxb schedule` (aliases: `s`, `cal`, `calendar`).
- Added top-level shortcuts `myxb now`, `myxb next`, `myxb day`, and `myxb week` so common timetable queries no longer need the `schedule` group name.
- Added `yesterday`/`昨天`, `next week`/`下周`, bare `next`, and `next <weekday>`/`下周五`-style day selectors.

### Changes / Bug Fixes

- Timetable commands now skip the login round trip when the week cache is fresh, making cached queries instant and quiet; login only happens on cache miss or `--refresh`.
- Removed the hard profile requirement: timetable commands default to the `standard` profile (with a hint) instead of erroring out on first use.
- Malformed schedule items from other days no longer break a day's view; items are filtered by date before time parsing.
- The schedule cache file now prunes expired weeks on save instead of growing without bound.
- Replaced `os.Exit` in the schedule auth path with returned errors, merged the duplicated now/next handlers, and load the config once per run.

### Chores

- Added schedule service, cache-pruning, week-view, lazy-login, and rendering regression tests.
- Updated README and CLAUDE.md architecture notes for the timetable commands.

## v1.1.0 - 2026-05-04

### Features

- Added task category metadata to `-t/--tasks` output when the Xiaobao task detail endpoint provides evaluation project data.
- Added safe estimated subject-weight display for task rows when category scores match the average of scored tasks.
- Added a local task detail metadata cache at `~/.myxb/task_detail_cache.json` plus `--refresh-cache` to rebuild it.

### Changes / Bug Fixes

- Grouped detailed task rows under their evaluation categories instead of showing one flat task list.
- Preserved uncategorized or unmapped tasks in a separate section so task detail output remains complete.
- Extended formatted, plain, markdown, and table reports with task category and estimated weight columns where available.
- Updated Xiaobao API models and documentation for task detail `evaProjects`, task metadata, and evaluation project IDs.

### Chores

- Added regression coverage for task metadata enrichment and category-aware task rendering.
- Documented task cache behavior and the new `--refresh-cache` flag.

## v1.0.9 - 2026-05-04

### Changes / Bug Fixes

- Fixed GPA reports so critical score API failures no longer silently produce incomplete calculations.
- Fixed unreleased/all-null score projects so they are excluded as unavailable instead of being treated as 0/F.
- Fixed `-c -f json` output so saved-credential login progress no longer pollutes machine-readable JSON.
- Added visible warnings for skipped subjects that have no returned learning tasks.
- Added HTTP request timeouts and non-2xx status handling for clearer network failures.

### Chores

- Updated `github.com/ulikunitz/xz` to `v0.5.15` to resolve the `GO-2025-3922` vulnerability reported by `govulncheck`.
- Added GPA regression coverage for unreleased score handling.

## v1.0.8 - 2026-04-02

### Features

- Added `myxb schedule` with readable day views, current-class highlighting, and next-class lookup.
- Added `myxb schedule now`, `myxb schedule next`, and `myxb schedule day <date|weekday>` commands.
- Added saved schedule profiles so users can choose `highschool` or `standard` timetable interpretation.

### Changes / Bug Fixes

- Added local week-level schedule caching for `/api/Schedule/ListScheduleByParent`.
- Scoped timetable cache entries by account so different logins do not reuse each other's cached weeks.
- Mapped high-school periods 1-8 onto the provided bell schedule while leaving other schedule items on their API times.
- Required an explicit `schedule profile` selection before timetable commands can run.
- Preserved saved schedule profile preferences when logging out or logging in again.

### Chores

- Added schedule service, rendering, and cache coverage tests.
- Ignored local HAR captures so request archives are not committed accidentally.
- Updated README and API documentation for the new timetable flow.

## v1.0.7 - 2026-04-02

### Features

- Improved GPA accuracy by supporting configurable fractional course weights from `pkg/gpa/course_classification.json`.
- Added built-in fractional-credit entries for `C-Humanities`, `Spanish I`, `Spanish II`, and `Fine Art I` through `Fine Art IV`.

### Changes / Bug Fixes

- Fixed GPA mismatches caused by treating half-credit electives as full-credit courses.
- Wired previously unused `half_weighted`, `one_third_weighted`, and `two_third_weighted` course classifications into the calculation pipeline.
- Updated GPA output labels and docs to reflect fractional credit weights more clearly.

### Chores

- Added focused GPA regression tests for fractional-credit calculations.
- Reorganized `cmd/myxb` test files by concern while keeping them colocated with the CLI package, which is the standard Go testing layout.


## v1.0.6 - 2026-04-02

### Features

- Added formatted output modes for CLI reports with `-f/--formatted`
- Added readable `table` format as the default formatted output
- Added optional `plain`, `markdown`/`md`, and `json` output modes
- Added output export support with `-e/--export`
- Added non-interactive semester selection with `-s/--semester`
- Added support for selecting multiple semesters and full school years
- Added `-c/--clean` mode for quieter scripting and automation output

### Changes / Bug Fixes

- Refactored GPA report generation to separate data collection from rendering
- Kept the default human-readable output flow while enabling alternate machine-friendly formats
- Improved CLI argument normalization so bare `-f` and bare `-e` work as expected
- Preserved ASCII-safe subject/task display for problematic non-ASCII terminal rendering cases
- Added tests for format parsing, semester selection, and export path resolution

### Chores

- Updated README with new CLI examples and flag documentation
- Ignored local Go cache directories such as `.gocache/` and `.gomodcache/`
- Prepared release tag `v1.0.6`
