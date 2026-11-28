// Cloudflare Worker on the route notesankify.com/version.json.
//
// It proxies the file from GitHub Pages unchanged and, after the response
// is on its way, records one row per install per day in D1. Only the
// app's own User-Agents are recorded. Nothing that identifies a person
// is stored: the visitor hash mixes the day, the client IP, the
// User-Agent and a secret salt, and cannot be reversed or joined across
// days.

// Fields are cut to a fixed length so a hostile agent cannot bloat the table.
const AGENT_APP = /^NotesAnkify\/(\S+) \((\w+); (\w+)\)/;
const MAX_VERSION = 32;
const MAX_FIELD = 16;
const AGENT_LEGACY = /^Go-http-client\//;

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

async function sha256Hex(text) {
  const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text));
  return [...new Uint8Array(digest)].map((b) => b.toString(16).padStart(2, "0")).join("");
}

async function record(request, env) {
  const ua = request.headers.get("User-Agent") || "";
  const parsed = parseAgent(ua);
  if (!parsed) return;
  const day = new Date().toISOString().slice(0, 10);
  const ip = request.headers.get("CF-Connecting-IP") || "";
  const visitor = (await sha256Hex(`${day}|${ip}|${ua}|${env.SALT}`)).slice(0, 32);
  await env.DB.prepare(
    "INSERT OR IGNORE INTO pings (day, visitor, os, arch, version, client) VALUES (?, ?, ?, ?, ?, ?)"
  ).bind(day, visitor, parsed.os, parsed.arch, parsed.version, parsed.client).run();
}

export default {
  async fetch(request, env, ctx) {
    try {
      const response = await fetch(request, { cf: { cacheTtl: 300, cacheEverything: true } });
      ctx.waitUntil(record(request, env).catch(() => {}));
      return response;
    } catch (_) {
      // Never let a Worker problem break update checks.
      return fetch(request);
    }
  },
};
