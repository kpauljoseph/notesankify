-- Daily active installs, last 30 days
SELECT day, COUNT(*) AS installs
FROM pings
WHERE day >= date('now', '-30 days')
GROUP BY day
ORDER BY day DESC;

-- Weekly active installs, last 12 weeks (a visitor hash is per day, so this
-- counts install-days; divide by 7 for an average daily figure)
SELECT strftime('%Y-W%W', day) AS week, COUNT(*) AS install_days
FROM pings
WHERE day >= date('now', '-84 days')
GROUP BY week
ORDER BY week DESC;

-- By operating system, last 7 days
SELECT os, COUNT(*) AS install_days
FROM pings
WHERE day >= date('now', '-7 days')
GROUP BY os
ORDER BY install_days DESC;

-- By app version, last 7 days (watch a new release take over here)
SELECT version, COUNT(*) AS install_days
FROM pings
WHERE day >= date('now', '-7 days')
GROUP BY version
ORDER BY install_days DESC;
