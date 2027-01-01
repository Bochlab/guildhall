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
  list_scenarios: [{ search: "intranet" }, 'Scenario 4: "The intranet is down", from Network basics v2 · Three faults · Small network · 1.0.0. Its briefing: "Staff cannot reach the intranet. Start on Kali and restore the site."\n'],
  list_scenario_starts: [{ search: "small network" }, "Practice, not graded: Small network · 1.0.0. design=3. Each participant gets 3 VMs with 10 GB of memory.\n"],
  create_scenario: [{ design: 3, name: "First look around", description: "You join a new team today. Start on the Kali desktop and draw a map of every machine you can reach.", minutes: 40 }, "Scenario 5 is made. An Instructor or trainer schedules it in Teach > Simulations; no tool does."],
  list_organizations: [{}, "Organization 3: Harbor Security Operations, people 24, in none of its teams 2\n  - Level 1: Basic\n  - Work Role 9: Host Analyst, Basic, people 4, asking 1, trainers 2\n  Team 5: Night Shift, people 8, in none of its teams 8\n"],
  read_organization: [{ organization: 3 }, "Class 4: Autumn Intake, learners 12\n2026-12-20 assigned Host Analyst, Basic for Person 17, Sam Reyes <sam@example.com> by olive@example.com\n"],
  list_people: [{ organization: 3, work_role: 9 }, "Person 17, Sam Reyes <sam@example.com>. Teams: Night Shift. Work Roles: Host Analyst, Basic\n"],
  read_work_role: [{ work_role: 9 }, "Work Role 9: Host Analyst, Basic, in Harbor Security Operations. Reads what happens on a computer.\nTrainer: Person 21, Theo Marsh <theo@example.com>\nPerson 17, Sam Reyes <sam@example.com>: active, 2026-12-20 assigned by olive@example.com\n"],
  read_chart: [{}, "Organization 3: Harbor Security Operations, people 24\n  - Work Role 9: Host Analyst, Senior, people 4\n  Team 5: Night Shift, people 8\n    Person 17, Sam Reyes <sam@example.com>. Has: Host Analyst, Senior\n"],
  list_holders: [{ qualification: 9, team: 5 }, "Work Role Host Analyst, in Harbor Security Operations\nLevel 8: Basic, people 6\nLevel 9: Senior, people 4\nPerson 17, Sam Reyes <sam@example.com>, Senior. Teams: Night Shift. Also has: Team Lead\n"],
  read_readiness: [{ organization: 3 }, "Work Role 9: Host Analyst, Senior\n  Harbor Security Operations 3: ready 2, on the way 2, needs 3 (of its own 0), missing 1, for 0 of them nobody yet\n  Harbor Security Operations / Night Shift 5: ready 2, on the way 2, needs 3 (of its own 3), missing 1, for 0 of them nobody yet\n"],
  read_skillbook: [{ work_role: 9 }, "Skillbook of Work Role 9, Host Analyst, Senior, in Harbor Security Operations\n\nVersion 2, in use: version_id 31, revision 4, line items 1\nHosts:\n- Line 210, line_revision 1: Find what started a process, and show how you know.\n"],
  read_way: [{ work_role: 9, person: 17 }, "Person 17, Sam Reyes <sam@example.com> in Work Role 9, Host Analyst, Senior: Skillbook open, training 1 of 1, signed 1 of 2, Qualified 2026-12-21\nTraining, course Linux basics: passed\nLine item 210, signed 2026-12-28 by alex@example.com: Find what started a process, and show how you know.\n"],
  list_standings: [{ organization: 3, stage: "signing", quiet_days: 30 }, "Person 17, Sam Reyes <sam@example.com>, in Work Role 9, Host Analyst, Senior: Skillbook open, training 1 of 1, signed 1 of 2, Qualified 2026-11-21. Last change 2026-11-28\n"],
  list_training: [{}, "Path 2: First weeks. Courses: Linux basics\nScenario 5: First look around\n"],
  set_training: [{ work_role: 9, path: 2, scenarios: [5], revision: 3 }, "The training is set."],
  suggest_line_items: [{ work_role: 9, version_id: 31, revision: 4, changes: [{ section: "Hosts", text: "Write up an intrusion so that the day shift can go on with it.", reason: "The shifts lost a case last month." }] }, "It is in the version being prepared. A person looks at it in Org, sends it to be approved, and somebody who changed none of it approves."],
  set_target: [{ team: 5, work_role: 9, needs: 3, was: 0 }, "It needs 3."],
  list_accounts: [{ organization: 3, search: "lee" }, "Person 23, Lee Park <lee@example.com>\n"],
  change_people: [{ organization: 3, do: "join", target: 5, people: [{ id: 17 }] }, "Nothing is changed yet. Show your person this, then call again with confirm and each seen.\nPerson 17, sam@example.com: would change, from in none of its teams to Night Shift (seen \"...\")\n"],
  make_team: [{ in: 3, name: "Night Shift" }, "Made team 5."],
  read_settings: [{}, '{\n  "watchersShown": true\n}'],
  show_watchers: [{ shown: "no" }, "Participants are no longer shown who only watches their screen."],
  make_work_role: [{ organization: 3, name: "Host Analyst", description: "Reads what happens on a computer.", levels: [1, 2] }, "Made Work Role 9. list_organizations shows each of its levels."],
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
