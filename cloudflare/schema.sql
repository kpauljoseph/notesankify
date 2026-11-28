CREATE TABLE IF NOT EXISTS pings (
  day     TEXT NOT NULL,  -- YYYY-MM-DD, UTC
  visitor TEXT NOT NULL,  -- first 32 hex chars of sha256(day|ip|user_agent|salt)
  os      TEXT NOT NULL,  -- darwin, windows, linux, unknown
  arch    TEXT NOT NULL,  -- arm64, amd64, unknown
  version TEXT NOT NULL,  -- app version, or "legacy" for 1.0.0 clients
  client  TEXT NOT NULL,  -- "app" or "legacy"
  PRIMARY KEY (day, visitor)
);

CREATE INDEX IF NOT EXISTS pings_day ON pings (day);
