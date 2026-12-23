# Testing

What costs time once in the tests and the tools. The commands are in [CONTRIBUTING.md](../../CONTRIBUTING.md). Add what you learn.

## On a Mac

Every suite runs there, with Go, Node, and Docker through Colima (`brew install colima docker docker-buildx docker-compose`). Docker finds Buildx and Compose in `~/.docker/cli-plugins`; without Buildx no image builds.

- Colima shares only the folders under `mounts` in its `colima.yaml`: the checkout, its worktrees and `/var/folders` have to be there. A change needs a restart of Colima, which stops every container in it.
- Docker's `--network host` is the network of its VM, so the ADL server runs in a container there (`test/adl/server.sh`).
- The disk takes `A.md` and `a.md` for one file, and Apple's `xmllint` refuses very long decimals. The two checks that need otherwise are skipped there, so they need a run on Linux.

## The site

`node site/build.mjs` makes the site from the README, `docs/` and `site/`, into `dist/site`. `npm --prefix web run site` builds it and checks it.

## Traps in the tests

- **`scripts/test.sh` says "the counts differ"**: a test left a Docker object behind, or another project started one meanwhile. The list names it. Label what is ours `guildhall.test=$GUILDHALL_TEST_RUN`.
- **Browser flows fail with "Unknown system error -122"**: the checkout is on a `/tmp` with a quota, and traces filled it. Use a folder on a disk.
- **axe says nothing about contrast on a gradient**: it cannot measure there and files the text under `incomplete`. `checkAxe` in `web/e2e/check.ts` paints flat colors for it, and `web/src/look.test.ts` holds the contrast on the gradients.
- **"Route is already handled!"**: a handler that calls `route.fetch()` was removed while it ran. End with `page.unrouteAll({ behavior: "wait" })`.
- **A fake TLS server shows httptest's certificate**: `StartTLS` adds its own when `Certificates` is empty. Wrap the listener as `internal/ludus/fakeludus` does.
- **A wait for animations never ends**: a paused one never finishes, so keep the wait bounded.
- **Headless Chrome never returns** from a page with an open stream when it runs with `--virtual-time-budget`, and hung copies fill the memory. Use `timeout`.
- **The live suite says "the Ludus user guildhallp1 exists"**: another Guildhall uses that Ludus. Use one that no other does.

## The conformance suites

`scripts/test.sh adl-all` runs three suites against Guildhall on SQLite, and `adl-postgres` on Postgres. `test/adl/` has their images, adapters and pins.

| Suite | Pin | Result |
|---|---|---|
| ADL's cmi5 LMS Test Suite, `lts/` in [adlnet/CATAPULT](https://github.com/adlnet/CATAPULT) | `806c0ba` | 87 of 87 |
| [ADL's LRS conformance suite](https://github.com/adlnet/lrs-conformance-test-suite), for xAPI 1.0.3 | `5bc232d` | 1365 of 1365 |
| A Range Unit launched by CATAPULT's player, an LMS of its own, with SQL LRS as its record store | the same, `lrsql:v0.9.13` | passes |

- **`TestADLServer`** (build tag `adl`) is the server the first two use. Its extra listener imports, approves, launches, waives and abandons.
- **The LRS suite needs a credential that writes and reads everything, and Guildhall gives nobody one.** The test build adds it, held to one registration. Validation, storage and queries are the same as everywhere, but cmi5's rules on what an activity may say are skipped. So an installed Guildhall is not a general LRS: outside systems only read, and an activity may do only what cmi5 lets it do in its own session. No statement is ever voided there.
- `test/adl/lrs.failing` lists the cases that may fail, which is none. The run fails when the failing cases differ from it either way. `WHY=1` prints each reason.
- The cmi5 suite skips tests for what an adapter says it does not have (`hasWaive`, `hasAbandon`), so a green run counts only when all 87 ran.
- Its Chromium 92 needs `--no-sandbox`, `--disable-gpu` and no `devtools`, and its webpack needs `NODE_OPTIONS=--openssl-legacy-provider`.
- A failed navigation puts the launch URL, with its one-use fetch link, into the log. `test/adl` filters it.
