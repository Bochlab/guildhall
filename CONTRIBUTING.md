# Contributing to Guildhall

You can fix a typo or a small bug directly. For a larger change, [check the open issues](https://github.com/Bochlab/guildhall/issues) and discuss the problem before you build it. Please follow the [code of conduct](.github/CODE_OF_CONDUCT.md) and [report security problems privately](SECURITY.md).

By submitting a contribution you agree to license it under [Apache-2.0](LICENSE), as described in section 5.

## Local development

To try the application, follow the [Docker quick start](README.md#try-it). You can preview the **File permissions** Course without a Ludus server. For development, the tests supply a fake Ludus. You do not need an API key.

To build from source, use the Go version in [go.mod](go.mod) and Node.js 26 with npm. Run these commands from the repository root. Go embeds the built UI, so build it first.

```sh
npm --prefix web ci
npm --prefix web run build
go build ./cmd/guildhall
./guildhall version
```

A local build prints `dev`. Include the output of `git rev-parse --short HEAD` in bug reports so others can reproduce the same build. For UI work, run `npm --prefix web run dev` alongside a local Guildhall server. Vite forwards `/api` requests to port 8080.

## Tests

Pick the checks that cover your change. Follow the [browser test scope](docs/dev/testing.md#browser-test-scope) when adding coverage. The examples below run from the repository root in Bash. The browser test script installs Chromium.

| Change | Example check |
| --- | --- |
| Go server with SQLite | `scripts/test.sh go ./internal/server -run '^TestALearnerReadsNoDeployLog$' -v` |
| Same test on disposable PostgreSQL | `scripts/test.sh go-postgres ./internal/server -run '^TestALearnerReadsNoDeployLog$' -v` |
| UI helpers | `scripts/test.sh web look.test` |
| Browser behavior | `scripts/test.sh e2e recovery.e2e.ts -g "Mark as read"` |
| README, guides, API reference or public site | `scripts/test.sh site`, `scripts/test.sh web` and `scripts/test.sh guides` |
| Container and Compose setup | `scripts/test.sh stack` |
| Installer, updater, release files or their licenses | `scripts/test.sh package` |

Replace the example filters with a test that exercises your change. Check the test name and count in the output. `scripts/test.sh go` fails when a filter matches no test at all.

The SQLite and web unit tests work without Docker. Start Docker for the PostgreSQL, browser, stack and conformance checks. Each browser test file gets its own server and database. Use `--workers=1` to run files one at a time.

### Before you push

Run the checks from the table that cover your change, and say in the pull request what you ran. That is enough for a contribution: GitHub runs every suite your change needs, on a clean machine, once a maintainer has approved the run.

Maintainers and their agents commit first and then run everything that GitHub will run, so that a pull request is green the first time:

```sh
scripts/test.sh ci
```

You are welcome to do the same. It needs the tools of all the suites: Docker with Buildx and Compose, Helm, ShellCheck, `sshd`, `xmllint` and [Podman](https://podman.io), which runs its guests without root. It goes on after a failure, so that you see them all at once, and it does not run a suite again that passed on the same files. A change of text alone takes the short way: the site's checks, the UI's tests and the tests that read the guides.

`git config core.hooksPath scripts/hooks` adds a reminder to `git push`. See the [testing notes](docs/dev/testing.md) for platform dependencies, CI and troubleshooting.

## Where to work

| Area | Files and guides |
| --- | --- |
| Server and API | `cmd/guildhall/`, `internal/`, [architecture](docs/dev/architecture.md) |
| React UI | `web/`, [design](docs/dev/design/README.md), every part on one page with `npm --prefix web run gallery`, [glossary](docs/dev/glossary.md) |
| Starter content | [Authoring instructions](starter/AGENTS.md) and skills in `starter/.agents/`. `starter.go` embeds the Courses, blueprints and roles. |
| Optional Active Directory library | `courses/`, `blueprints/`, `ansible/` and `source.yml`. The repository is a [Ludus Source](courses/README.md#prepare-the-designs), which needs these at the root. |
| Test runner and packaging | `scripts/` and [CI workflows](.github/workflows) |
| Installation | `charts/`, `deploy/`, `compose.yaml`, `Dockerfile` |
| Conformance suites and sample packages | `test/` |
| Public site | `site/` builds pages from the README and `docs/` into `dist/site/` |

Run `go generate ./...` after changing `internal/api`, the database schema or `internal/db/queries.sql`. Review and commit the generated changes alongside their inputs. `scripts/test.sh lint` fails when one is not current.

### Local files

Compose mounts `certs/` read-only. Its only tracked file is an empty placeholder so Docker can mount the directory on a fresh checkout. Keep certificates, private keys and `.env` local. If you set `GUILDHALL_DATA_DIR`, choose a directory outside the checkout. The Go code for loading certificates lives in `internal/certs/`.

The public site's search index is generated at `dist/site/search.json`. Edit the guides or `site/build.mjs` to change it. Keep build output and personal agent settings out of commits. Of `.agents/` and `.claude/` only the skills named `guildhall-` are tracked.

## Project constraints

- Keep Guildhall in one container. Explain any new dependency in the [architecture guide](docs/dev/architecture.md). Each release reports its memory at rest and the size of its image.
- When somebody would read it elsewhere or automate it, add it to the API and MCP too. Most routes only serve a page and stay private. See [Programs come first](docs/dev/architecture.md#programs-come-first).
- Load heavy browser features only where needed. Paginate long lists. Avoid a database query per row or holding a transaction across a network call.
- Preserve permissions, grading rules and the tests that prove them. Test changes through the public interface, including the case where someone lacks access.
- Use the shared UI components and meet WCAG AA. Check changed pages at 390 and 1440 pixels wide, and at 2560 when the layout is new.
- Guildhall manages Ranges through the [Ludus API](docs/dev/ludus.md). Review third-party roles, templates and sources before use and pin their versions. They can run with access to host credentials.
- Docker tests must clean up their resources. Run new suites through `scripts/test.sh run`, label their objects `guildhall.test=$GUILDHALL_TEST_RUN` and avoid persistent volumes.

## Pull requests

1. Fork the repository and create a branch from `main`. Keep each pull request focused on one change.
2. Include tests for the behavior you changed. Update the relevant guide in the same commit. Use [Conventional Commits](https://www.conventionalcommits.org), for example `fix(learn): restore focus after closing a lesson`.
3. Review the diff, logs and screenshots for credentials and personal data. Use fictional examples. Explain who benefits, how to verify the change and any effect on permissions, grading or stored data.
4. Open the pull request against `main`. A maintainer reads the change and approves workflow runs from outside contributors. When `main` has moved on, press **Update branch** on the pull request. The required `test` check collects the results of all CI jobs.
