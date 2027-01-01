# Testing

What costs time once in the tests and the tools. The commands are in [CONTRIBUTING.md](../../CONTRIBUTING.md). Add what you learn.

## On a Mac

Every suite runs there, with Go, Node, and Docker through Colima (`brew install colima docker docker-buildx docker-compose`). Docker finds Buildx and Compose in `~/.docker/cli-plugins`; without Buildx no image builds.

- Colima shares only the folders under `mounts` in its `colima.yaml`: the checkout, its worktrees and `/var/folders` have to be there. A change needs a restart of Colima, which stops every container in it.
- Docker's `--network host` is the network of its VM, so the ADL server runs in a container there (`test/adl/server.sh`).
- The disk takes `A.md` and `a.md` for one file, and Apple's `xmllint` refuses very long decimals. The two checks that need otherwise are skipped there, so they need a run on Linux.

## The site

`node site/build.mjs` makes the site from the README, `docs/` and `site/`, into `dist/site`. `scripts/test.sh site` builds it and checks it. Give each public method and path its own level-three heading in `docs/api.md`. Keep the heading stable for old links. The checks mutate the Markdown in memory, check the generated pages against the contract and exercise navigation, copy, search and the drawing of `organizations/` under a subpath. They read three pages without JavaScript too. The server test `TestDocumentedMCPRequests` replays the read-only HTTP examples with a disposable key. It also runs in `scripts/test.sh guides` for changes to text alone.

## What runs where

| When | What runs |
| --- | --- |
| Before a push, on your machine | `scripts/test.sh ci`: every suite a pull request runs |
| A pull request | The same suites, side by side. The check `test` passes when each passed, or was not needed |
| A merge to `main` | No tests: the ruleset asks for an up-to-date branch, so these files passed. `cache.yml` fills the caches of downloads and compiled Go code when `go.mod`, the UI's packages or the caches themselves change. `pages.yml` publishes the site, until there is a release |
| Each week | `holes.yml`: known holes in what we depend on. `weekly.yml`: all Go tests with the race detector, and five minutes of made-up input for each fuzz test |
| A version tag | `release.yml`: that `test` passed on these files, the known holes, that what it built starts, and its signatures, before the image gets its tag. [How to make one](operations.md#make-a-release) |

`scripts/test.sh needed` holds the one list of suites, and says which of them a change needs. Text alone (`docs/`, `site/`, Markdown at the top) needs the site's checks, the UI's tests, which try the editor on every page of text here, and the Go tests that read the guides. Pages of the UI and browser tests (`web/src/`, `web/e2e/`) leave out Postgres and the ADL suites, which run without the built UI. The Go tests on SQLite stay, as `internal/catalog` reads files that the Forge's editor wrote. The holes are looked for when a dependency or that look itself changes, and for a new version. A path it does not know runs everything. `deploy/ci_test.go` fails when a job in `ci.yml` runs something that is not on the list, so a new check is a new suite in `scripts/test.sh`.

For a stable release directly from a published candidate, `scripts/test.sh needed` checks the remote annotated tag against the base commit and checks that the candidate checksum file is publicly available. Only the exact replacement of the candidate version in all eight pin files and one new release note qualify. A missing proof, a mode change or any other edit to that promotion keeps the full run. Manual runs still exercise all suites.

A verified promotion keeps lint, the Compose stack, packaging and upgrade tests, guide checks, frontend tests that read Markdown, the site and dependency scans. It skips the full Go, browser and interoperability runs already covered by the candidate. The required GitHub check still demands both packaging jobs. The final binary embeds its version, so the tag workflow builds, signs and verifies it separately.

The job `changes` writes on the page of its run what a pull request does to the checks themselves: workflows, scripts, tests that are gone, moved, renamed or skipped (`scripts/test.sh guards <commit>`). Read it, and the diff of those files, before you approve a run from a fork and before you merge. It helps a reviewer and locks nothing, as a pull request brings its own copy of the workflow and the script.

A browser test that fails on GitHub leaves its trace, its picture and the server's log in the run's artifacts, for two weeks: `gh run download <run> -n e2e-<part>`, then `cd web && npx playwright show-trace <folder>/<test>/trace.zip`. Read them before anything is run again. A failure that comes and goes gets an issue with its trace. There are no automatic retries: they hide what is wrong.

## Browser test scope

Run shared checks once at 390 px and once at 1440 px in Guildhall’s single theme. Skip forced colors, light and dark system settings, reduced motion and repeated zoom checks in local reviews, CI and release testing. Keep readability, keyboard navigation and overflow checks at both widths. Test a specific layout bug where it happened, such as a Range panel hiding its controls on a short screen.

## How CI splits the work

Only the server tests change database engines. Each engine runs all of them: SQLite in one job and Postgres, which takes longer, in two. More jobs would each prepare the same things again and would not end before the browser tests. The first SQLite job also runs every other Go package, including the OpenSSH and XML checks. A failure in those packages still leaves the server tests a chance to report. Each job runs eight server tests at a time, as many as the test harness allows: they mostly wait. `scripts/test.sh ci` does the same in one go each.

The browser tests are type-checked by `scripts/test.sh web`, as Playwright runs them without a look at the types. An answer that a test makes up whole says what it is, as in `satisfies Range`, so a change of the API breaks it.

Playwright's usual `--shard` counts tests. A single test can check twenty pages. CI instead gives each of four jobs one role's page checks first, then assigns each remaining file to the job with the least estimated work. When a job keeps finishing last, add up the times Playwright prints for each file and round to ten seconds in `web/playwright.config.ts`. New files get a minute until measured. To inspect one job without running a test, use `cd web` and `GUILDHALL_E2E_SHARD=1/4 npx playwright test --list`. Together the four lists must match the unfiltered list exactly once.

The local `ci` command clears browser shard, external database and live-test settings before recording a pass. Use individual suites for those options. The web action restores the browser cache. Each browser suite installs Chromium if needed.

The caches on main hold downloads and compiled Go code, never a test result, a database or a trace. Only `cache.yml` writes the compiled code, from nothing each time; pull requests read it. A server test's compile took 43 seconds without it and 3 with it (four cores of a busy machine, December 2026). A release is compiled without it, by the Dockerfile. To rule it out as the cause of a failure, delete its entry (`gh cache delete`) and run the job again. A test result belongs to its code and platform. The release workflow requires a successful `test` check for the same files, including when the tag names the merge of a tested pull request.

## Traps in the tests

- **A generated query still contains a named parameter.** Keep spaces around comparisons in `internal/db/queries.sql`. With `s.id=@simulation`, a repeated parameter survived generation as literal SQL. Use `s.id = @simulation`, run `go generate ./...`, check the generated placeholders and exercise the query on both databases.

- **Health expects a 5 GB storage limit.** The tracking case in `admin.e2e.ts` sets it. Include both with `-g 'an Admin tracks Ranges|Health counts'` when filtering.
- **The disabled person test cannot find its account.** The logout case in `recovery.e2e.ts` creates that person. When filtering, include both with `-g 'a logout leaves|on a phone every control'`.
- **The phone test scrolls to the bottom but Save is still off screen.** Settings shows its heading while the Limits form loads. Wait for the form before scrolling so the browser measures the full page.
- **A dialog's keyboard check lists missed links from the page behind it.** Wait for the named dialog to be visible before calling `checkAll`. If the dialog loads during the check, the test has already counted the page's controls and the browser now keeps focus inside the dialog.
- **A Range is gone but its destroy job is still listed.** The runner removes the job after the Range record. Wait for that job by target before checking the queue. To check what an Admin can do during a person's deletion, hold the fake Ludus Range delete until the checks finish. The user delete holds the same claim that linking needs.
- **A `.made.json` file of the Forge's editor differs**: these say what the forms wrote and showed, for `yaml_edit_test.go` to read with the server's own reader. They come from the files in `web/src/sites/forge/edit/samples/`, never from `starter/`, so only a change of the editor or of a sample moves them. A Course or Range design that writes its YAML in a way no sample has needs a sample with it: nothing else compares the two readers. Look at the difference, take it with `scripts/test.sh web yaml.test Design.test --update`, and run `scripts/test.sh go ./internal/catalog -run 'TestTheServerReadsWhatTheFormsWrote|TestAFormShowsWhatTheServerReads'`.
- **A test says that `sshd` or `xmllint` is not installed**: the Git client is tested against OpenSSH, and `cmi5.xml` against its schema. Without them these checks are skipped, but fail where `CI` is set. On Debian and Ubuntu they are in `openssh-server` and `libxml2-utils`.
- **An LMS retry appears to be missing after restart.** A queued request can finish before `start` returns. Have the test LMS signal when it accepts the retried PUT. Counting calls after startup can miss that request and wait for an extra one.
- **A fixed wait in a Go test**: wait for the event instead. `rounds` waits for whole rounds of a sweep or a waiting job, `worked` for the jobs due on the runner's own clock, `waitsForWriter` for a new HTTP request waiting to write, and `triesFor` counts the tries for a claim (`internal/server/server_test.go`, `sessions_test.go`). Advancing the app's clock leaves the job runner's clock alone. Keep a timed check when silence is what it proves, time has to pass, or no hook sees a lock or connection.
- **Sign-ins in a server test never wait for one another**: `TestMain` lowers the cost of a password hash, and `internal/identity` tests the real one. Call `a.realCost()` once the people are there (`internal/server/signin_test.go`). A run with `GUILDHALL_TEST_SLOW_WRITE` keeps the real cost.
- **Browser flows fail with "Unknown system error -122"**: the checkout is on a `/tmp` with a quota, and traces filled it. Use a folder on a disk.
- **A click on Retry times out, though the button was there**: the page reads again by itself after an error of the server, so a failure that a test ends before the click can heal first, and Retry is gone. `failUntilRetry` in `web/e2e/staff.ts` ends it with the press.
- **A click waits "to be visible, enabled and stable" until the test ends**: the browser draws no frames, and Playwright compares two. It happened once on CI, after `checkAll` had changed the page's size and colors, and 700 rounds of those changes on two busy cores did not bring it back. `checkAll` now waits for a frame after each change, tries to wake a browser that draws none, and fails at once with the reason.
- **axe says nothing about contrast on a gradient**: it cannot measure there and files the text under `incomplete`. `checkAxe` in `web/e2e/check.ts` paints flat colors for it, and `web/src/look.test.ts` holds the contrast on the gradients.
- **axe opens a blank tab on every scan**: it combines results from multiple frames there. The browser flows use the single-document mode only while there are no child frames. That mode misses cross-origin frames, so if a frame appears during the scan the check runs again with frame support.
- **"Route is already handled!"**: a handler that calls `route.fetch()` was removed while it ran. End with `page.unrouteAll({ behavior: "wait" })`.
- **A fake TLS server shows httptest's certificate**: `StartTLS` adds its own when `Certificates` is empty. Wrap the listener as `internal/ludus/fakeludus` does.
- **A wait for animations never ends**: a paused one never finishes, so keep the wait bounded.
- **Headless Chrome never returns** from a page with an open stream when it runs with `--virtual-time-budget`, and hung copies fill the memory. Use `timeout`.
- **The conformance suite cannot find `server.log`** when it first reads the listening address. Create the log before starting the background shell, which may open its output too late.
- **The live stack depends on an undefined service "postgres"**: Compose can leave the optional dependency in its output after it leaves out the disabled profile. The test stack drops that reference before Compose reads it again.
- **The live suite says "the Ludus user guildhallp1 exists"**: another Guildhall uses that Ludus. Use one that no other does.

## Temporary space and cleanup

A full disk or quota can leave an incomplete archive, a failed Go build or a browser trace that ends early. Check free space, inodes and the account quota on the filesystem hosting the run. Choose an existing disk-backed directory with room for builds and fixtures. Docker needs its own free space too. Keep the checkout on disk for artifacts written under the checkout.

```sh
mkdir -p "$HOME/.cache/guildhall-tests"
export GUILDHALL_TEST_TMPDIR="$HOME/.cache/guildhall-tests"
df -h "$GUILDHALL_TEST_TMPDIR"
df -i "$GUILDHALL_TEST_TMPDIR"
scripts/test.sh clean
scripts/test.sh ci
```

Each suite makes a locked private folder there and sets both TMPDIR and GOTMPDIR for children. Without an override it uses TMPDIR, falling back to /var/tmp on Linux or the user's temporary folder on macOS. Colima must share the selected directory. After a crash, use the same root with `clean`. It skips active runs. A cleanup error names the run. Check its containers with `docker ps -a --filter label=guildhall.test=RUN`, substituting the reported name. Use the same filter with `docker volume ls`, `docker network ls` and `docker image ls -a`. Restore Docker access and retry cleanup. Never prune shared resources to fix a test.

On Linux with Docker, `scripts/test-isolation.sh` checks success, failure and termination, starts two independent fake stacks together and checks that separate Docker objects survive. To exercise the setup refusal cases with both creation masks, run the following from the root.

```sh
for mask in 022 077; do
  (umask "$mask"; scripts/test.sh go ./internal/server -v -run '^TestAStartRefusesASetupFileItCannotProtect$')
done
```

To reproduce a failed fixture write without filling the disk, build the server tests first. In Bash the subshell limits individual files to 16 MiB. Expect a failure preparing big.iso, before the server evaluates the folder.

```sh
scripts/test.sh go ./internal/server -c -o "$GUILDHALL_TEST_TMPDIR/server.test"
(cd internal/server && trap '' XFSZ && ulimit -f 16384 && "$GUILDHALL_TEST_TMPDIR/server.test" -test.run '^TestSubmitRefusesAFolderItCannotReadOrTrustWithTheReason$')
rm "$GUILDHALL_TEST_TMPDIR/server.test"
```

Report the commit, the suites selected by `scripts/test.sh needed` against the base, and any reused passes printed by `ci` for the same Git tree. After recovery, rerun `ci` on unchanged files. Check suite logs under the common Git directory in `guildhall-ci/<tree>`. Report skipped cases with reasons, including opt-in checks run separately. Use verbose Go output to see individual skips. A filter matching no tests provides no coverage.

## Measure a busy day

Run each engine alone with the same checkout, CPU budget and scratch disk. Record the commit, CPU, memory, Go version, GOMAXPROCS and other activity. Repeat on both revisions with the same measurement code and alternate their order. Compare successful request counts and latency distributions alongside failures and notifications. A single sample does not establish capacity.

```sh
GUILDHALL_LOAD=1 scripts/test.sh go ./internal/server -run '^TestLoad$' -v
GUILDHALL_LOAD=1 scripts/test.sh go-postgres ./internal/server -run '^TestLoad$' -v
```

The disposable SQLite database uses WAL with synchronous FULL. The PostgreSQL 18 test container uses memory storage with fsync, synchronous_commit and full_page_writes off. These settings make the two samples unsuitable for comparing durable production databases.

The fixture has 300 learners, five instructors, one Admin, 30 Courses and a simulated Range deployment. After 100 pages read their initial answers and two progress streams connect, allow ten seconds of warm-up. Over at least 25 seconds, four learners submit work while an instructor releases marks for four others and an Admin changes the roster. Each round holds a database write for 100 ms. Both observers reconnect halfway through. Each must receive the tag of the updated progress page and see the expected members and portfolio states.

HTTP totals cover probes, page refreshes, progress reads and writes. Streaming subscriptions are counted separately. Initial snapshots do not count as changes. Only complete answers with the expected status enter throughput and latency percentiles. Check attempts, status codes, failure stages, timeouts and short reads before interpreting timings. Query counts cover the server, while sampled heap use and allocation rate cover the entire test process, including clients.

## Measure what an AI agent makes of our guidance

`scripts/agent-test.mjs` asks Claude Code for a small Course with a Range design of its own, in one line, and gives it only Guildhall's MCP tools and a way to sign in to a test Range. The script plays the person: it publishes a Range design whose Test run passed, lets a new role in, and says "go on" after each deploy. It passes when Check finds nothing wrong in the Course, a Test run of the Course passed, its own Range design is published, and the agent published nothing. The person acts only on the projects that the agent began.

It costs about a dollar and a quarter of an hour, and deploys real Ranges, so no suite runs it. Run it after a change to the instructions, the skills, the tools or what Check says, against a Guildhall of its own that is connected to a test Ludus, with the ready-made content published. Compare the last lines: how many saves had something wrong that the agent could help, how many messages and which tools it took.

```sh
GUILDHALL_URL=http://localhost:8080 GUILDHALL_ADMIN=admin@example.com GUILDHALL_PASSWORD_FILE=/path/to/password \
LUDUS_SSH=root@ludus.example.internal node scripts/agent-test.mjs
```

A finished attempt is an example to copy, so delete its projects before the next. `AGENT_MODEL` names another model, and an argument another request, which must also ask for a Range design of its own. The logins of the test Ranges are in the agent's log and, for a moment, in the list of processes. One pass is one sample: an agent does not do the same thing twice.

## Check the packaged app

Run `scripts/test.sh stack` from a checkout on Linux with Docker and Compose. This builds the checkout, starts the packaged app with SQLite and fake Ludus, checks both ports and the record store, and removes what it started. CI does this in the package job, before a release is tagged. No live account or fixed host ports are needed. Separate runs can overlap. Each has its own project, image, temporary data and loopback ports.

## Check the files of a release

Run `scripts/test.sh package` on Linux on amd64 with Docker, Helm and Podman. It makes the archives, the chart and the image for both processors as the release workflow does, and checks their contents, versions, checksums and licenses. Then it installs the archive in a guest with systemd, a Podman container without root, and does what goes wrong there: a damaged or incomplete package, a second update at once, a backup that fails, and a kill between the new program and the restart. Each must leave the records, the settings and a running Guildhall, and the same command must finish the work afterwards. A second guest takes over from the backup. CI does this in the job `release`. Docker must build for both processors at once: with the containerd image store, or after `docker buildx create --use --bootstrap`.

The host's half, `deploy/proxmox.sh`, needs a Proxmox VE host: `deploy/proxmox_test.go` runs it among stand-ins for the host's commands, which shows its choices and what it says, not that Proxmox does it. After a change to it, make a container on a real host, upgrade it by its number, stop one of each with Ctrl-C, and delete it. A container's name reaches DNS with its lease, so give a test another `--hostname` where a Guildhall runs already. The wizard's scripts have [a check of their own](../../deploy/proxmox/README.md#after-a-change).

For browser work, use `scripts/test.sh e2e` with the file you changed. Use a separate checkout per concurrent edit so that builds do not overwrite one another's UI. Keep live credentials out of ordinary development. Use the read-only check below when the question is about the actual server.

## Check a live test environment

The normal tests use the fake Ludus. Before the live suite in `internal/live` starts a Range on a real one, this check says whether it can. It only reads: that the certificate is the trusted one, that Ludus is new enough, that the key is an admin's, and that the templates the live tests deploy are built.

**Set up a workstation.** The check needs a checkout, the Go version in `go.mod` and a way to the Ludus API (TCP 8080), and no UI build. The live suite needs Docker and UDP 51820 too. Keep these in a secret manager, not in the checkout, a shell profile or a command line:

| Variable | Value |
|---|---|
| `LUDUS_URL` | such as `https://ludus.example.internal:8080` |
| `LUDUS_API_KEY` | the key of an [admin user made for the live tests alone](../ludus.md#make-an-admin-user-for-guildhall), on a Ludus no other Guildhall uses |
| `LUDUS_TLS_FINGERPRINT` | the SHA-256 fingerprint, [read on the Ludus server itself](../ludus.md#enter-the-url-and-the-key) |
| `LUDUS_CA_FILE` | in place of the fingerprint: the absolute path of a PEM file with the CA that issued the certificate. Set only one of the two |

**Run it.** Let the secret manager start this command with those variables in its environment, or open a shell that has them:

```sh
GUILDHALL_LIVE_CHECK=1 scripts/test.sh go ./internal/live -v -run '^TestLiveEnvironment$'
```

Do not set `GUILDHALL_LIVE` for it: that lets the live tests change the server.

**Read the result.** It worked when the output has `--- PASS: TestLiveEnvironment` and a line that starts with `ready:`. `SKIP` means that `GUILDHALL_LIVE_CHECK=1` did not arrive, and `no test has this name` that the filter is wrong: neither checked anything. A failure names the variable or the template to look at, and never shows the address, the key or what the server answered.

**Compare the fake with it.** `internal/live/contract_test.go` holds what Guildhall relies on where a Ludus surprised it before, such as an email that only one user may have. The fake must give those answers in every run. Ask the real one before a release, and after an update of Ludus. This changes the server: it makes two users, a Range that it deploys for some seconds and a template, and removes them again. A run that is interrupted or times out leaves them: delete the Ranges, users and template whose names start with `CA`, `CB`, `contracta`, `contractb` and `contract-` through Ludus. With the same variables:

```sh
GUILDHALL_LIVE_CONTRACT=1 scripts/test.sh go ./internal/live -v -run '^TestLudusAnswersAsWrittenDown$'
```

When an answer differs, write the new one down, make the fake give it, and see what else fails. Two Ranges made at once are not in it: on a real server that can leave a bridge down, so Guildhall never does it, which `TestRangesAreCreatedInLudusOneAtATime` holds.

**Get the connection back.**

- On a new workstation, give the command the same entries from the secret manager. There is nothing else to restore.
- When the key is lost or refused, [make a new one](../ludus.md#replace-the-key). That ends the old one at once, so update the entry in the secret manager and whatever else uses that user.
- When the certificate does not match, read the fingerprint again on the Ludus server itself. Never take over the one the workstation sees: that is what the check protects against.

Then run the check again. The live tests use the same fingerprint or CA, including in the Compose stack. The container reads the CA through a read-only mount, so its user (65532) needs read access to that file.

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

## Rehearse an assessment rollback

For a release rehearsal, prove that what the previous release recorded survives the upgrade, and that going back works. An older program refuses a newer database, so each release writes its own records:

1. In a worktree of the previous tag, run `GUILDHALL_TEST_KEEP=/path/records.json scripts/test.sh go ./internal/server -run '^TestAssessmentRestore$' -v`. Tags before v0.4.0 do not know this setting.
2. Here, run the same test with `GUILDHALL_TEST_PREVIOUS` as the absolute path of the verified program of that release, and `GUILDHALL_TEST_PREVIOUS_RECORDS` as the path of the file.
3. Repeat both with `go-postgres` and a file of its own.

The previous program restores its records and makes the backup before the upgrade. This one restores that, compares every value the previous one answered with, and writes to the upgraded copy. Then the backup goes into another empty installation with the previous program. An answer may have gained fields, and may have lost or changed none. Check the version it reports. Ordinary CI runs the fixture without an external executable. Its packaging test uses two version labels to exercise interruption, retry and recovery in guests.
