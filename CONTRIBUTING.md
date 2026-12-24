# Contributing to Guildhall

Bug reports, fixes, ideas and better docs are welcome. For a question or a larger change, open an issue first, so nobody builds something that does not fit. Report a security problem [in private](SECURITY.md), never in an issue.

By sending a change you agree to license it under [Apache-2.0](LICENSE), as section 5 of that licence says.

## Where to start

- [Architecture](docs/dev/architecture.md): the parts, and a page for each area with the decisions that hold there.
- [What Ludus does](docs/dev/ludus.md) and [traps in the tests](docs/dev/testing.md).
- [Glossary](docs/dev/glossary.md): the words of the code and of the pages.
- [Look and feel](docs/dev/design/README.md): build a page to it.

| Folder | What is in it |
| --- | --- |
| `cmd/guildhall`, `internal/` | the Go program |
| `web/` | its UI, which the program embeds |
| `charts/`, `deploy/`, `compose.yaml` | the ways to install it |
| `starter/` | the first content for an install, a repository of its own to be; `starter.go` puts it in the program |
| `test/` | the conformance suites, and sample content the browser tests load |
| `docs/`, `docs/dev/` | guides for who runs or teaches with it, and for who works on it |
| `site/` | the public site, made from the README and the guides |

## Build and run

You need Go, Node 24, and Docker.

```sh
npm --prefix web ci && npm --prefix web run build && go build ./cmd/guildhall   # the program embeds web/dist
echo GUILDHALL_IMAGE=guildhall:dev >> .env                                      # or run it in a container: this once,
docker build -t guildhall:dev . && docker compose up                            # and this after each change
```

Run `go generate ./...` after changing `internal/db/queries.sql`, the schema or `internal/api`.

## Test

While you work, run what your change affects. CI runs every suite on the pull request. Go passes when `-run` matches no test, so see that yours ran.

```sh
scripts/test.sh go ./internal/server -run TestALearnerReadsNoDeployLog   # on SQLite, without Docker
scripts/test.sh go-postgres ./internal/server                            # the same on Postgres
scripts/test.sh web theme.test                                           # the UI's unit tests
scripts/test.sh e2e recovery.e2e.ts -g "Mark as read"                    # browser flows, against a fake Ludus
scripts/test.sh stack                                                    # packaged app with fake Ludus, no credentials
scripts/test.sh full                                                     # all six suites including ADL. Run stack separately
```

- Each file in `web/e2e` has a server and a database of its own and runs beside the others, so it makes the state it needs and counts on no other file. `--workers=N` changes how many run at once, and `--trace retain-on-failure` keeps a trace.
- Tests leave nothing behind. The script cleans up after itself and fails when the number of Docker volumes, containers or networks changed. A new Docker-based suite runs through `scripts/test.sh run`, labels all it makes `guildhall.test=$GUILDHALL_TEST_RUN`, and makes no volume.

## What a change should look like

- **Small and simple.** Find the real constraint and build the smallest thing that makes the right behavior unsurprising. Add an abstraction when something needs it now. Delete before you add.
- **One container.** No new service. A new dependency needs a reason in [Architecture](docs/dev/architecture.md).
- **Light.** The targets are under 64 MiB of memory at rest on SQLite and an image under 50 MB. Send the browser only what the page shows, page long lists, and push a change where you would poll.
- No request holds a database transaction across a network call, and no page makes one query per row.
- Every way in has a way out: assign and unassign, publish and retire, launch and destroy.
- **Safeguards and grading rules stay**, and so do the tests that prove them. Change one only on purpose, and say so in the pull request.
- Add a test when it protects a behavior, a safeguard or a grading rule. Prefer one test through the public interface to several of the internals.
- A page is built from the shared components, has one job, and meets WCAG AA. Look at it at 390, 1440 and 2560 pixels wide.
- When a decision changes, change its page in `docs/dev` in the same commit. A comment says why the code is so, not how it came about.

## Ludus

- Guildhall uses only Ludus's API, never Proxmox. Develop against the fake Ludus of the tests, or a Ludus server you can afford to lose.
- Roles, templates and sources from others run on the Ludus host with Proxmox credentials in reach. Review them first, and pin the version or the commit.
- Never commit keys, WireGuard configs or Range credentials, not in a test either.

## Commits and pull requests

- [Conventional Commits](https://www.conventionalcommits.org), such as `feat(catalog): import a Git source`.
- One pull request does one thing, and says what changed for whom and how you tested it. The check `test` has to pass.
