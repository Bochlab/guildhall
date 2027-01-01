// Only these operations are supported for integrations. Session-only pages share
// the router, so membership there alone does not make a route public.
const operation = (result, options = {}) => ({ result, status: 200, errors: [], ...options })
const key = (result, options) => operation(result, { access: "key", ...options })
const write = (input, example) => operation("empty", { input, example, status: 204, errors: [400, 404, 409] })
const notebook = { viewer: 17, version: 4, revision: 0, notes: "First run", report: "" }
const times = { since: "time", until: "time" }
const bool = "`true`, `false`"
const uuid = "559f1169-ed15-452a-87d2-e5998122c04c"
const agent = { objectType: "Agent", account: { homePage: "https://guildhall.invalid/person", name: uuid } }
const activity = "https://guildhall.invalid/cmi5/lms/a24ef6b3-c88a-40e0-9260-e38f4923c0da/au/0"
export const contract = {
  "GET /api/me": key("Me"),
  "GET /api/live": operation("Health", { access: "public" }),
  "GET /api/ready": operation("Health", { access: "public", errors: [503] }),
  "GET /api/forge": key("Forge"),
  "GET /api/forge/instructions": key("Markdown"),
  "GET /api/forge/skills": key("ZIP"),
  "GET /api/forge/skills/{name}": key("Markdown", { errors: [404] }),
  "POST /api/forge/projects": key("Imported", { input: "ProjectCreate", status: 201, errors: [400, 409] }),
  "POST /api/forge/archives": key("[]Imported", { query: { base: "`<folder>@<revision>`" }, errors: [400, 408, 409, 413, 422, 503] }),
  "GET /api/forge/projects/{id}": key("ProjectDetail", { errors: [404] }),
  "GET /api/forge/projects/{id}/progress": key("ProjectProgress", { errors: [404] }),
  "GET /api/forge/projects/{id}/revisions": key("[]Revision", { query: { below: "number" }, errors: [404] }),
  "GET /api/forge/projects/{id}/files/{revision}/{path...}": key("bytes", { errors: [404] }),
  "GET /api/forge/projects/{id}/compare": key("[]FileChange", { query: { from: "number, required", to: "number, required" }, errors: [400, 404] }),
  "POST /api/forge/projects/{id}/save": key("ProjectRevision", { input: "ProjectSave", optional: ["files", "deleted", "note"], errors: [400, 404, 409, 413, 503] }),
  "POST /api/forge/projects/{id}/restore": key("ProjectRevision", { input: "ProjectRevision", errors: [404, 409] }),
  "POST /api/forge/projects/{id}/release": key("Release", { input: "ProjectRevision", omit: ["revision"], errors: [404, 409] }),
  "GET /api/forge/releases/{id}": key("Release", { errors: [404] }),
  "POST /api/forge/releases/{id}/test": key("Range", { input: "ReleaseTest", optional: ["unit", "workstation"], status: 202, errors: [404, 409, 503] }),
  "POST /api/forge/tests/{id}/solved": key("empty", { input: "SubmitRequest", optional: ["answers"], status: 202, errors: [404, 409] }),
  "POST /api/forge/ranges/{id}/destroy": key("empty", { status: 202, errors: [404, 409] }),
  "GET /api/forge/scenarios": key("[]Scenario"),
  "GET /api/forge/scenarios/choices": key("[]Scenario"),
  "POST /api/forge/scenarios": key("Created", { input: "Scenario", omit: ["id", "target", "vms", "ram", "pilot", "style", "task"], errors: [400] }),
  "GET /api/org": key("OrgSite"),
  "GET /api/org/chart": key("OrgChart"),
  "GET /api/work-roles/{id}/holders/page": key("Holders", { query: { search: "string", only: "string", limit: "number" }, errors: [404] }),
  "GET /api/org/{id}": key("OrgPage", { errors: [404] }),
  "GET /api/org/{id}/people/page": key("OrgPeople", { query: { search: "string", only: "string", limit: "number" }, errors: [404] }),
  "GET /api/work-roles/{id}": key("WorkRole", { errors: [404] }),
  "GET /api/work-roles/{id}/people/{person}": key("[]RoleEvent", { errors: [404] }),
  "POST /api/org/{id}/teams": key("Created", { input: "OrganizationRequest", omit: ["retired"], optional: ["description"], status: 201, errors: [400, 404, 409] }),
  "POST /api/org/{id}": key("empty", { input: "OrganizationRequest", status: 204, errors: [400, 404, 409] }),
  "POST /api/org/{id}/levels": key("empty", { input: "LevelsRequest", status: 204, errors: [400, 404, 409] }),
  "POST /api/org/{id}/roles": key("Created", { input: "WorkRoleRequest", omit: ["archived", "revision"], optional: ["description", "category", "kind", "levelIds"], status: 201, errors: [400, 404, 409] }),
  "POST /api/work-roles/{id}": key("empty", { input: "WorkRoleRequest", omit: ["levelIds", "kind"], optional: ["category"], status: 204, errors: [400, 404, 409] }),
  "POST /api/org/{id}/people": key("[]Change", { input: "ChangeRequest", optional: ["check"], errors: [400, 404, 409] }),
  "GET /api/settings": key("Settings"),
  "POST /api/settings/watchers": key("empty", { input: "WatchersRequest", status: 204, errors: [400] }),
  "POST /mcp": key("RPC", { errors: [400, 404, 405, 408, 413, 503] }),
  "GET /xapi/about": operation("About", { access: "public" }),
  "GET /xapi/statements": operation("Statements", { access: "reader", errors: [400, 404], query: {
    cursor: "UUID", statementId: "UUID", voidedStatementId: "UUID", agent: "JSON", verb: "IRI", activity: "IRI", registration: "UUID",
    related_agents: bool, related_activities: bool, ...times, ascending: bool, limit: "number", format: "string", attachments: bool,
  } }),
  "GET /xapi/activities": operation("Activity", { access: "reader", query: { activityId: "IRI, required" }, errors: [400], sample: { objectType: "Activity", id: activity } }),
  "GET /xapi/agents": operation("PersonResult", { access: "reader", query: { agent: "JSON, required" }, errors: [400],
    params: { agent: JSON.stringify(agent) }, sample: { objectType: "Person", account: [agent.account] } }),
  "GET /api/ludus/sources": operation("LudusSources", { query: { source: "string" }, errors: [400, 404, 502], sample: { sources: [] } }),
  "GET /api/learn/courses/{slug}/notebook": operation("CourseNotebook", { errors: [404] }),
  "POST /api/learn/courses/{slug}/notebook": write("CourseNotebook", notebook),
  "GET /api/assignments/{id}/rubric": operation("CampaignPortfolio", { errors: [404], sample: {} }),
  "POST /api/assignments/{id}/rubric": write("CampaignRubric", {
    instructions: "Explain how you verified the restore.", passMark: 70, gates: ["The restored files match."],
    sections: [{ title: "Recovery", weight: 100, minimum: 50, criteria: [
      { key: "proof", title: "Evidence", guide: "Include a checksum.", max: 10, source: "manual" },
    ] }],
  }),
  "GET /api/classes/{id}/progress": operation("ClassProgress", { errors: [404], sample: { courses: [], members: [], campaigns: [] } }),
  "GET /api/assignments/{id}/portfolios/{person}": operation("CampaignPortfolio", { errors: [404], sample: { revision: 1, text: "Checksums match." } }),
  "POST /api/assignments/{id}/portfolios/{person}": write("MarkingRequest", { revision: 1, marks: { proof: 8 }, gates: [true], feedback: "Include both hashes.", release: false }),
  "GET /api/learn/campaigns/{id}/portfolio": operation("CampaignPortfolio", { errors: [404], sample: { revision: 0, text: "" } }),
  "POST /api/learn/campaigns/{id}/portfolio": write("PortfolioRequest", { revision: 0, text: "Checksums match." }),
  "GET /api/audit": operation("AuditPage", { errors: [400], query: {
    action: "string", principal: "string", target: "string", outcome: "string", correlation: "string", ...times, limit: "number", before: "number",
  } }),
  "POST /api/records/exports": operation("RecordExport", { input: "RecordExportRequest", optional: ["filters"], status: 201, errors: [400, 404] }),
  "GET /api/records/exports/{id}": operation("RecordExportPage", { errors: [400, 404], query: { after: "number", limit: "number" } }),
  "GET /api/records/exports": operation("[]RecordExport", { sample: [] }),
  "GET /api/records/exports/{id}/file": operation("NDJSON", { errors: [404] }),
  "GET /api/records/actors": operation("ActorMap", { query: { person: "number", after: "string", limit: "number" }, errors: [400] }),
  "GET /launch/{release}/{unit}": operation("HTML", { access: "LMS", params: {
    endpoint: "https://lms.example.com/xapi/", fetch: "https://lms.example.com/token", actor: JSON.stringify(agent), registration: uuid, activityId: activity,
  }, query: { endpoint: "URL, required", fetch: "URL, required", actor: "JSON, required", registration: "UUID, required", activityId: "IRI, required" } }),
}
