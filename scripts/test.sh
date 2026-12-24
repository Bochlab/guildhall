#!/usr/bin/env bash
# Runs the test suites and leaves nothing behind on this machine. Usage: scripts/test.sh <command> [arguments]
#   web [vitest arguments]       UI tests
#   go [go test arguments]       Go tests on SQLite; every package unless you name some, or with --shard=2/3 as the only
#                                argument, the second of three parts of them all
#   go-postgres [arguments]      same, on Postgres in memory; --shard runs only the server, which uses it
#   e2e [playwright arguments]   browser flows; use GUILDHALL_E2E_SHARD=2/4 for the CI split
#   stack                        build and check this checkout in an isolated Compose project with fake Ludus
#   package                      make the files of a release and its image for both processors, and check them; install, update and
#                                restore them in guests with systemd (Podman, without root, which keeps the image of Debian)
#   adl-all                      the ADL suites, cmi5, LRS and a launch by an independent LMS, on SQLite
#   adl-postgres                 the same on a Postgres in memory
#   full                         all six
#   run <command>                any other Docker-based suite, from the repository root
#   adl cmi5|lrs                 print the path of an ADL suite, downloaded once at its pinned commit; copy it to build in it
#   clean                        remove what ended runs left (every run starts with this)
#   trim                         cut Docker's build cache to 10 GB
# Each run has a folder in $BASE, locked while the run lives, and one of the same name in $TMP as its TMPDIR. A suite
# labels each container, network and image it makes guildhall.test=$GUILDHALL_TEST_RUN, and makes no volume.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
BASE=/var/tmp/guildhall-test-$(id -u) # it outlives a reboot, as a container can
TMP=/tmp
cmd=${1:-} RUN='' before=''

# owned <run>: the processes of a run, by their environment.
owned() { grep -lszx "GUILDHALL_TEST_RUN=$1" /proc/[0-9]*/environ | cut -d/ -f3; }

if [ "$(uname)" = Darwin ]; then
  TMP=$(getconf DARWIN_USER_TEMP_DIR) TMP=${TMP%/} # Docker's VM shares this one, and not /tmp
  # ps does not show the environment of Apple's own programs, bash among them: those hold the run's folder open (suite).
  owned() {
    ps -axEww -o pid=,command= | awk -v run="$1" '{ for (i = 2; i <= NF; i++) if ($i == "GUILDHALL_TEST_RUN=" run) { print $1; next } }'
    lsof -t "$TMP/$1" 2>/dev/null
  }
  flock() { lockf -s -t 0 "$2"; } # flock -n <descriptor>
fi

# remove <run>: kill what still runs of it, then delete its Docker objects and files.
remove() {
  local pids ids filter="label=guildhall.test=$1"
  for _ in {1..50}; do
    pids=$(owned "$1") || true
    [ -n "$pids" ] || break
    kill -KILL $pids 2>/dev/null || true
    sleep 0.1
  done
  if [ "$cmd" = go ]; then # it starts no container, and Docker need not be there
    rm -rf "$TMP/${1:?}" && rmdir "$BASE/$1"
    return
  fi
  for _ in {1..50}; do
    ids=$(docker ps -aq --filter "$filter") || return 1
    [ -n "$ids" ] || break
    docker rm -fv $ids >/dev/null 2>&1 || sleep 0.2 # one that is already being removed
  done
  ids=$(docker network ls -q --filter "$filter") || return 1
  [ -z "$ids" ] || docker network rm $ids >/dev/null || return 1
  # -a: an image that lost its tag to another run is listed only so.
  ids=$(docker image ls -aq --filter "$filter" | sort -u) || return 1
  [ -z "$ids" ] || docker image rm -f $ids >/dev/null || return 1
  [ -z "$(docker ps -aq --filter "$filter")" ] && rm -rf "$TMP/${1:?}" /dev/shm/"$1"-* && rmdir "$BASE/$1"
}

# sweep removes the runs whose lock is free: the kernel frees it however a run ends.
sweep() {
  local d
  find "$BASE" -maxdepth 1 -name 'new.*' -mmin +5 -exec rmdir {} + 2>/dev/null || true
  for d in "$BASE"/guildhall-*; do
    [ -d "$d" ] || continue
    (
      flock -n 8 || exit 0
      echo "removing what ${d##*/} left" >&2
      remove "${d##*/}" || echo "could not remove all of ${d##*/}" >&2
    ) 8<"$d" || true
  done
}

begin() {
  (umask 077; mkdir -p "$BASE")
  [ -O "$BASE" ] || { echo "$BASE belongs to someone else" >&2; exit 1; }
  [ "$cmd" = go ] || sweep
  local d
  d=$(mktemp -d "$BASE/new.XXXXXX")
  exec 9<"$d"
  flock -n 9
  RUN=guildhall-${d##*.}
  trap finish EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM HUP
  mv "$d" "$BASE/$RUN" # locked before a sweep can see it
  mkdir -m 700 "$TMP/$RUN"
}

# snapshot lists what is there, without what other live runs of ours hold: each of them answers for its own.
snapshot() {
  { docker volume ls --format '{{.Label "guildhall.test"}}/volume {{.Name}}' &&
    docker ps -a --format '{{.Label "guildhall.test"}}/container {{.Names}} {{.Image}}' &&
    docker network ls --format '{{.Label "guildhall.test"}}/network {{.Name}}'; } | sed -n "s|^\($RUN\)\{0,1\}/||p" | sort
}

counts() {
  local kind
  for kind in volume container network; do printf '%s: %s  ' "${kind}s" "$(grep -c "^$kind " <<<"$1" || true)"; done
}

finish() {
  local rc=$? after
  trap - EXIT
  trap '' INT TERM HUP
  disown -a # no "Killed" message for a suite that was interrupted
  remove "$RUN" || { echo "could not remove all of $RUN" >&2; rc=1; }
  if [ -n "$before" ]; then
    after=$(snapshot) || exit 1
    # Another project's container may be here for a moment. Nothing of ours goes by itself: remove has ended.
    for _ in {1..12}; do
      [ "$(counts "$before")" != "$(counts "$after")" ] || break
      sleep 10
      after=$(snapshot) || exit 1
    done
    echo "before  $(counts "$before")"
    echo "after   $(counts "$after")"
    diff <(echo "$before") <(echo "$after") | sed -n 's/^</  went:/p; s/^>/  appeared:/p' || true
    if [ "$(counts "$before")" != "$(counts "$after")" ]; then
      echo "FAILED: the counts differ. If the objects above are another project's, run this again."
      [ "$rc" != 0 ] || rc=1
    fi
    docker system df
  fi
  exit "$rc"
}

# suite runs a command as one run. In the background, so that a signal is handled at once; without the lock, so that
# it is free as soon as this script is gone.
suite() {
  begin
  if [ "$cmd" != go ]; then
    before=$(snapshot)
    echo "$RUN  $(counts "$before")"
  fi
  GUILDHALL_TEST_RUN=$RUN TMPDIR=$TMP/$RUN "$@" 9<&- 7<"$TMP/$RUN" & # 7: for owned
  wait $!
}

# on_postgres runs a command, within a suite, with a Postgres in memory for its tests. A throwaway server: it skips the
# disk flushes, which make each DROP DATABASE's checkpoint slow. The image sets itself up on its socket alone first, so an
# answer over TCP is the server that stays.
on_postgres() {
  local id at
  id=$(docker run -d --rm --label "guildhall.test=$GUILDHALL_TEST_RUN" --tmpfs /var/lib/postgresql -e POSTGRES_PASSWORD=test \
    -p 127.0.0.1::5432 postgres:18 -c fsync=off -c synchronous_commit=off -c full_page_writes=off -c max_connections=500) || return
  for _ in {1..300}; do ! docker exec "$id" pg_isready -q -h 127.0.0.1 2>/dev/null || break; sleep 0.1; done
  at=$(docker port "$id" 5432/tcp)
  for _ in {1..300}; do ! (: <"/dev/tcp/${at/://}") 2>/dev/null || break; sleep 0.1; done # Docker in a VM opens the port late
  GUILDHALL_TEST_DATABASE_URL="postgres://postgres:test@$at/postgres" "$@"
}

# go_tests runs go test within a suite, on every package unless the arguments name some. For --shard=2/3 it deals out the
# server tests on both engines. Only internal/server reads GUILDHALL_TEST_DATABASE_URL. Run the other packages
# once in the first SQLite part, and still run the server tests if another package failed.
go_tests() {
  local part of names packages rc=0
  set -o pipefail
  case ${1:--} in
  --shard=*)
    [[ $1 =~ ^--shard=([1-9][0-9]*)/([1-9][0-9]*)$ && $# = 1 ]] || { echo "--shard=<part>/<parts>, and nothing else" >&2; return 2; }
    part=${BASH_REMATCH[1]} of=${BASH_REMATCH[2]}
    [ "$part" -le "$of" ] || { echo "no part $part of $of" >&2; return 2; }
    names=$(go test -list . ./internal/server | awk -v i="$part" -v n="$of" '/^(Test|Fuzz|Example)/ && ++k % n == i % n' | paste -sd '|' -) || return
    [ -n "$names" ] || { echo "no tests in part $part of $of" >&2; return 1; }
    if [ "$part" = 1 ] && [ -z "${GUILDHALL_TEST_DATABASE_URL:-}" ]; then
      packages=$(go list ./... | grep -v '/internal/server$') || return
      # shellcheck disable=SC2086 # one argument per package
      go test -count=1 -timeout 20m $packages || rc=$?
    fi
    go test -count=1 -timeout 20m -parallel 4 -run "^($names)\$" ./internal/server || return
    return "$rc"
    ;;
  -*) set -- ./... "$@" ;; # flags alone mean every package
  esac
  go test -count=1 -timeout 20m "$@"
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
export -f on_postgres go_tests adl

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

shift || true
case $cmd in
web)
  web_deps
  npm --prefix web test -- "$@" # no Docker, so nothing to count
  ;;
go)
  suite bash -c 'go_tests "$@"' go "$@"
  ;;
go-postgres)
  suite bash -c 'on_postgres go_tests "$@"' go-postgres "$@"
  ;;
e2e)
  web_deps
  npm --prefix web exec -- playwright install chromium
  suite npm --prefix web run e2e -- "$@"
  ;;
stack)
  [ "$#" -eq 0 ] || { echo "stack takes no arguments" >&2; exit 2; }
  # Never inherit a live connection or select a caller's database or Compose project.
  unset "${!LUDUS_@}" "${!GUILDHALL_@}" "${!OIDC_@}" "${!COMPOSE_@}" DATABASE_URL POSTGRES_PASSWORD
  GUILDHALL_STACK=1 suite go test -count=1 -timeout 20m -v -run '^TestTheStackComesUp$' ./internal/live
  ;;
package)
  [ "$#" -eq 0 ] || { echo "package takes no arguments" >&2; exit 2; }
  GUILDHALL_RELEASE=1 suite go test -count=1 -timeout 25m -v -run '^(TestTheReleaseFilesAreWhole|TestTheImageHoldsTheProgramOfTheArchives|TestAnUpdateKeepsWhatIsThere)$' ./deploy
  ;;
full)
  rc=0
  for s in web go go-postgres e2e adl-all adl-postgres; do
    set -- "$s"
    if [ "$s" = go-postgres ]; then set -- "$s" ./internal/server; fi
    scripts/test.sh "$@" || rc=$?
    [ "$rc" -lt 128 ] || break # interrupted
  done
  exit "$rc"
  ;;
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
