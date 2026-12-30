#!/usr/bin/env bash
# Runs the test suites and leaves nothing behind on this machine. Usage: scripts/test.sh <command> [arguments]
#   web [vitest arguments]       UI tests, and without arguments the types of the browser tests
#   go [go test arguments]       Go tests on SQLite; every package unless you name some, or with --shard=2/3 as the only
#                                argument, the second of three parts of them all
#   go-postgres [arguments]      same, on Postgres in memory; --shard runs only the server, which uses it
#   e2e [playwright arguments]   browser flows; use GUILDHALL_E2E_SHARD=2/4 for the CI split
#   stack                        build and check this checkout in an isolated Compose project with fake Ludus
#   package                      make the files of a release and its image for both processors, and check them; install, update and
#                                restore them in guests with systemd (Podman, without root, which keeps the image of Debian)
#   adl-all                      the ADL suites, cmi5, LRS and a launch by an independent LMS, on SQLite
#   adl-postgres                 the same on a Postgres in memory
#   site                         the README, the guides and the public site: links, pictures, versions, axe
#   guides                       the Go tests that read the guides
#   lint                         ShellCheck, the Helm chart, the Compose file, and whether the generated files are current
#   holes                        known holes in Go, its modules as far as we call them, and the packages of the UI
#   races [go test arguments]    the Go tests with Go's race detector, on SQLite. Each week, as it takes three times as long
#   fuzz [time]                  every fuzz test with new made-up input, for a minute each unless you say. Each week too
#   ci                           all that a pull request runs on GitHub, before the first push. It takes what is committed,
#                                keeps the logs in .git, and runs no suite again that passed on the same files
#   needed [commit]              the suites a pull request runs: for what changed since a commit, or all
#   guards <commit>              what changed since a commit in the checks themselves, for whoever reviews it
#   run <command>                any other Docker-based suite, from the repository root
#   adl cmi5|lrs                 print the path of an ADL suite, downloaded once at its pinned commit; copy it to build in it
#   clean                        remove what ended runs left (every run starts with this)
#   trim                         cut Docker's build cache to 10 GB
# Each run holds a lock on its private folder in $BASE and puts temporary files inside it. A suite
# labels each container, network and image it makes guildhall.test=$GUILDHALL_TEST_RUN, and makes no volume.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
TMP=/var/tmp # normally disk-backed and survives a reboot
cmd=${1:-} RUN='' docker=yes before=''
case $cmd in go | races | fuzz | web | site | lint | holes) docker='' ;; esac # they start no container, and Docker need not be there

# owned <run>: the processes of a run, by their environment.
owned() { grep -lszx "GUILDHALL_TEST_RUN=$1" /proc/[0-9]*/environ | cut -d/ -f3; }

if [ "$(uname)" = Darwin ]; then
  TMP=$(getconf DARWIN_USER_TEMP_DIR) TMP=${TMP%/} # Docker's VM shares this one, and not /tmp
  # ps does not show the environment of Apple's own programs, bash among them: those hold the run's folder open (suite).
  owned() {
    ps -axEww -o pid=,command= | awk -v run="$1" '{ for (i = 2; i <= NF; i++) if ($i == "GUILDHALL_TEST_RUN=" run) { print $1; next } }'
    lsof -t "$BASE/$1/tmp" 2>/dev/null
  }
  flock() { lockf -s -t 0 "$2"; } # flock -n <descriptor>
fi

TMP=${GUILDHALL_TEST_TMPDIR:-${TMPDIR:-$TMP}}
TMP=$(cd -- "$TMP" && pwd -P)
BASE=$TMP/guildhall-test-$(id -u)
case $cmd in
  go|races|fuzz|web|site|lint|holes|go-postgres|e2e|stack|package|run|adl-all|adl-postgres|clean)
    (umask 077; mkdir -p "$BASE")
    [ -O "$BASE" ] && [ ! -L "$BASE" ] || { echo "unsafe test root $BASE" >&2; exit 1; }
    chmod 700 "$BASE"
    ;;
esac

# remove <run>: kill what still runs of it, then delete its Docker objects and files.
remove() {
  local pids ids filter="label=guildhall.test=$1"
  for _ in {1..50}; do
    pids=$(owned "$1") || true
    [ -n "$pids" ] || break
    kill -KILL $pids 2>/dev/null || true
    sleep 0.1
  done
  [ -z "$pids" ] || return 1
  if [ -z "$docker" ]; then
    rm -rf "$BASE/${1:?}/tmp" && rmdir "$BASE/$1"
    return
  fi
  for _ in {1..50}; do
    ids=$(docker ps -aq --filter "$filter") || return 1
    [ -n "$ids" ] || break
    docker rm -fv $ids >/dev/null 2>&1 || sleep 0.2 # one that is already being removed
  done
  ids=$(docker network ls -q --filter "$filter") || return 1
  [ -z "$ids" ] || docker network rm $ids >/dev/null || return 1
  ids=$(docker volume ls -q --filter "$filter") || return 1
  [ -z "$ids" ] || docker volume rm $ids >/dev/null || return 1
  # -a: an image that lost its tag to another run is listed only so.
  ids=$(docker image ls -aq --filter "$filter" | sort -u) || return 1
  [ -z "$ids" ] || docker image rm -f $ids >/dev/null || return 1
  local kind flags
  for kind in container volume network image; do
    flags=-q
    case $kind in image|container) flags=-aq ;; esac
    ids=$(docker "$kind" ls "$flags" --filter "$filter") || return 1
    [ -z "$ids" ] || { echo "$1 left $kind $ids" >&2; return 1; }
  done
  rm -rf "/dev/shm/${1:?}-volumes" && rm -rf "$BASE/$1/tmp" && rmdir "$BASE/$1"
}

# sweep removes the runs whose lock is free: the kernel frees it however a run ends.
sweep() {
  local d rc=0
  find "$BASE" -maxdepth 1 -name 'new.*' -mmin +5 -exec rmdir {} + 2>/dev/null || true
  for d in "$BASE"/guildhall-*; do
    [[ -d "$d" && ! -L "$d" && -O "$d" && ${d##*/} =~ ^guildhall-[a-zA-Z0-9]{6}$ ]] || continue
    (
      flock -n 8 || exit 0
      echo "removing what ${d##*/} left" >&2
      remove "${d##*/}" || { echo "could not remove all of ${d##*/}" >&2; exit 1; }
    ) 8<"$d" || { [ ! -d "$d" ] || rc=1; }
  done
  return "$rc"
}

# Hosted runners are exclusive. Also catch a missing label there, without
# claiming or removing anything unlabelled on shared hosts.
unlabelled() {
  { docker volume ls --format '{{.Label "guildhall.test"}}/volume {{.Name}}' &&
    docker ps -a --format '{{.Label "guildhall.test"}}/container {{.ID}}' &&
    docker network ls --format '{{.Label "guildhall.test"}}/network {{.ID}}'; } | sed -n 's|^/||p' | sort
}

begin() {
  [ -z "$docker" ] || sweep || echo "stale run cleanup incomplete" >&2
  if [ -n "$docker" ] && [ "${RUNNER_ENVIRONMENT:-}" = github-hosted ]; then
    before=$(unlabelled)
  fi
  local d
  d=$(mktemp -d "$BASE/new.XXXXXX")
  exec 9<"$d"
  flock -n 9
  RUN=guildhall-${d##*.}
  [ ! -e "$BASE/$RUN" ] || { rmdir "$d"; exit 1; }
  mv "$d" "$BASE/$RUN" # locked before a sweep can see it
  trap finish EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM HUP
  export TMPDIR=$BASE/$RUN/tmp GOTMPDIR=$BASE/$RUN/tmp
  export TMP=$TMPDIR TEMP=$TMPDIR
  mkdir -m 700 "$TMPDIR"
}

finish() {
  local rc=$?
  trap - EXIT
  trap '' INT TERM HUP
  disown -a # no "Killed" message for a suite that was interrupted
  remove "$RUN" || { echo "could not remove all of $RUN" >&2; rc=1; }
  if [ -n "$docker" ] && [ "${RUNNER_ENVIRONMENT:-}" = github-hosted ]; then
    local after
    after=$(unlabelled)
    if ! diff <(echo "$before") <(echo "$after"); then
      echo "Unlabelled Docker resources changed on the hosted runner" >&2
      rc=1
    fi
  fi
  exit "$rc"
}

# suite runs a command as one run. In the background, so that a signal is handled at once; without the lock, so that
# it is free as soon as this script is gone.
suite() {
  [ -n "$RUN" ] || begin
  [ -z "$docker" ] || echo "$RUN"
  GUILDHALL_TEST_RUN=$RUN "$@" 9<&- 7<"$TMPDIR" & # 7: for owned
  wait $!
}

# on_postgres runs a command, within a suite, with a Postgres in memory for its tests. A throwaway server: it skips the
# disk flushes, which make each DROP DATABASE's checkpoint slow. The image sets itself up on its socket alone first, so an
# answer over TCP is the server that stays.
on_postgres() {
  local id at
  id=$(docker run -d --rm --label "guildhall.test=$GUILDHALL_TEST_RUN" --tmpfs /var/lib/postgresql -e POSTGRES_PASSWORD=test \
    -p 127.0.0.1::5432 postgres:18@sha256:6ffe8a1f493d046f17c6ba72238347d9b9c63bf90d1dd385ecee394942eaf8bc -c fsync=off -c synchronous_commit=off -c full_page_writes=off -c max_connections=500) || return
  for _ in {1..300}; do ! docker exec "$id" pg_isready -q -h 127.0.0.1 2>/dev/null || break; sleep 0.1; done
  at=$(docker port "$id" 5432/tcp)
  for _ in {1..300}; do ! (: <"/dev/tcp/${at/://}") 2>/dev/null || break; sleep 0.1; done # Docker in a VM opens the port late
  GUILDHALL_TEST_DATABASE_URL="postgres://postgres:test@$at/postgres" "$@"
}

# go_tests runs go test within a suite, on every package unless the arguments name some. For --shard=2/3 it deals out the
# server tests on both engines. Only internal/server reads GUILDHALL_TEST_DATABASE_URL. Run the other packages
# once in the first SQLite part, and still run the server tests if another package failed.
go_tests() {
  local part of names packages others="" rc=0
  set -o pipefail
  case ${1:--} in
  --shard=*)
    [[ $1 =~ ^--shard=([1-9][0-9]*)/([1-9][0-9]*)$ && $# = 1 ]] || { echo "--shard=<part>/<parts>, and nothing else" >&2; return 2; }
    part=${BASH_REMATCH[1]} of=${BASH_REMATCH[2]}
    [ "$part" -le "$of" ] || { echo "no part $part of $of" >&2; return 2; }
    names=$(go test -list . ./internal/server | awk -v i="$part" -v n="$of" '/^(Test|Fuzz|Example)/ && ++k % n == i % n' | paste -sd '|' -) || return
    [ -n "$names" ] || { echo "no tests in part $part of $of" >&2; return 1; }
    # Beside the server tests: internal/ranges alone waits half a minute for a grading that never ends.
    if [ "$part" = 1 ] && [ -z "${GUILDHALL_TEST_DATABASE_URL:-}" ]; then
      packages=$(go list ./... | grep -v '/internal/server$') || return
      # shellcheck disable=SC2086 # one argument per package
      go test -count=1 -timeout 20m $packages &
      others=$!
    fi
    go test -count=1 -timeout 20m -parallel 8 -run "^($names)\$" ./internal/server || rc=$?
    [ -z "$others" ] || wait "$others" || rc=$?
    return "$rc"
    ;;
  -*) set -- ./... "$@" ;; # flags alone mean every package
  esac
  go test -count=1 -timeout 20m "$@" | tee "$TMPDIR/go-test" || return
  # Go is content with a filter that matches nothing, and says ok.
  if grep -q '\[no tests to run\]$' "$TMPDIR/go-test" && ! grep '^ok ' "$TMPDIR/go-test" | grep -qv '\[no tests to run\]$'; then
    echo "FAILED: no test has this name, so nothing was tested." >&2
    return 1
  fi
}

# generated says whether the files that go generate writes are current. It leaves them so.
generated() {
  local files='internal/db/db.go internal/db/models.go internal/db/queries.sql.go web/src/api/types.ts' was
  # shellcheck disable=SC2086 # one argument per file
  was=$(cat $files | git hash-object --stdin)
  go generate ./... || return
  # shellcheck disable=SC2086
  [ "$was" = "$(cat $files | git hash-object --stdin)" ] || { echo "The generated files were not current. They are now: commit them." >&2; return 1; }
}

# fuzz runs every fuzz test within a suite, one after another, as Go takes one at a time. What makes one fail is kept in a
# testdata folder beside it: commit that with the fix, and every run of the Go tests tries it.
fuzz() {
  local found file name rc=0
  found=$(grep -rE --include='*_test.go' --exclude-dir=node_modules '^func Fuzz' . | sed -E 's/^([^:]+):func (Fuzz[A-Za-z0-9_]*).*/\1 \2/')
  [ -n "$found" ] || { echo "no fuzz tests" >&2; return 1; }
  while read -r file name; do
    go test -run '^$' -fuzz "^$name\$" -fuzztime "$1" "./${file%/*}" || rc=$?
  done <<<"$found"
  return "$rc"
}

# adl runs the ADL suites within a suite.
adl() {
  local s rc=0
  for s in cmi5 lrs launch; do
    "test/adl/$s.sh" || rc=$?
    [ "$rc" -lt 128 ] || break # interrupted
  done
  return "$rc"
}
export -f on_postgres go_tests adl fuzz

web_deps() { [ web/node_modules/.package-lock.json -nt web/package-lock.json ] || npm --prefix web ci; }

pinned() { # name, GitHub repository, commit
  local dir=${XDG_CACHE_HOME:-$HOME/.cache}/guildhall-test/$1-$3 tmp
  if [ ! -d "$dir" ]; then
    mkdir -p "${dir%/*}"
    tmp=$(mktemp -d "$dir.XXXXXX")
    git -C "$tmp" init -q
    git -C "$tmp" fetch -q --depth 1 "https://github.com/$2.git" "$3"
    git -C "$tmp" checkout -q --detach FETCH_HEAD
    perl -e 'exit !rename $ARGV[0], $ARGV[1]' "$tmp" "$dir" || rm -rf "$tmp" # another worktree was first
  fi
  echo "$dir"
}

# A published candidate has already passed application CI. Compare committed bytes, not just paths.
# No network, missing tag, an extra change or any uncertainty means running all the usual checks.
promotion() {
  local base=$1 candidate stable notes file expected remote sha
  local pins=(SECURITY.md charts/guildhall/Chart.yaml compose.yaml deploy/compose_test.go
    deploy/proxmox/json/guildhall.json deploy/proxmox/launch.sh docs/install-kubernetes.md docs/install-proxmox.md)
  candidate=$(git show "$base:charts/guildhall/Chart.yaml" 2>/dev/null | sed -n 's/^appVersion: v//p') || return 1
  [[ $candidate =~ ^[0-9]+\.[0-9]+\.[0-9]+-rc\.[0-9]+$ ]] || return 1
  stable=${candidate%-rc.*}
  notes=docs/releases/v$stable.md
  expected=$(printf '%s\n' "${pins[@]}" "$notes" | LC_ALL=C sort) || return 1
  [ "$2" = "$expected" ] || return 1
  # Only the notes can be added. No deletions, symlinks or mode changes.
  [ "$(git diff --no-renames --summary "$base" HEAD)" = " create mode 100644 $notes" ] || return 1
  [ "$(git cat-file -s "HEAD:$notes")" -gt 0 ] || return 1
  for file in "${pins[@]}"; do
    expected=$(git show "$base:$file" | sed "s/${candidate//./\\.}/$stable/g" | git hash-object --stdin) || return 1
    [ "$(git rev-parse "HEAD:$file")" = "$expected" ] || return 1
  done
  sha=$(git rev-parse "$base^{commit}") || return 1
  remote=$(git ls-remote --exit-code https://github.com/Bochlab/guildhall.git "refs/tags/v$candidate^{}") || return 1
  [ "${remote%%[[:space:]]*}" = "$sha" ] || return 1
  curl -fsSL --max-time 15 -o /dev/null "https://github.com/Bochlab/guildhall/releases/download/v$candidate/checksums.txt"
}

# needed prints the suites a pull request runs, for ci.yml and for ci: all of them without a commit, or for what changed since
# that one. Text needs the site's checks and the tests that read it: the UI's, whose editor is tried on every page here, and
# the Go tests of the guides. Pages of the UI and their browser tests leave out Postgres and the ADL suites, which run without
# the built UI; internal/catalog reads files of the Forge's editor, so the Go tests on SQLite stay. The holes are for a change
# of what we depend on or of how they are looked for, and for a new version, before its tag. A new hole is in the public list,
# not in a change, so the weekly run finds it.
needed() {
  local changed
  if [ "$#" = 0 ]; then
    changed=all
  else
    changed=$(git diff --name-only --no-renames "$1" HEAD | LC_ALL=C sort) || return
    if grep -qxF 'charts/guildhall/Chart.yaml' <<<"$changed" && promotion "$1" "$changed"; then
      printf '%s\n' lint stack package guides web site holes
      return
    fi
  fi
  if grep -qvE '^(docs|site)/|^[^/]*\.md$|^\.github/([^/]*\.md|ISSUE_TEMPLATE/.*)$' <<<"$changed"; then
    printf '%s\n' lint go e2e stack package
    if grep -qvE '^(docs|site|web/src|web/e2e)/|^[^/]*\.md$|^\.github/([^/]*\.md|ISSUE_TEMPLATE/.*)$' <<<"$changed"; then
      printf '%s\n' go-postgres adl-all adl-postgres
    fi
  else
    echo guides
  fi
  printf '%s\n' web site
  ! grep -qE '^(all|go\.mod|go\.sum|web/package(-lock)?\.json|scripts/(test|build-inputs|scan-bases)\.sh|Dockerfile|test/adl/.*|deploy/build-inputs\.txt|charts/guildhall/Chart\.yaml|\.github/workflows/holes\.yml)$' <<<"$changed" || echo holes
}

# guards lists, in Markdown, what a change does to the checks that judge it: the files that decide what runs, tests that are gone,
# and tests that are now skipped or run alone. A test that moved or was renamed is listed too. Names come from the change, so
# they stay in a code block.
guards() {
  local files tests skips
  files=$(git diff --name-status --no-renames "$1" HEAD -- .github/workflows .github/actions scripts deploy/ci_test.go web/playwright.config.ts web/vite.config.ts test/adl) || return
  tests=$(git diff --no-renames -U0 "$1" HEAD -- '*_test.go' '*.test.ts' '*.test.tsx' '*.e2e.ts' |
    awk '/^--- a\//{file=substr($0,7)} /^-func (Test|Fuzz)|^-[ \t]*(test|it)\(/{print file ": " substr($0,2)}') || return
  skips=$(git diff --no-renames -U0 "$1" HEAD -- '*_test.go' '*.test.ts' '*.test.tsx' '*.e2e.ts' |
    awk '/^\+\+\+ b\//{file=substr($0,7)} /^\+.*([tb]\.Skip(f|Now)?\(|(test|it|describe)\.(skip|fixme|only|todo)\()/{print file ": " substr($0,2)}') || return
  echo "### What this changes in the checks themselves"
  [ -n "$files$tests$skips" ] || { echo; echo "Nothing."; return; }
  section "Files that decide what runs" "$files"
  section "Tests taken out, moved or renamed" "$tests"
  section "Tests now skipped or run alone" "$skips"
}
section() {
  [ -n "$2" ] || return 0
  printf '\n**%s**\n\n```text\n%s\n```\n' "$1" "$(head -n 100 <<<"$2" | cut -c1-200 | tr -d '`')"
}

# ci runs what GitHub will run, so that a pull request is green the first time.
ci() {
  # The pass record covers every shard, both databases and fake services only.
  unset GUILDHALL_TEST_PREVIOUS GUILDHALL_E2E_SHARD GUILDHALL_TEST_DATABASE_URL GUILDHALL_LIVE GUILDHALL_LIVE_CHECK GUILDHALL_LIVE_CONTRACT
  unset GUILDHALL_RELEASE GUILDHALL_STACK GUILDHALL_LOAD GUILDHALL_E2E_LISTEN GUILDHALL_ADL_LMS GUILDHALL_ADL_LRS
  local main suites tree log s start failed='' interrupted=''
  [ -z "$(git status --porcelain)" ] || { echo "Commit or remove this first: GitHub sees commits only." >&2; git status --short >&2; return 1; }
  git fetch -q https://github.com/Bochlab/guildhall.git main
  main=$(git rev-parse FETCH_HEAD)
  git merge-base --is-ancestor "$main" HEAD || { echo "main has moved on. Merge it first, as GitHub asks for: git merge $main" >&2; return 1; }
  export CI=1 # as there, a missing tool fails instead of skipping its tests
  tree=$(git rev-parse 'HEAD^{tree}')
  log=$(git rev-parse --path-format=absolute --git-common-dir)/guildhall-ci
  mkdir -p "$log/$tree"
  find "$log" -mindepth 1 -maxdepth 1 -mtime +14 -exec rm -rf {} +
  log=$log/$tree
  suites=$(needed "$main") || return
  for s in $suites; do
    if [ -e "$log/$s.passed" ]; then echo "$s: passed on these files before"; continue; fi
    start=$SECONDS
    set -- "$s"
    [ "$s" != go-postgres ] || set -- "$s" ./internal/server # the only package that uses it
    if scripts/test.sh "$@" >"$log/$s.log" 2>&1; then
      if [ "$(git rev-parse 'HEAD^{tree}')" != "$tree" ] || [ -n "$(git status --porcelain)" ]; then
        echo "$s: the files changed while it ran, so this says nothing" >&2
        return 1
      fi
      echo "$s: passed in $((SECONDS - start)) s"
      [ "$s" = holes ] || mv "$log/$s.log" "$log/$s.passed" # the list of holes changes without us
    else
      [ "$?" -lt 128 ] || interrupted=1
      echo "$s: FAILED after $((SECONDS - start)) s, see $log/$s.log"
      failed+=" $s"
      [ -z "$interrupted" ] || break
    fi
  done
  [ -z "$failed" ] || { echo "Failed:$failed" >&2; return 1; }
  touch "$log/all.passed"
  echo "All passed on $(git rev-parse --short HEAD). Push it."
}

shift || true
case $cmd in web|site|lint|holes|e2e) begin ;; esac
case $cmd in
guides)
  scripts/test.sh go ./deploy
  scripts/test.sh go ./internal/server -run '^TestDocumentedMCPRequests$'
  ;;
web)
  web_deps
  [ "$#" -gt 0 ] || (cd web && npx tsc --noEmit -p e2e) # Playwright runs them without looking at the types
  npm --prefix web test -- "$@" # no Docker, so nothing to count
  ;;
go)
  suite bash -c 'go_tests "$@"' go "$@"
  ;;
races)
  [ "$#" -gt 0 ] || set -- ./...
  # SQLite is C made into Go, with pointers that the detector takes for faults.
  suite bash -c 'go_tests "$@"' go "$@" -race -gcflags=modernc.org/sqlite/lib=-race=false -parallel 8 -timeout 40m
  ;;
fuzz) suite bash -c 'fuzz "$1"' fuzz "${1:-1m}" ;;
go-postgres)
  suite bash -c 'on_postgres go_tests "$@"' go-postgres "$@"
  ;;
e2e)
  web_deps
  npm --prefix web exec -- playwright install chromium --only-shell
  suite npm --prefix web run e2e -- "$@"
  ;;
stack)
  [ "$#" -eq 0 ] || { echo "stack takes no arguments" >&2; exit 2; }
  # Never inherit a live connection or select a caller's database or Compose project.
  unset "${!LUDUS_@}" "${!GUILDHALL_@}" "${!OIDC_@}" "${!COMPOSE_@}" DATABASE_URL POSTGRES_PASSWORD
  GUILDHALL_STACK=1 suite bash -c 'go_tests "$@"' go ./internal/live -v -run '^TestTheStackComesUp$'
  ;;
package)
  [ "$#" -eq 0 ] || { echo "package takes no arguments" >&2; exit 2; }
  GUILDHALL_RELEASE=1 suite bash -c 'go_tests "$@"' go ./deploy -timeout 25m -v -run '^(TestTheReleaseFilesAreWhole|TestTheImageHoldsTheProgramOfTheArchives|TestAnUpdateKeepsWhatIsThere)$'
  ;;
site)
  web_deps
  npm --prefix web exec -- playwright install chromium --only-shell
  npm --prefix web run site
  ;;
lint)
  shellcheck -S warning deploy/*.sh deploy/proxmox/*.sh scripts/*.sh scripts/hooks/*
  # They load the wizard from the network.
  shellcheck -S warning -e SC1090 deploy/proxmox/*/*.sh
  scripts/test-chart.sh
  COMPOSE_PROFILES=postgres POSTGRES_PASSWORD=x docker compose config -q
  generated
  ;;
holes)
  scripts/build-inputs.sh | diff -u deploy/build-inputs.txt -
  go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
  (cd web && npm audit --audit-level=high)
  ;;
needed) needed "$@" ;;
guards) guards "${1:?name the commit to compare with}" ;;
ci) ci ;;
run) suite "$@" ;;
adl-all) suite bash -c adl ;;
adl-postgres) suite bash -c 'on_postgres adl' ;;
adl)
  case ${1:-} in
  cmi5) pinned cmi5 adlnet/CATAPULT 806c0baaa0fa99c9cb4f398ad7eb21fc5461c6e4 ;; # the LMS test suite is its lts/, the LMS its player/
  lrs) pinned lrs adlnet/lrs-conformance-test-suite 5bc232d349c60faded8240da698f195106091638 ;;
  *) echo "adl cmi5|lrs" >&2; exit 2 ;;
  esac
  ;;
clean) sweep ;;
trim)
  docker builder prune -f --reserved-space 10gb | tail -1
  docker system df
  ;;
*)
  sed -n '2,/^set /{/^#/s/^# \{0,1\}//p;}' scripts/test.sh >&2
  exit 2
  ;;
esac
