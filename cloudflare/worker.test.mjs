import test from "node:test";
import assert from "node:assert/strict";
import { parseAgent } from "./worker.js";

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
