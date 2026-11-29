// Runs schema.sql, the Worker's own INSERT and every query in stats.sql
// against a real SQLite database, so a typo in the SQL is caught before a
// deploy. D1 is SQLite; node:sqlite ships with Node 22.13 and later. On an
// older Node these tests are skipped and the Worker tests still run.

import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import worker from "./worker.js";
import { parseQueries } from "./stats.mjs";

let DatabaseSync = null;
try {
  ({ DatabaseSync } = await import("node:sqlite"));
} catch (_) {
  // No node:sqlite in this Node.
}
const skip = DatabaseSync ? false : "node:sqlite is not available in this Node";

const read = (name) => readFileSync(new URL(name, import.meta.url), "utf8");

function openDatabase() {
  const db = new DatabaseSync(":memory:");
  db.exec(read("./schema.sql"));
  return db;
}

// Rows changed by each statement the Worker ran, in order.
const writes = [];

// The same shape as the D1 binding, backed by the in-memory database.
function binding(db) {
  return {
    prepare: (sql) => ({
      bind: (...values) => ({
        run: async () => {
          const result = db.prepare(sql).run(...values);
          writes.push(Number(result.changes));
          return { success: true };
        },
      }),
    }),
  };
}

async function ping(db, agent, { address = "address-a", first = null } = {}) {
  const headers = { "User-Agent": agent, "CF-Connecting-IP": address };
  if (first) headers["X-NotesAnkify-First"] = first;
  const pending = [];
  const real = globalThis.fetch;
  globalThis.fetch = async () => new Response("{}", { status: 200 });
  try {
    await worker.fetch(
      new Request("https://notesankify.com/version.json", { headers }),
      { DB: binding(db), SALT: "salt" },
      { waitUntil: (p) => pending.push(p) },
    );
  } finally {
    globalThis.fetch = real;
  }
  await Promise.all(pending);
}

function statsQueries() {
  return Object.fromEntries(parseQueries(read("./stats.sql")).map((q) => [q.name, q.sql]));
}

const all = (db, sql) => db.prepare(sql).all().map((row) => ({ ...row }));

const APP = "NotesAnkify/1.1.0 (darwin; arm64)";
const APP_WINDOWS = "NotesAnkify/1.1.0 (windows; amd64)";
const LEGACY = "Go-http-client/2.0";

test("schema.sql can be applied twice", { skip }, () => {
  const db = openDatabase();
  db.exec(read("./schema.sql"));
  const columns = all(db, "PRAGMA table_info(pings)").map((c) => c.name);
  assert.deepEqual(columns, ["day", "visitor", "os", "arch", "version", "client", "first_week", "first_month"]);
});

test("the table has no hidden row id, so a new row is one write", { skip }, () => {
  const db = openDatabase();
  const table = all(db, "PRAGMA table_list").find((t) => t.name === "pings");
  assert.equal(table.wr, 1);
  assert.deepEqual(all(db, "PRAGMA index_list(pings)").map((i) => i.origin), ["pk"]);
});

test("a repeat on the same day writes nothing", { skip }, async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: new Date("2026-12-01T08:00:00Z") });
  const db = openDatabase();
  writes.length = 0;
  await ping(db, APP, { first: "week" });
  await ping(db, APP, { first: "week" });
  await ping(db, APP);
  await ping(db, LEGACY);
  await ping(db, LEGACY);
  assert.deepEqual(writes, [1, 0, 0, 1, 0]);
});

test("a later flag is added to the row and does not replace the earlier one", { skip }, async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: new Date("2026-12-01T08:00:00Z") });
  const db = openDatabase();
  await ping(db, APP, { first: "week" });
  await ping(db, APP, { first: "month" });
  assert.deepEqual(all(db, "SELECT first_week, first_month FROM pings"), [{ first_week: 1, first_month: 1 }]);
  await ping(db, APP_WINDOWS, { first: "month" });
  await ping(db, APP_WINDOWS, { first: "week" });
  assert.deepEqual(
    all(db, "SELECT first_week, first_month FROM pings WHERE os = 'windows'"),
    [{ first_week: 1, first_month: 1 }],
  );
});

test("the per-week query reports install-days, the average and the busiest day", { skip }, async (t) => {
  const today = new Date();
  const at = (offset) => new Date(Date.UTC(today.getUTCFullYear(), today.getUTCMonth(), today.getUTCDate() + offset, 12));
  const perDay = { [-3]: 1, [-2]: 4, [-1]: 2 };
  const db = openDatabase();
  t.mock.timers.enable({ apis: ["Date"], now: at(-3) });
  for (const [offset, count] of Object.entries(perDay).sort((a, b) => a[0] - b[0])) {
    t.mock.timers.setTime(at(Number(offset)).getTime());
    for (let i = 0; i < count; i += 1) await ping(db, LEGACY, { address: `address-${i}` });
  }
  t.mock.timers.reset();

  // The three days may fall in one week or in two; work out what is expected.
  const expected = new Map();
  for (const [offset, count] of Object.entries(perDay)) {
    const d = at(Number(offset));
    const monday = new Date(d.getTime() - ((d.getUTCDay() + 6) % 7) * 86400000).toISOString().slice(0, 10);
    expected.set(monday, [...(expected.get(monday) || []), count]);
  }
  const want = [...expected.entries()]
    .map(([week_start, counts]) => ({
      week_start,
      install_days: counts.reduce((a, b) => a + b, 0),
      average_per_day: Math.round((counts.reduce((a, b) => a + b, 0) / counts.length) * 10) / 10,
      busiest_day: Math.max(...counts),
    }))
    .sort((a, b) => (a.week_start < b.week_start ? 1 : -1));
  assert.deepEqual(all(db, statsQueries()["weekly-daily-average"]), want);
});

test("the weekly queries start at a Monday, so the oldest week is a whole week", { skip }, () => {
  const db = openDatabase();
  const cut = all(db, "SELECT date('now', 'weekday 0', '-6 days', '-77 days') AS d")[0].d;
  assert.equal(new Date(cut + "T00:00:00Z").getUTCDay(), 1);
  const dayBefore = new Date(new Date(cut + "T00:00:00Z").getTime() - 86400000).toISOString().slice(0, 10);
  const insert = db.prepare("INSERT INTO pings VALUES (?, ?, 'darwin', 'arm64', '1.1.0', 'app', 1, 1)");
  insert.run(cut, "a".repeat(32));
  insert.run(dayBefore, "b".repeat(32));
  const queries = statsQueries();
  assert.deepEqual(all(db, queries["weekly-users"]), [{ week_start: cut, installs: 1 }]);
  assert.deepEqual(all(db, queries["weekly-daily-average"]).map((r) => r.week_start), [cut]);
});

test("one install checking several times a day is one row", { skip }, async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: new Date("2026-12-01T08:00:00Z") });
  const db = openDatabase();
  await ping(db, LEGACY);
  await ping(db, LEGACY);
  await ping(db, LEGACY, { address: "address-b" });
  assert.equal(all(db, "SELECT COUNT(*) AS n FROM pings")[0].n, 2);
});

test("a later check on the same day cannot clear or lose a first-check flag", { skip }, async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: new Date("2026-12-01T08:00:00Z") });
  const db = openDatabase();
  await ping(db, APP, { first: "week" });
  await ping(db, APP);
  assert.deepEqual(all(db, "SELECT first_week, first_month FROM pings"), [{ first_week: 1, first_month: 0 }]);

  await ping(db, APP_WINDOWS);
  await ping(db, APP_WINDOWS, { first: "week, month" });
  assert.deepEqual(
    all(db, "SELECT first_week, first_month FROM pings WHERE os = 'windows'"),
    [{ first_week: 1, first_month: 1 }],
  );
});

test("every query in stats.sql runs and counts what its title says", { skip }, async (t) => {
  // "now" for both the Worker and SQLite's date('now') has to agree, so the
  // rows are written under mocked dates close to the real today.
  const today = new Date();
  const utcDay = (offset) => {
    const d = new Date(Date.UTC(today.getUTCFullYear(), today.getUTCMonth(), today.getUTCDate() + offset, 12));
    return d;
  };
  t.mock.timers.enable({ apis: ["Date"], now: utcDay(-2) });
  const db = openDatabase();

  // Two days ago: two 1.0.0 installs, one 1.1.0 install on its first check.
  await ping(db, LEGACY, { address: "address-a" });
  await ping(db, LEGACY, { address: "address-b" });
  await ping(db, APP, { address: "address-c", first: "week, month" });
  // Yesterday: one 1.0.0 install, the same 1.1.0 install with no flag, and
  // a second 1.1.0 install on its first check.
  t.mock.timers.setTime(utcDay(-1).getTime());
  await ping(db, LEGACY, { address: "address-a" });
  await ping(db, APP, { address: "address-c" });
  await ping(db, APP_WINDOWS, { address: "address-d", first: "week, month" });
  t.mock.timers.reset();

  const queries = statsQueries();
  assert.deepEqual(Object.keys(queries), [
    "daily", "daily-by-client", "weekly-users", "monthly-users",
    "weekly-daily-average", "by-os", "by-version",
  ]);
  const results = {};
  for (const [name, sql] of Object.entries(queries)) results[name] = all(db, sql);

  const day = (offset) => utcDay(offset).toISOString().slice(0, 10);

  assert.deepEqual(results["daily"], [
    { day: day(-1), installs: 3 },
    { day: day(-2), installs: 3 },
  ]);
  assert.deepEqual(results["daily-by-client"], [
    { day: day(-1), legacy_1_0_0: 1, v1_1_0_or_later: 2 },
    { day: day(-2), legacy_1_0_0: 2, v1_1_0_or_later: 1 },
  ]);

  // Both first checks may fall in one week or month, or straddle a boundary;
  // either way the flags add up to two installs, never to the three app rows.
  const sum = (rows, key) => rows.reduce((total, row) => total + row[key], 0);
  assert.equal(sum(results["weekly-users"], "installs"), 2);
  assert.equal(sum(results["monthly-users"], "installs"), 2);
  for (const row of results["weekly-users"]) {
    assert.match(row.week_start, /^\d{4}-\d{2}-\d{2}$/);
    assert.equal(new Date(row.week_start + "T00:00:00Z").getUTCDay(), 1, "a week starts on Monday");
  }
  for (const row of results["monthly-users"]) assert.match(row.month, /^\d{4}-\d{2}$/);

  assert.equal(sum(results["weekly-daily-average"], "install_days"), 6);
  assert.deepEqual(results["by-os"], [
    { os: "unknown", install_days: 3 },
    { os: "darwin", install_days: 2 },
    { os: "windows", install_days: 1 },
  ]);
  assert.deepEqual(results["by-version"], [
    { version: "1.1.0", install_days: 3 },
    { version: "legacy", install_days: 3 },
  ]);
});

test("the week of a day runs Monday to Sunday", { skip }, () => {
  const db = openDatabase();
  const weekStart = (d) => all(db, `SELECT date('${d}', 'weekday 0', '-6 days') AS w`)[0].w;
  assert.equal(weekStart("2026-11-30"), "2026-11-30"); // a Monday
  assert.equal(weekStart("2026-12-03"), "2026-11-30"); // Thursday
  assert.equal(weekStart("2026-12-06"), "2026-11-30"); // Sunday
  assert.equal(weekStart("2026-12-07"), "2026-12-07"); // next Monday
});
