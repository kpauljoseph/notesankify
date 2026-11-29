import test from "node:test";
import assert from "node:assert/strict";
import worker, { parseAgent, parseFirst } from "./worker.js";

const APP_AGENT = "NotesAnkify/1.1.0 (darwin; arm64)";
const LEGACY_AGENT = "Go-http-client/2.0";
const BROWSER_AGENT =
  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15";
const CLIENT_ADDRESS = "client-address-for-test";
const MANIFEST = '{"latest_version":"v1.0.0"}';

test("parses the app's User-Agent", () => {
  assert.deepEqual(parseAgent("NotesAnkify/1.1.0 (darwin; arm64)"), {
    client: "app", version: "1.1.0", os: "darwin", arch: "arm64",
  });
});

test("classifies the 1.0.0 Go client as legacy", () => {
  assert.deepEqual(parseAgent("Go-http-client/1.1"), {
    client: "legacy", version: "legacy", os: "unknown", arch: "unknown",
  });
});

test("ignores browsers and crawlers", () => {
  assert.equal(parseAgent("Mozilla/5.0 (Macintosh) Safari/605"), null);
  assert.equal(parseAgent("curl/8.4.0"), null);
  assert.equal(parseAgent(""), null);
  assert.equal(parseAgent(null), null);
});

test("caps field lengths so a hostile agent cannot bloat the table", () => {
  const parsed = parseAgent("NotesAnkify/" + "9".repeat(100) + " (darwin; arm64)");
  assert.equal(parsed.version.length, 32);
});

test("reads the first-check header", () => {
  assert.deepEqual(parseFirst("week, month"), { week: 1, month: 1 });
  assert.deepEqual(parseFirst("week"), { week: 1, month: 0 });
  assert.deepEqual(parseFirst("month"), { week: 0, month: 1 });
  assert.deepEqual(parseFirst(" Month ,WEEK "), { week: 1, month: 1 });
});

test("treats a missing or unknown first-check header as no flags", () => {
  assert.deepEqual(parseFirst(null), { week: 0, month: 0 });
  assert.deepEqual(parseFirst(undefined), { week: 0, month: 0 });
  assert.deepEqual(parseFirst(""), { week: 0, month: 0 });
  assert.deepEqual(parseFirst("year, 1, weekly"), { week: 0, month: 0 });
  assert.deepEqual(parseFirst("week,".repeat(1000)), { week: 1, month: 0 });
});

// Stand-ins for the Workers runtime: a D1 binding that remembers what was
// bound, an execution context that collects waitUntil promises, and a
// replacement for the global fetch that plays the part of GitHub Pages.

function fakeDB() {
  const calls = [];
  return {
    calls,
    prepare(sql) {
      return {
        bind(...values) {
          return {
            async run() {
              calls.push({ sql, values });
              return { success: true };
            },
          };
        },
      };
    },
  };
}

function fakeCtx() {
  const pending = [];
  return { pending, waitUntil: (promise) => pending.push(promise) };
}

function request(agent, extra = {}, method = "GET") {
  const headers = { "CF-Connecting-IP": CLIENT_ADDRESS, ...extra };
  if (agent) headers["User-Agent"] = agent;
  return new Request("https://notesankify.com/version.json", { method, headers });
}

async function withOrigin(origin, body) {
  const real = globalThis.fetch;
  globalThis.fetch = origin;
  try {
    return await body();
  } finally {
    globalThis.fetch = real;
  }
}

const origin = async () => new Response(MANIFEST, { status: 200 });

async function call(req, env) {
  const ctx = fakeCtx();
  const response = await withOrigin(origin, () => worker.fetch(req, env, ctx));
  await Promise.all(ctx.pending);
  return response;
}

test("serves the file and counts a 1.0.0 install", async () => {
  const DB = fakeDB();
  const response = await call(request(LEGACY_AGENT), { DB, SALT: "salt" });
  assert.equal(response.status, 200);
  assert.equal(await response.text(), MANIFEST);
  assert.equal(DB.calls.length, 1);
  const [day, visitor, os, arch, version, client, firstWeek, firstMonth] = DB.calls[0].values;
  assert.match(day, /^\d{4}-\d{2}-\d{2}$/);
  assert.match(visitor, /^[0-9a-f]{32}$/);
  assert.deepEqual([os, arch, version, client], ["unknown", "unknown", "legacy", "legacy"]);
  assert.deepEqual([firstWeek, firstMonth], [0, 0]);
});

test("serves the file to a browser without counting it", async () => {
  const DB = fakeDB();
  const response = await call(request(BROWSER_AGENT), { DB, SALT: "salt" });
  assert.equal(await response.text(), MANIFEST);
  assert.equal(DB.calls.length, 0);
});

test("does not count a request with no User-Agent", async () => {
  const DB = fakeDB();
  const response = await call(request(null), { DB, SALT: "salt" });
  assert.equal(response.status, 200);
  assert.equal(DB.calls.length, 0);
});

test("counts only GET requests", async () => {
  const DB = fakeDB();
  const response = await call(request(APP_AGENT, {}, "HEAD"), { DB, SALT: "salt" });
  assert.equal(response.status, 200);
  assert.equal(DB.calls.length, 0);
});

test("stores the first-check flags sent by the app", async () => {
  const DB = fakeDB();
  await call(request(APP_AGENT, { "X-NotesAnkify-First": "week, month" }), { DB, SALT: "salt" });
  await call(request(APP_AGENT, { "X-NotesAnkify-First": "week" }), { DB, SALT: "salt" });
  await call(request(APP_AGENT), { DB, SALT: "salt" });
  assert.deepEqual(DB.calls.map((c) => c.values.slice(2)), [
    ["darwin", "arm64", "1.1.0", "app", 1, 1],
    ["darwin", "arm64", "1.1.0", "app", 1, 0],
    ["darwin", "arm64", "1.1.0", "app", 0, 0],
  ]);
});

test("ignores first-check flags from a 1.0.0 client", async () => {
  const DB = fakeDB();
  await call(request(LEGACY_AGENT, { "X-NotesAnkify-First": "week, month" }), { DB, SALT: "salt" });
  assert.deepEqual(DB.calls[0].values.slice(6), [0, 0]);
});

test("stores neither the client address nor the raw User-Agent", async () => {
  const DB = fakeDB();
  await call(request(APP_AGENT, { "X-NotesAnkify-First": "week" }), { DB, SALT: "salt" });
  const stored = JSON.stringify(DB.calls);
  assert.equal(stored.includes(CLIENT_ADDRESS), false);
  assert.equal(stored.includes(APP_AGENT), false);
  assert.equal(stored.includes("salt"), false);
});

test("gives one install the same hash within a day and another the next day", async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: new Date("2026-12-01T10:00:00Z") });
  const DB = fakeDB();
  const env = { DB, SALT: "salt" };
  await call(request(APP_AGENT), env);
  await call(request(APP_AGENT), env);
  t.mock.timers.setTime(new Date("2026-12-02T10:00:00Z").getTime());
  await call(request(APP_AGENT), env);
  const [first, second, nextDay] = DB.calls.map((c) => c.values);
  assert.equal(first[0], "2026-12-01");
  assert.equal(nextDay[0], "2026-12-02");
  assert.equal(first[1], second[1]);
  assert.notEqual(first[1], nextDay[1]);
});

test("the salt changes the hash", async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: new Date("2026-12-01T10:00:00Z") });
  const a = fakeDB();
  const b = fakeDB();
  await call(request(APP_AGENT), { DB: a, SALT: "one" });
  await call(request(APP_AGENT), { DB: b, SALT: "two" });
  assert.notEqual(a.calls[0].values[1], b.calls[0].values[1]);
});

test("records nothing when the salt is not set", async () => {
  const DB = fakeDB();
  const response = await call(request(APP_AGENT), { DB });
  assert.equal(await response.text(), MANIFEST);
  assert.equal(DB.calls.length, 0);
});

test("still serves the file when the database throws", async () => {
  const broken = { prepare() { throw new Error("D1 is down"); } };
  const response = await call(request(APP_AGENT), { DB: broken, SALT: "salt" });
  assert.equal(response.status, 200);
  assert.equal(await response.text(), MANIFEST);
});

test("still serves the file when a write is rejected", async () => {
  const rejecting = {
    prepare: () => ({ bind: () => ({ run: async () => { throw new Error("no such table: pings"); } }) }),
  };
  const response = await call(request(APP_AGENT), { DB: rejecting, SALT: "salt" });
  assert.equal(await response.text(), MANIFEST);
});

test("still serves the file when there is no database binding", async () => {
  const response = await call(request(APP_AGENT), {});
  assert.equal(await response.text(), MANIFEST);
  const second = await call(request(APP_AGENT), undefined);
  assert.equal(await second.text(), MANIFEST);
});

test("still serves the file when the execution context is unusable", async () => {
  const DB = fakeDB();
  const ctx = { waitUntil() { throw new Error("context closed"); } };
  const response = await withOrigin(origin, () => worker.fetch(request(APP_AGENT), { DB, SALT: "salt" }, ctx));
  assert.equal(await response.text(), MANIFEST);
});

test("falls back to a plain request when the first origin request throws", async () => {
  let attempts = 0;
  const flaky = async () => {
    attempts += 1;
    if (attempts === 1) throw new Error("cache option rejected");
    return new Response(MANIFEST, { status: 200 });
  };
  const ctx = fakeCtx();
  const response = await withOrigin(flaky, () => worker.fetch(request(APP_AGENT), { DB: fakeDB(), SALT: "salt" }, ctx));
  assert.equal(attempts, 2);
  assert.equal(await response.text(), MANIFEST);
});

test("passes the origin's answer through unchanged, errors included", async () => {
  const notFound = async () => new Response("not found", { status: 404, headers: { "X-Origin": "pages" } });
  const ctx = fakeCtx();
  const response = await withOrigin(notFound, () => worker.fetch(request(APP_AGENT), { DB: fakeDB(), SALT: "salt" }, ctx));
  assert.equal(response.status, 404);
  assert.equal(response.headers.get("X-Origin"), "pages");
  assert.equal(await response.text(), "not found");
});
