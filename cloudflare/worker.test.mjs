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

test("accepts every system the app is built for", () => {
  for (const os of ["darwin", "windows", "linux"]) {
    for (const arch of ["amd64", "arm64"]) {
      assert.deepEqual(parseAgent(`NotesAnkify/1.1.0 (${os}; ${arch})`), {
        client: "app", version: "1.1.0", os, arch,
      });
    }
  }
});

test("accepts release and pre-release version numbers only", () => {
  const version = (v) => parseAgent(`NotesAnkify/${v} (darwin; arm64)`)?.version;
  assert.equal(version("1.1.0"), "1.1.0");
  assert.equal(version("10.20.300"), "10.20.300");
  assert.equal(version("1.2.0-rc.1"), "1.2.0-rc.1");
  for (const bad of [
    "9".repeat(100), "1.1", "1.1.0.0", "v1.1.0", "dev", "1.1.0-", "1.1.0-" + "a".repeat(13),
    "1111.0.0", "<script>alert(1)</script>", "someone@example.com", "1.1.0;DROP",
  ]) {
    assert.equal(version(bad), undefined, bad);
  }
});

test("does not count an unknown system or processor", () => {
  assert.equal(parseAgent("NotesAnkify/1.1.0 (plan9; arm64)"), null);
  assert.equal(parseAgent("NotesAnkify/1.1.0 (darwin; mips)"), null);
  assert.equal(parseAgent("NotesAnkify/1.1.0 (Darwin; arm64)"), null);
  assert.equal(parseAgent("NotesAnkify/1.1.0 (" + "d".repeat(100) + "; arm64)"), null);
  assert.equal(parseAgent("NotesAnkify/1.1.0 (darwin; " + "a".repeat(100) + ")"), null);
});

test("matches the whole User-Agent, not a part of it", () => {
  assert.equal(parseAgent("Mozilla/5.0 NotesAnkify/1.1.0 (darwin; arm64)"), null);
  assert.equal(parseAgent("NotesAnkify/1.1.0 (darwin; arm64) extra"), null);
  assert.equal(parseAgent("Mozilla/5.0 (X11) Go-http-client/1.1"), null);
  assert.equal(parseAgent("Go-http-client/2.0 extra"), null);
});

test("counts only the two agents Go really sends as 1.0.0", () => {
  assert.equal(parseAgent("Go-http-client/1.1").client, "legacy");
  assert.equal(parseAgent("Go-http-client/2.0").client, "legacy");
  assert.equal(parseAgent("Go-http-client/3.0"), null);
  assert.equal(parseAgent("Go-http-client/anything-" + "x".repeat(50)), null);
  assert.equal(parseAgent("Go-http-client/"), null);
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
  const ctx = {
    pending,
    passThrough: 0,
    waitUntil: (promise) => pending.push(promise),
    passThroughOnException: () => { ctx.passThrough += 1; },
  };
  return ctx;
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

test("one address cannot add rows by changing its User-Agent", async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: new Date("2026-12-01T10:00:00Z") });
  const DB = fakeDB();
  const env = { DB, SALT: "salt" };
  for (let i = 0; i < 50; i += 1) {
    await call(request(`NotesAnkify/1.${i}.0 (darwin; arm64)`), env);
    await call(request(`NotesAnkify/1.1.0-forged${i} (darwin; arm64)`), env);
    await call(request(`Go-http-client/${i}.${i}`), env);
    await call(request(`Go-http-client/2.0 forged-${i}`), env);
    await call(request(`NotesAnkify/1.1.0 (system${i}; arm64)`), env);
  }
  await call(request("Go-http-client/1.1"), env);
  await call(request("Go-http-client/2.0"), env);
  for (const os of ["darwin", "windows", "linux"]) {
    for (const arch of ["amd64", "arm64"]) await call(request(`NotesAnkify/1.1.0 (${os}; ${arch})`), env);
  }
  const visitors = new Set(DB.calls.map((c) => c.values[1]));
  assert.equal(visitors.size, 7, "one legacy row and one per system and processor");
});

test("the version is not part of the hash, the system is", async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: new Date("2026-12-01T10:00:00Z") });
  const DB = fakeDB();
  const env = { DB, SALT: "salt" };
  await call(request("NotesAnkify/1.1.0 (darwin; arm64)"), env);
  await call(request("NotesAnkify/1.2.0 (darwin; arm64)"), env);
  await call(request("NotesAnkify/1.1.0 (windows; arm64)"), env);
  await call(request("NotesAnkify/1.1.0 (darwin; arm64)", { "CF-Connecting-IP": "another-address" }), env);
  const [a, b, otherSystem, otherAddress] = DB.calls.map((c) => c.values[1]);
  assert.equal(a, b);
  assert.notEqual(a, otherSystem);
  assert.notEqual(a, otherAddress);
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

test("records nothing when the salt is empty", async () => {
  const DB = fakeDB();
  const response = await call(request(APP_AGENT), { DB, SALT: "" });
  assert.equal(await response.text(), MANIFEST);
  assert.equal(DB.calls.length, 0);
});

test("asks Cloudflare to pass the request to the origin if the Worker throws", async () => {
  const ctx = fakeCtx();
  await withOrigin(origin, () => worker.fetch(request(APP_AGENT), { DB: fakeDB(), SALT: "salt" }, ctx));
  assert.equal(ctx.passThrough, 1);
});

test("has asked for the pass-through before anything can fail", async () => {
  const ctx = fakeCtx();
  const down = async () => { throw new Error("origin unreachable"); };
  await assert.rejects(withOrigin(down, () => worker.fetch(request(APP_AGENT), { DB: fakeDB(), SALT: "salt" }, ctx)));
  assert.equal(ctx.passThrough, 1);
});

test("does not wait for the database before answering", async () => {
  let started = 0;
  const hanging = {
    prepare: () => ({ bind: () => ({ run: () => { started += 1; return new Promise(() => {}); } }) }),
  };
  const ctx = fakeCtx();
  let timer;
  const tooSlow = new Promise((_, reject) => {
    timer = setTimeout(() => reject(new Error("the answer waited for the database")), 1000);
  });
  const response = await Promise.race([
    withOrigin(origin, () => worker.fetch(request(APP_AGENT), { DB: hanging, SALT: "salt" }, ctx)),
    tooSlow,
  ]).finally(() => clearTimeout(timer));
  assert.equal(await response.text(), MANIFEST);
  assert.equal(ctx.pending.length, 1, "the write is handed to waitUntil");
  await new Promise((resolve) => setTimeout(resolve, 20));
  assert.equal(started, 1, "the write was started and is still pending");
});

test("writes nothing to the log, whatever happens", async (t) => {
  const lines = [];
  for (const method of ["log", "info", "warn", "error", "debug", "trace"]) {
    t.mock.method(console, method, (...args) => lines.push([method, ...args]));
  }
  const broken = { prepare() { throw new Error("D1 is down"); } };
  await call(request(APP_AGENT, { "X-NotesAnkify-First": "week" }), { DB: fakeDB(), SALT: "salt" });
  await call(request(LEGACY_AGENT), { DB: broken, SALT: "salt" });
  await call(request(BROWSER_AGENT), { DB: fakeDB(), SALT: "salt" });
  await call(request(APP_AGENT), {});
  assert.deepEqual(lines, []);
});

test("caches good answers briefly and errors not at all", async () => {
  const seen = [];
  const spy = async (req, init) => { seen.push(init); return new Response(MANIFEST, { status: 200 }); };
  await withOrigin(spy, () => worker.fetch(request(APP_AGENT), { DB: fakeDB(), SALT: "salt" }, fakeCtx()));
  assert.deepEqual(seen[0].cf, {
    cacheEverything: true,
    cacheTtlByStatus: { "200-299": 300, "404": 1, "500-599": 0 },
  });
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

test("still serves the file when there is no execution context", async () => {
  const response = await withOrigin(origin, () => worker.fetch(request(APP_AGENT), { DB: fakeDB(), SALT: "salt" }, undefined));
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
  const ctx = {
    waitUntil() { throw new Error("context closed"); },
    passThroughOnException() { throw new Error("context closed"); },
  };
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
