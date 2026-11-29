// Cloudflare Worker on the route notesankify.com/version.json.
//
// It proxies the file from GitHub Pages unchanged and, after the response
// is on its way, records one row per install per day in D1. Only the
// app's own User-Agents are recorded. Nothing that identifies a person
// is stored: the visitor hash mixes the day, the client IP, the
// User-Agent and a secret salt, and cannot be reversed or joined across
// days.
//
// From 1.1.0 the app may also send X-NotesAnkify-First, naming the periods
// (week, month) in which this is its first check. Those two yes-or-no
// facts are stored on the day's row so weekly and monthly installs can be
// counted without an install identifier. See
// design/2026-11-29-first-check-flags.md.

// Fields are cut to a fixed length so a hostile agent cannot bloat the table.
const AGENT_APP = /^NotesAnkify\/(\S+) \((\w+); (\w+)\)/;
const MAX_VERSION = 32;
const MAX_FIELD = 16;
const AGENT_LEGACY = /^Go-http-client\//;

const FIRST_HEADER = "X-NotesAnkify-First";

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
    return {
      client: "app",
      version: m[1].slice(0, MAX_VERSION),
      os: m[2].slice(0, MAX_FIELD),
      arch: m[3].slice(0, MAX_FIELD),
    };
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

async function record(request, env) {
  if (request.method !== "GET") return;
  const ua = request.headers.get("User-Agent") || "";
  const parsed = parseAgent(ua);
  if (!parsed) return;
  // Without the salt the hash could be recomputed by anyone who guessed
  // the inputs, so nothing is written until the secret is set.
  if (!env || !env.SALT || !env.DB) return;
  const first = parsed.client === "app" ? parseFirst(request.headers.get(FIRST_HEADER)) : { week: 0, month: 0 };
  const day = new Date().toISOString().slice(0, 10);
  const ip = request.headers.get("CF-Connecting-IP") || "";
  const visitor = (await sha256Hex(`${day}|${ip}|${ua}|${env.SALT}`)).slice(0, 32);
  await env.DB.prepare(INSERT_PING)
    .bind(day, visitor, parsed.os, parsed.arch, parsed.version, parsed.client, first.week, first.month)
    .run();
}

export default {
  async fetch(request, env, ctx) {
    let response;
    try {
      response = await fetch(request, { cf: { cacheTtl: 300, cacheEverything: true } });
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
