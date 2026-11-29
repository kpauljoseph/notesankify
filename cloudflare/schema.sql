CREATE TABLE IF NOT EXISTS pings (
  day         TEXT NOT NULL,  -- YYYY-MM-DD, UTC
  visitor     TEXT NOT NULL,  -- first 32 hex chars of sha256(day|ip|user_agent|salt)
  os          TEXT NOT NULL,  -- darwin, windows, linux, unknown
  arch        TEXT NOT NULL,  -- arm64, amd64, unknown
  version     TEXT NOT NULL,  -- app version, or "legacy" for 1.0.0 clients
  client      TEXT NOT NULL,  -- "app" or "legacy"
  first_week  INTEGER NOT NULL DEFAULT 0,  -- 1 if the app said this is its first check this week
  first_month INTEGER NOT NULL DEFAULT 0,  -- 1 if the app said this is its first check this month
  PRIMARY KEY (day, visitor)
);
