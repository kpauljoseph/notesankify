-- Usage numbers for NotesAnkify. Days are UTC. Today's row is still filling.
--
-- "legacy" is version 1.0.0, which sends Go's default User-Agent. Any other
-- Go program fetching the file is counted with it, so read the legacy
-- figure as an upper bound.
--
-- Read them with:  node stats.mjs          (see README.md)
-- Do not use `wrangler d1 execute --remote --file` for this: on a remote
-- database it imports the file and prints no rows.
-- Each query starts with a "-- [name]" line; stats.mjs and the tests rely
-- on that.
--
-- The legacy figure is in effect "distinct addresses per day": every 1.0.0
-- install sends the same User-Agent. One laptop on two networks in a day
-- is two; three installs behind one shared address are one.

-- [daily]
-- Installs that checked for an update, per day, last 30 days.
SELECT day, COUNT(*) AS installs
FROM pings
WHERE day >= date('now', '-30 days')
GROUP BY day
ORDER BY day DESC;

-- [daily-by-client]
-- The same, split into 1.0.0 and everything newer.
SELECT day,
       SUM(client = 'legacy') AS legacy_1_0_0,
       SUM(client = 'app')    AS v1_1_0_or_later
FROM pings
WHERE day >= date('now', '-30 days')
GROUP BY day
ORDER BY day DESC;

-- [weekly-users]
-- Installs active in each week (Monday to Sunday), this week and the 11
-- whole weeks before it.
-- Version 1.1.0 and later only: it is the sum of the app's "first check
-- this week" flags. 1.0.0 sends no flag and is not in this figure.
SELECT date(day, 'weekday 0', '-6 days') AS week_start, SUM(first_week) AS installs
FROM pings
WHERE client = 'app' AND day >= date('now', 'weekday 0', '-6 days', '-77 days')
GROUP BY week_start
ORDER BY week_start DESC;

-- [monthly-users]
-- Installs active in each calendar month, last 12 months.
-- Version 1.1.0 and later only, from the "first check this month" flags.
SELECT substr(day, 1, 7) AS month, SUM(first_month) AS installs
FROM pings
WHERE client = 'app' AND day >= date('now', 'start of month', '-11 months')
GROUP BY month
ORDER BY month DESC;

-- [weekly-daily-average]
-- For every client, 1.0.0 included: install-days per week, the average
-- per day and the busiest day. The visitor hash changes daily, so one
-- install open on three days is three install-days. The busiest day is a
-- floor for that week's users; the true number lies between it and
-- install_days.
SELECT week_start,
       SUM(installs)                    AS install_days,
       ROUND(SUM(installs) * 1.0 / COUNT(*), 1) AS average_per_day,
       MAX(installs)                    AS busiest_day
FROM (
  SELECT day, date(day, 'weekday 0', '-6 days') AS week_start, COUNT(*) AS installs
  FROM pings
  WHERE day >= date('now', 'weekday 0', '-6 days', '-77 days')
  GROUP BY day
)
GROUP BY week_start
ORDER BY week_start DESC;

-- [by-os]
-- By operating system, last 7 days. 1.0.0 shows as "unknown".
SELECT os, COUNT(*) AS install_days
FROM pings
WHERE day >= date('now', '-7 days')
GROUP BY os
ORDER BY install_days DESC, os;

-- [by-version]
-- By app version, last 7 days (watch a new release take over here).
SELECT version, COUNT(*) AS install_days
FROM pings
WHERE day >= date('now', '-7 days')
GROUP BY version
ORDER BY install_days DESC, version;
