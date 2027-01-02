# Architecture

Guildhall is a cyber training platform on [Ludus](https://docs.ludus.cloud): people launch Ranges, take Courses, CTFs and Exams in them, and Guildhall grades the work. This page is the overview. Each area has a page of its own with the decisions that hold there, and why. Words are in the [glossary](glossary.md).

When these pages and the code disagree, the code is what runs: fix the page in the same change.

## The parts

One Go server with the React UI built in, in one container:

| Part | Where | Job |
|---|---|---|
| Guildhall | `cmd/guildhall`, `internal/`, `web/` | everything people see, all rules, the background jobs, the WireGuard tunnel into Ranges, the console |
| cmi5 engine | `internal/cmi5` | the LMS and record store in the program: registrations, sessions, documents, statements, moveOn and satisfied |
| Database | `internal/db` | one SQLite file, or Postgres by URL: all of Guildhall's records, the statements among them |

Inside `internal/`: `api` (the JSON types, from which the page's are made), `db` (the schema and the queries), `jobs` (the background work), `clock` (a time that never goes back), `identity` (people, logins), `ludus` (API client), `tunnel` (the WireGuard client the grader and the remote desktop go through), `ranges` (launches, limits, access, grading), `org` (Organizations, Work Roles, Skillbooks, readiness), `catalog` (the Forge's projects, revisions and releases; Range designs, Courses, Dependencies, packages), `source` (reads an archive or a Git repository), `cmi5` (the engine), `lrs` (the readers from outside, and the copy to another record store), `lms` (launches by other LMSs, and what they are told), `check` (`guildhall check`, which sends a folder to the server to check), `mcp` (what people's own AI agents speak with Guildhall), `hosting` (the publisher site's address), `rdp` (carries a Workstation's remote desktop to the browser), `certs` (the HTTPS certificate of both ports), `backup` (one file out, and back into an empty installation), `audit`, `server` (HTTP). `internal/grader/guildhall_grader` holds the grader role Guildhall installs on Ludus, and `starter/` the starter content, laid out as a repository of its own. `starter.go` embeds its Range designs, roles and Courses, and lies at the root because Go embeds only what is below the file that asks. `ludus/fakeludus` and `fakevm` stand in for Ludus and Range VMs in tests, and `live` tests against a real Ludus by hand. `site/` makes the public site from the README, the guides and the API reference in `docs/`.

## What it is held to

**One program in one container, without special privileges, that manages a Ludus server from any machine by its URL and an admin key.** No other service has to run.

Known limits: one replica; grading needs UDP to the Ludus WireGuard port 51820; launches and the console need HTTPS.

## Programs come first

**What people would build on or automate has an API and MCP from its first pull request.** Not every route: most only draw one page or press one button, and stay private. Ask what somebody would do with it outside Guildhall, and offer it in this order:

| | What | Today |
| --- | --- | --- |
| 1 | **Results to read**: where people stand, for a dashboard, a report or another system | what people did in Courses, as [xAPI statements](../api.md#learning-records), and an Organization's people, teams, Work Roles, Skillbooks and readiness, with how far each person is. Next: standing in a Course and a Class that belong to no Work Role |
| 2 | **Work that repeats or comes in bulk** | content in the Forge; people, teams, Work Roles, their training, Skillbook drafts and targets of an Organization |
| 3 | **Things done now and then** | only when somebody has a use for it |
| never | signing in, naming who holds power, letting people in, approving, signing, publishing, erasing, and a learner's own work | a person does these |

What is offered has, together:

1. an operation in the [API reference](../api.md), with an example that `site/reference.mjs` checks against the types and handlers. Offer the answer somebody needs in one read, not the pieces a page is drawn from;
2. a kind of API key that opens it: `keyRoutes`, `orgLookRoutes`, `orgKeyRoutes`, `orgEditRoutes` or `settingsRoutes` in `internal/server/forge.go`. A key opens one area, acts as its person with fewer rights, and reading and changing are separate where somebody would want to only read;
3. an MCP tool where an agent would use it (`internal/mcp`). A tool sends the same requests with the same key, so it can do nothing the API cannot. One that changes several things shows what it would do first.

## Decisions

Each has its reason. When a better way exists, change the code and its page together. Do not drop a security safeguard or a grading rule by accident.

| Area | What it decides |
| --- | --- |
| [Ranges and Ludus](ranges.md) | the Ludus connection, launches, deletes, access to a Range, limits |
| [People and rights](people.md) | sign-in, sessions, roles, which route is open to whom |
| [Content and the Forge](forge.md) | projects, revisions, Test runs, approval, releases |
| [Grading](grading.md) | Checks, Submits, Exams, CTFs, Campaigns |
| [Courses and records](cmi5.md) | the cmi5 LMS, xAPI statements, record readers, other LMSs |
| [The publisher site](publisher-site.md) | packages of other publishers, on an origin of their own |
| [The web app](web.md) | the six sites, live pages, what the browser loads |
| [Running it](operations.md) | the audit, connections, backups, the database, packaging |

[Organizations, Work Roles and Skillbooks](organizations.md) says what is built of them and what comes next.

For facts instead of decisions, see [What Ludus does](ludus.md) and [Testing](testing.md).

## The project

- Apache-2.0. Go with an embedded React UI, generated API types and SQL, and as few dependencies as possible. Each one that ends up in the binary has its reason [below](#dependencies); a new one needs one there.
- **The site** (`site/`) is plain files made by one Node script, with the Markdown and highlighting packages the web app already has, and the app's own fonts, tokens and art. Every link in it is relative, so it works at any address and below any path, and it loads nothing from elsewhere. One page has a script of its own, the drawing of [`how-it-works/`](organizations.md#the-public-page), and is complete without it. `site/pictures.mjs` says which site of Guildhall a picture shows: that gives it its frame, and a picture without an entry stops the build. The search reads one file of the site, `search.json`, when a visitor first opens it. `site/check.mjs` holds the links, anchors and pictures of the README, the docs and the site, the version they name, the search, and axe at 390, 1024 and 1440 px. A push of text to `main` publishes it until there is a release, and then each release does (`.github/workflows/pages.yml`).
- **What programs may rely on** is the [API reference](../api.md). The site compares the public operations in `site/contract.mjs` with `keyRoutes`, `orgLookRoutes`, `orgKeyRoutes`, `orgEditRoutes` and `settingsRoutes`, the other routes marked `// reference`, xAPI reader resources and the LMS launch page. The marker grants no access. Internal UI routes stay private by default. Pages, navigation and search use those operations and the tools declared in `internal/mcp/tools.go` and `internal/mcp/org.go`. Update field meanings, limits and examples with their handlers.

## Dependencies

Those Guildhall names itself. What they bring along is in `go.sum` and `web/package-lock.json`.

| Go module | Why it is here |
| --- | --- |
| `github.com/coreos/go-oidc`, `golang.org/x/oauth2` | single sign-on: finding the provider, checking the signature of what it says, trading the code |
| `github.com/hashicorp/hcl`, `github.com/zclconf/go-cty` | read a template's Packer files as Packer does, to know what Ludus will call it. `go-cty` holds the values `hcl` gives |
| `github.com/jackc/pgx` | Postgres |
| `modernc.org/sqlite` | SQLite without C, so that the binary builds for each platform and needs nothing on it |
| `github.com/masterzen/winrm` | Checks on Windows VMs: WinRM with a login sealed by NTLM, which Windows has on without an agent |
| `github.com/coder/websocket` | the socket on which the remote desktop of a Workstation reaches the browser. The standard library has none, and this one brings no other module |
| `golang.org/x/crypto` | SSH for Checks on Linux VMs and for private Git repositories, Argon2id for passwords |
| `golang.org/x/text` | Unicode normalization and case folding: which two names are one file elsewhere, and which language tags are valid |
| `golang.zx2c4.com/wireguard` | the tunnel into Ranges, inside the program, with no right on the host |
| `go.yaml.in/yaml/v3` | the files of Courses, Range designs and roles, with the line of each mistake. It is the YAML project's own continuation of `gopkg.in/yaml.v3`, which is no longer kept up |

| Browser package | Why it is here |
| --- | --- |
| `react`, `react-dom`, `react-router` | the pages and their addresses |
| `@tanstack/react-query` | what was read from the server: once for all who show it, again when it changed, with its error |
| `react-markdown`, `remark-gfm` | Course pages, as React elements and never as HTML text, so that a page an Author wrote can run nothing |
| `highlight.js` | colors in the code of a Course page |
| `@devolutions/iron-remote-desktop`, `@devolutions/iron-remote-desktop-rdp` | the remote desktop of a Workstation in the browser (IronRDP, Rust as WebAssembly): any window size and a clipboard. Only the console loads it |
| `@novnc/novnc` | the console while remote desktop does not answer: the VM's own screen |
| `yaml` | the Forge's forms: it alone tells where each value of a file is written, so a form can change that one and leave the rest. Only the Forge editor can load YAML and CodeMirror |
| `@tiptap/*` (on ProseMirror) | rich editing and undo in the Forge and the private notebook and portfolio writer. The build checks that Tiptap loads only behind these editors |
| `mdast-util-*`, `micromark-extension-gfm`, `node-diff3` | between a page's Markdown and that surface: the parser `react-markdown` uses, its writer, and the merge that keeps the lines nobody touched |
| `@codemirror/*`, `@lezer/highlight` | the text of a file: line numbers, search, folding, and marks and offers at the place that is typed at |
| `@xyflow/react` | the map of a Range, the way through a Course and the diagram editor: arrows between boxes, pressing and dragging them. The places are our own ([rich-ui.md](rich-ui.md)) |
| `lucide-react` | the icons, the common ones in one file |

`tygo` and `sqlc` make code (`go generate ./...`) and are not in the binary. The packages under `devDependencies` build and test the page.
