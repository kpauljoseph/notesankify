#!/usr/bin/env node
// Prints the usage numbers: runs the queries in stats.sql one at a time
// against the live D1 database and shows each result under its name.
//
//   node stats.mjs                 every query
//   node stats.mjs daily by-os     only the named ones
//   node stats.mjs --list          the names
//
// By default each query goes through wrangler, which uses the login from
// `npx wrangler login`. If CLOUDFLARE_API_TOKEN, CLOUDFLARE_ACCOUNT_ID and
// D1_DATABASE_ID are all set, the Cloudflare API is called directly
// instead; a read-only token is enough (see README.md).
//
// `wrangler d1 execute --remote --file stats.sql` is no use for reading:
// for a remote database it imports the file and prints only a summary.

import { readFileSync } from "node:fs";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const DATABASE = "notesankify-pings";

// stats.sql is a list of statements, each introduced by a "-- [name]" line.
export function parseQueries(text) {
  const queries = [];
  for (const block of text.split(/^-- \[/m).slice(1)) {
    const end = block.indexOf("]");
    const lines = block.slice(end + 1).split("\n");
    const isComment = (line) => line.trimStart().startsWith("--");
    queries.push({
      name: block.slice(0, end),
      title: lines.filter(isComment).map((line) => line.replace(/^\s*--\s?/, "")).join(" ").trim(),
      sql: lines.filter((line) => !isComment(line)).join("\n").trim().replace(/;\s*$/, ""),
    });
  }
  return queries;
}

export async function queryApi(sql, { token, account, database }, fetchImpl = fetch) {
  const url = `https://api.cloudflare.com/client/v4/accounts/${account}/d1/database/${database}/query`;
  const response = await fetchImpl(url, {
    method: "POST",
    headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
    body: JSON.stringify({ sql, params: [] }),
  });
  const body = await response.json();
  if (!response.ok || !body.success) {
    const reason = (body.errors || []).map((e) => e.message).join("; ") || `HTTP ${response.status}`;
    throw new Error(`Cloudflare API: ${reason}`);
  }
  return body.result[0].results;
}

function queryWrangler(sql) {
  const run = spawnSync(
    "npx",
    ["wrangler", "d1", "execute", DATABASE, "--remote", "--json", "--command", sql],
    { encoding: "utf8", cwd: fileURLToPath(new URL(".", import.meta.url)) },
  );
  if (run.status !== 0) throw new Error((run.stderr || run.stdout || "wrangler failed").trim());
  return JSON.parse(run.stdout)[0].results;
}

async function main(args) {
  const queries = parseQueries(readFileSync(new URL("./stats.sql", import.meta.url), "utf8"));
  if (args.includes("--list")) {
    for (const q of queries) console.log(`${q.name}\t${q.title}`);
    return;
  }
  const unknown = args.filter((name) => !queries.some((q) => q.name === name));
  if (unknown.length) throw new Error(`No such query: ${unknown.join(", ")}. Try --list.`);
  const api = {
    token: process.env.CLOUDFLARE_API_TOKEN,
    account: process.env.CLOUDFLARE_ACCOUNT_ID,
    database: process.env.D1_DATABASE_ID,
  };
  const useApi = Boolean(api.token && api.account && api.database);
  for (const q of queries.filter((q) => args.length === 0 || args.includes(q.name))) {
    console.log(`\n${q.name}: ${q.title}`);
    const rows = useApi ? await queryApi(q.sql, api) : queryWrangler(q.sql);
    if (rows.length === 0) console.log("(no rows yet)");
    else console.table(rows);
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main(process.argv.slice(2)).catch((error) => {
    console.error(error.message);
    process.exit(1);
  });
}
