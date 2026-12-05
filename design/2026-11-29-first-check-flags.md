# First-check flags: weekly and monthly users without an install ID

Date: 2026-11-29
Status: the Worker side is built in `cloudflare/`. The app side is for
version 1.1.0 and is specified here.
Belongs to: `design/2026-09-13-seamless-updates-and-usage-metrics.md`
(usage metrics) and section 3 of its amendment of 2026-11-28.

## Problem

The Worker on `notesankify.com/version.json` stores one row per install
per day. The value that tells installs apart is a hash of the day, the
client address, the kind of client (app or 1.0.0, system, processor) and
a secret salt held only in Cloudflare's secret store. It changes every
day on purpose, so rows from different days are not linked. That gives daily
installs and nothing else: summing a week of daily rows counts an install
once for every day it was open.

Counting the installs active in a week or a month would normally need an
identifier that survives from day to day. The project does not want one.

## Decision

From version 1.1.0 the app adds one request header to its update check,
and only when it applies:

    X-NotesAnkify-First: week
    X-NotesAnkify-First: month
    X-NotesAnkify-First: week, month

- `week` means: this is this install's first successful check in the
  current week. Weeks run Monday to Sunday (ISO 8601), in UTC.
- `month` means: this is its first successful check in the current
  calendar month, in UTC.
- On every other check the header is absent.

That is all the extra information the app sends: two yes-or-no facts. No
date, no counter, no identifier. Each install says "week" once a week and
"month" once a month, so adding up the flags gives the installs active in
that week or month.

### Why a header and not a query parameter

- The Worker's route is the exact path `notesankify.com/version.json`.
  Cloudflare matches routes against the whole URL including the query
  string, so `version.json?first=week` would not reach the Worker at all
  unless the route ended in a wildcard.
- A query string changes the cache key at Cloudflare and at GitHub Pages
  for a file that should be cached as one object.
- Version 1.0.0 and the website's own request for the file send no such
  header, and the Worker treats its absence as "no flag". Nothing that
  exists today changes.

## What the app does (version 1.1.0)

This goes into the manifest fetch of the updater (plan tasks 3 and 11).

1. Keep one preference, the UTC date of the last successful check of
   `notesankify.com/version.json`, for example `updater.lastCheckDay` =
   `2026-12-01`. It never leaves the machine.
2. Before a check, compare that date with today's UTC date:
   - no stored date, or a different ISO year and week: add `week`;
   - no stored date, or a different year and month: add `month`.
   A new install therefore sends both on its first check.
3. Send the header only if at least one word applies. Join two words
   with a comma and a space, lower case.
4. Store today's date only after the request to notesankify.com returned
   status 200 and the manifest parsed. If the request failed, or the app
   fell back to the GitHub API, store nothing, so the flag is sent again
   on the next check.
5. The header goes only to notesankify.com. Never send it to the GitHub
   API fallback or to a download URL.
6. The Worker counts a request only if the User-Agent is exactly
   `NotesAnkify/<version> (<os>; <arch>)` with nothing before or after:
   the version as `1.2.3` or `1.2.3-rc.1` (no leading `v`, at most
   twelve characters after the hyphen), the system one of `darwin`,
   `windows`, `linux`, the processor one of `amd64`, `arm64`. A build
   for another platform, or a development build with another version
   string, is not counted until the Worker's lists are extended.
7. The User-Agent stays `NotesAnkify/<version> (<os>; <arch>)` as the
   approved design says. The Worker ignores the header from any other
   User-Agent.

Go's `time.Time.ISOWeek()` on a UTC time gives the year and week for
step 2. Compare year and week together: the week number alone repeats
every year, and the ISO year differs from the calendar year around
1 January.

Tests for the app side: no stored date sends both words; same day sends
no header; next day in the same week sends none; the following Monday
sends `week`; the first of a month sends `month` (and `week` too when it
is the first check of that week); a failed request leaves the stored date
unchanged; the GitHub fallback request carries no such header.

## What the Worker does

Built on `feat/usage-metrics`:

- `parseFirst` reads the header. Words other than `week` and `month` are
  ignored, case and order do not matter, absence means no flags.
- The flags are honoured only for the app's own User-Agent, never for
  the 1.0.0 client or anything else.
- They are stored as two columns, `first_week` and `first_month` (0 or
  1), on that install's row for the day. A second check the same day
  cannot clear a flag, and a flag arriving on a later check that day is
  added to the row.
- `stats.sql` sums `first_week` per Monday-to-Sunday week and
  `first_month` per calendar month.

### Difference from the amendment's sketch

Section 3 of the amendment sketched a second table of counters keyed by
period, operating system and version. The flags are stored on the daily
row instead:

- one table and one write per check, not two;
- a counter can be pushed up without limit by anyone who repeats a
  request with the header; a column on the daily row can only be set
  once per row, so the weekly figure cannot exceed the number of
  daily rows. That is only worth something because daily rows are
  limited too: the Worker accepts three systems, two processors and
  a well-formed version, and builds the hash from those checked
  fields without the version, so one address can add at most six app
  rows and one 1.0.0 row a day. Someone with many addresses can
  still inflate the figures; nothing short of signing requests
  would stop that;
- the breakdown by operating system and version comes for free, because
  the row already has them.

The cost is the one the daily count already has: two installs with the
same operating system, processor and public address on the same day share
a row, so they count as one that day, and if both make their first check
of the week that day, as one that week.

## Limits, stated plainly

- Version 1.0.0 sends no flag. It appears in the daily count only. For
  1.0.0, `stats.sql` gives install-days per week, the daily average and
  the busiest day; the busiest day is a floor for that week's users.
- The week and month are judged by the clock of the user's computer; the
  row is filed under the Worker's UTC day. A clock that is wrong by a
  day can put a flag in the neighbouring week. This does not create or
  lose an install over time.
- A reinstall, or a preference store that was cleared, sends both words
  again and is counted again in that week and month.
- If the app does not receive the answer although the Worker counted the
  request, it sends the flag again at the next check. On the same day
  that changes nothing; on a later day it counts twice.
- If the Worker cannot write (database unavailable), the app has still
  recorded a successful check, and that flag is lost.
- An install that is offline for a whole week or month is, correctly,
  not counted in it.

## Privacy

The flags say whether this install checked earlier in the current week
or month. They do not tell two installs apart and carry nothing that
lasts beyond the period. The website's privacy page describes them in
the paragraph about the daily update check; that text has to be live
before version 1.1.0 is released.
