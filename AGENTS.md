# Guildhall

One Go program (`cmd/guildhall`, `internal/`) with a React UI (`web/`) built into it. It is in development and nothing is released: write no migrations, upgrade paths or compatibility code.

## Commands

    npm --prefix web ci && npm --prefix web run build    # first, as Go embeds web/dist
    go build ./cmd/guildhall
    go generate ./...                                    # after changing internal/api, the schema or queries.sql

    scripts/test.sh go ./internal/server -run TestALearnerReadsNoDeployLog
    scripts/test.sh go-postgres ./internal/server
    scripts/test.sh web theme.test
    scripts/test.sh e2e recovery.e2e.ts -g "Mark as read"

Run the tests your change affects; CI runs them all. A filter that matches nothing can still pass, so check that tests ran. Never edit generated files by hand.

## Rules

- Never print or commit API keys, WireGuard configs, Range credentials or Ludus user secrets.
- Develop against the fake Ludus of the tests. Ask before you change anything on a real Ludus server, use only its API or CLI, and never touch Proxmox.
- Keep the security safeguards, the grading rules and the tests that prove them. Change one only on purpose, and say so.
- Build the smallest thing that works. Add no service, and no dependency without a reason in the docs.
- Look at every page you change at 390, 1440 and 2560 pixels wide.
- When these docs and the code disagree, say so, and fix the docs in the same change.

## Read only what your change touches

| Change | Read |
| --- | --- |
| Anything you will send as a pull request | `CONTRIBUTING.md` |
| How the parts fit, and which decisions hold | `docs/dev/architecture.md`, which links one page per area |
| Calls to Ludus, the tunnel, the grader | `docs/dev/ludus.md` |
| A test that fails for no clear reason | `docs/dev/testing.md` |
| A page | `docs/dev/design/README.md` |
| A word on a page or in the API | `docs/dev/glossary.md` |
| `starter/` | its own `AGENTS.md` |
