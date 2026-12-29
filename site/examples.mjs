import { validInput } from "./reference.mjs"

const file = "courses/first-steps/start.md"
const project = 'Project 12: course first-steps, "First steps", revision 1 saved 2026-12-20 09:14:02 by sam@example.com'
const release = "Release 1 (id 7, revision 6) of course first-steps: testing.\n"
const examples = {
  list_projects: [{ search: "first" }, "No project."],
  read_instructions: [{}, "# Content for this Guildhall"],
  read_guide: [{ about: "course" }, "# Writing a Guildhall Course"],
  read_project: [{ project: 12 }, project + "\n\nFiles:\n- " + file + " (8 bytes)\n"],
  read_file: [{ project: 12, path: file, revision: 4 }, file + " in revision 4, 8 bytes. Its text begins below this line.\n\n# Start\n"],
  create_project: [{ kind: "course", name: "first-steps", title: "First steps" }, project + "\n\nFiles:\n"],
  save_files: [{ project: 12, revision: 4, files: [{ path: file, text: "# Start\n" }] }, "Saved as revision 5. Check found nothing wrong in revision 5.\n"],
  make_release: [{ project: 12, revision: 6 }, release],
  read_release: [{ release: 7 }, release],
  start_test_run: [{ release: 7, unit: "find-the-file" }, "The test run's Range is being deployed (its id is 41; read_release says which number people see)."],
  send_test_answers: [{ test_run: 3, answers: { owner: "sam" } }, "It is being graded. Look with read_release in a minute."],
  destroy_test_range: [{ range: 41 }, "The Range is being destroyed."],
}

const json = value => JSON.stringify(value, null, 2)
const fences = body => [...body.matchAll(/^```(\w+)\n([\s\S]*?)\n```/gm)].map(([, language, source]) => ({ language, source }))

// Use the same current request and response envelopes as the tested setup guide.
export function toolExamples(tool, transport) {
  const [args, text] = examples[tool.name]
  if (!validInput(tool, args)) throw Error("Invalid arguments for " + tool.name)
  const samples = fences(transport.body)
  const [headers, message] = samples.find(x => x.source.includes("Mcp-Name:")).source.split("\n\n")
  const call = JSON.parse(message)
  Object.assign(call.params, { name: tool.name, arguments: args })
  const reply = JSON.parse(samples.find(x => x.language === "json").source)
  reply.result.content[0].text = text
  return [
    { language: "http", source: headers.replace("Mcp-Name: list_projects", "Mcp-Name: " + tool.name) + "\n\n" + json(call) },
    { language: "json", source: json(reply) },
  ]
}

export const formats = {
  Markdown: "Markdown text. Save the response as a .md file.",
  ZIP: "Binary ZIP archive. Save it before extracting the folders.",
  bytes: "Raw file bytes. Keep the original file type.",
  empty: "No response body. Do not call json().",
  NDJSON: "Newline-delimited JSON. Parse one object per line.",
  HTML: "A browser page. The LMS supplies the launch parameters.",
  RPC: "JSON-RPC. Notifications return 202 with no body.",
}

export function operationExamples(op) {
  const samples = fences(op.body)
  const path = op.address.replace("{slug}", "first-steps").replace("{person}", "17").replace("{id}", "5").replace("{release}", "a24ef6b3-c88a-40e0-9260-e38f4923c0da").replace("{unit}", "one")
  const query = op.params ? "?" + new URLSearchParams(op.params) : ""
  const request = samples.find(x => op.result === "RPC" ? x.source.includes("Mcp-Name:") : x.language !== "json") ?? {
    language: "http", source: path + query + " HTTP/1.1" + (op.access === "reader" ? "\nAuthorization: Basic <base64 of key:secret>\nX-Experience-API-Version: 1.0.3" : "")
      + (op.example ? "\nContent-Type: application/json\n\n" + json(op.example) : ""),
  }
  const result = samples.find(x => x.language === "json") ?? (op.sample && { language: "json", source: json(op.sample) })
  return [request, result]
}
