import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import test from "node:test"
import { reference } from "./reference.mjs"

const source = readFileSync("docs/api.md", "utf8")
for (const [name, before, after] of [
  ...["GET", "POST"].map(method => [method + " notebook", method + " /api/learn/courses/{slug}/notebook", method + " /api/invented"]),
  ["missing", "`GET /api/live`", ""],
  ["duplicate", "`GET /api/live`", "`GET /api/live`\n\n### Again\n\n`GET /api/live`"],
  ["nested", "### Is it running", "#### Is it running"],
  ["orphan", "### Is it running", ""],
  ["field from another operation", "| `slug` | string", "| `viewer` | string"],
  ["wrong type", "| `slug` | string", "| `slug` | number"],
  ["required", "| `slug` | string, required", "| `slug` | string"],
  ["query", "| `below` | number", "| `limit` | number"],
  ["result type", '"isAuthor": true', '"isAuthor": 17'],
  ["status", "successful save returns 204", "successful save returns 201"],
  ["error", "stale version or revision returns 409", "stale version or revision returns 418"],
  ["notebook field", "| `viewer` | number", "| `whoops` | string"],
  ["unexpected body", "Send a rubric", "| Body | Type | Description |\n|---|---|---|\n| `typo_key` | number | extra |\n\nSend a rubric"],
  ["conflict reported as success", "stale version or revision returns 409", "stale version or revision returns 204"],
  ["wrong request query", "?below=51", "?typo=yes"],
  ["wrong verb", "destroy -X POST", "destroy -X GET"],
  ["reader request", "records /activities", "records /missing"],
  ["protocol metadata", "Mcp-Name: list_projects", "Mcp-Name: read_project"],
  ["tool", "| `save_files` |", "| `write_files` |"],
]) test("rejects " + name, () => {
  const changed = source.replace(before, after)
  assert.ok(source !== changed)
  assert.ok(reference(changed).length)
})
test("accepts the public reference", () => assert.deepEqual(reference(source), []))
