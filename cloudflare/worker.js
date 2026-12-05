// Cloudflare Worker on the route notesankify.com/version.json.
//
// It proxies the file from GitHub Pages unchanged and, after the response
// is on its way, records one row per install per day in D1. Only the
// app's own User-Agents are recorded. Nothing that identifies a person
// is stored: the visitor hash mixes the day, the client IP, the kind of
// client and a secret salt. Without the salt, which is held only in
// Cloudflare's secret store, it cannot be turned back into an address,
// and it changes every day, so rows of different days are not linked.
//
// From 1.1.0 the app may also send X-NotesAnkify-First, naming the periods
// (week, month) in which this is its first check. Those two yes-or-no
// facts are stored on the day's row so weekly and monthly installs can be
// counted without an install identifier. See
// design/2026-11-29-first-check-flags.md.

// Only values the app can really send are counted. Anything else in the
// User-Agent is ignored, so a stranger cannot put text of their choosing
// into the table, and one address cannot add rows by varying the agent.
const AGENT_APP = /^NotesAnkify\/(\S+) \((\w+); (\w+)\)$/;
const VERSION = /^\d{1,3}\.\d{1,3}\.\d{1,3}(-[0-9A-Za-z.]{1,12})?$/;
const SYSTEMS = new Set(["darwin", "windows", "linux"]);
const PROCESSORS = new Set(["amd64", "arm64"]);
// What Go's HTTP client sends by default, over HTTP/1.1 and HTTP/2.
// Version 1.0.0 sets no User-Agent of its own.
const AGENT_LEGACY = /^Go-http-client\/(1\.1|2\.0)$/;

const FIRST_HEADER = "X-NotesAnkify-First";

// Good answers are cached for five minutes. An error from the origin is
// not kept, so a short outage at GitHub Pages does not outlast itself.
const ORIGIN_CACHE = {
  cacheEverything: true,
  cacheTtlByStatus: { "200-299": 300, "404": 1, "500-599": 0 },
};

// A row is written once per install per day. A repeat on the same day
// changes nothing unless it carries a first-check flag the row lacks.
const INSERT_PING =
  "INSERT INTO pings (day, visitor, os, arch, version, client, first_week, first_month) " +
  "VALUES (?, ?, ?, ?, ?, ?, ?, ?) " +
  "ON CONFLICT (day, visitor) DO UPDATE SET " +
  "first_week = MAX(first_week, excluded.first_week), " +
  "first_month = MAX(first_month, excluded.first_month) " +
  "WHERE excluded.first_week > first_week OR excluded.first_month > first_month";

export function parseAgent(ua) {
  if (!ua) return null;
  const m = AGENT_APP.exec(ua);
  if (m) {
    if (!VERSION.test(m[1]) || !SYSTEMS.has(m[2]) || !PROCESSORS.has(m[3])) return null;
    return { client: "app", version: m[1], os: m[2], arch: m[3] };
  }
  if (AGENT_LEGACY.test(ua)) return { client: "legacy", version: "legacy", os: "unknown", arch: "unknown" };
  return null;
}

// "week, month" in any order and case. Anything else, or no header, is no flag.
export function parseFirst(value) {
  const flags = { week: 0, month: 0 };
  if (!value) return flags;
  for (const part of String(value).split(",")) {
    const word = part.trim().toLowerCase();
    if (word === "week") flags.week = 1;
    else if (word === "month") flags.month = 1;
  }
  return flags;
}

async function sha256Hex(text) {
  const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text));
  return [...new Uint8Array(digest)].map((b) => b.toString(16).padStart(2, "0")).join("");
}

// A check is counted whatever the origin answered: the app was opened.
async function record(request, env) {
  if (request.method !== "GET") return;
  const parsed = parseAgent(request.headers.get("User-Agent") || "");
  if (!parsed) return;
  // Without the salt the hash could be recomputed by anyone who guessed
  // the inputs, so nothing is written until the secret is set.
  if (!env || !env.SALT || !env.DB) return;
  const first = parsed.client === "app" ? parseFirst(request.headers.get(FIRST_HEADER)) : { week: 0, month: 0 };
  const day = new Date().toISOString().slice(0, 10);
  const ip = request.headers.get("CF-Connecting-IP") || "";
  // The hash is built from the checked fields, not the raw User-Agent, and
  // leaves the version out: one address gives at most one row a day for
  // each kind of client, system and processor.
  const visitor = (
    await sha256Hex(`${day}|${ip}|${parsed.client}|${parsed.os}|${parsed.arch}|${env.SALT}`)
  ).slice(0, 32);
  await env.DB.prepare(INSERT_PING)
    .bind(day, visitor, parsed.os, parsed.arch, parsed.version, parsed.client, first.week, first.month)
    .run();
}

export default {
  async fetch(request, env, ctx) {
    // If anything below throws, Cloudflare sends the request to the origin
    // as if there were no Worker, instead of an error page.
    try {
      ctx.passThroughOnException();
    } catch (_) {
      // No usable context. Carry on; the paths below catch what they can.
    }
    let response;
    try {
      response = await fetch(request, { cf: ORIGIN_CACHE });
    } catch (_) {
      // Never let a Worker problem break update checks.
      return fetch(request);
    }
    try {
      ctx.waitUntil(record(request, env).catch(() => {}));
    } catch (_) {
      // Counting is best effort. The file is served either way.
    }
    return response;
  },
};
