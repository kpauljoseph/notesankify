import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { parseQueries, queryApi } from "./stats.mjs";

test("splits a stats file into named queries", () => {
  const queries = parseQueries(
    "-- header\n\n-- [one]\n-- First title,\n-- second line.\nSELECT 1\nFROM t;\n\n-- [two]\n-- Other.\nSELECT 2;\n",
  );
  assert.deepEqual(queries, [
    { name: "one", title: "First title, second line.", sql: "SELECT 1\nFROM t" },
    { name: "two", title: "Other.", sql: "SELECT 2" },
  ]);
});

test("every query in stats.sql is one read-only statement with a title", () => {
  const queries = parseQueries(readFileSync(new URL("./stats.sql", import.meta.url), "utf8"));
  assert.equal(queries.length, 7);
  for (const q of queries) {
    assert.match(q.sql, /^SELECT\b/, q.name);
    assert.equal(q.sql.includes(";"), false, `${q.name} is a single statement`);
    assert.doesNotMatch(q.sql, /\b(INSERT|UPDATE|DELETE|DROP|ALTER|CREATE|REPLACE|PRAGMA)\b/i, q.name);
    assert.ok(q.title.length > 0, q.name);
  }
});

test("asks the Cloudflare API with the token and returns the rows", async () => {
  const seen = [];
  const fakeFetch = async (url, init) => {
    seen.push({ url, init });
    return new Response(
      JSON.stringify({ success: true, errors: [], result: [{ success: true, results: [{ day: "2026-12-01", installs: 3 }] }] }),
      { status: 200 },
    );
  };
  const rows = await queryApi("SELECT 1", { token: "t0", account: "acct", database: "db" }, fakeFetch);
  assert.deepEqual(rows, [{ day: "2026-12-01", installs: 3 }]);
  assert.equal(seen[0].url, "https://api.cloudflare.com/client/v4/accounts/acct/d1/database/db/query");
  assert.equal(seen[0].init.method, "POST");
  assert.equal(seen[0].init.headers.Authorization, "Bearer t0");
  assert.deepEqual(JSON.parse(seen[0].init.body), { sql: "SELECT 1", params: [] });
});

test("reports the API's own error message", async () => {
  const denied = async () =>
    new Response(JSON.stringify({ success: false, errors: [{ code: 10000, message: "Authentication error" }] }), { status: 403 });
  await assert.rejects(
    queryApi("SELECT 1", { token: "t0", account: "acct", database: "db" }, denied),
    /Cloudflare API: Authentication error/,
  );
});
