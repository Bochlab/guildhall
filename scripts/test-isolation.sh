#!/usr/bin/env bash
# Opt-in integration check for scripts/test.sh. Run on a Docker host.
set -euo pipefail
cd "$(dirname "$0")/.."
# A separate locked run owns the controls. Its siblings must leave them
# alone, and each lock stays available to clean after a hard interruption.
if [ "${1:-}" != controls ]; then
  export GUILDHALL_TEST_TMPDIR=${GUILDHALL_TEST_TMPDIR:-${TMPDIR:-/var/tmp}}
  exec scripts/test.sh run scripts/test-isolation.sh controls
fi
root=$TMPDIR
label=guildhall.test=${GUILDHALL_TEST_RUN:?}
export CONTROL_DIR=$root
probe() {
  scripts/test.sh run bash -ec '
    [[ "$TMPDIR" == "$GUILDHALL_TEST_TMPDIR"/* && "$GOTMPDIR" == "$TMPDIR" ]]
    test "$(stat -c %a "$TMPDIR")" = 700
    file=$(mktemp)
    [[ "$file" == "$TMPDIR"/* ]]
    docker volume create --label "guildhall.test=$GUILDHALL_TEST_RUN" >"$CONTROL_DIR/volume"
    echo "$TMPDIR" >"$CONTROL_DIR/path"
    case "$1" in
      fail) exit 42 ;;
      interrupt) kill -TERM "$PPID"; sleep 30 ;;
    esac
  ' probe "$1"
}
for mode in success fail interrupt; do
  rm -f "$root/path"
  rc=0
  probe "$mode" || rc=$?
  test -s "$root/path"
  test ! -e "$(cat "$root/path")"
  volumes=$(docker volume ls -q)
  if grep -Fxq "$(cat "$root/volume")" <<<"$volumes"; then echo "owned volume survived" >&2; exit 1; fi
  case "$mode:$rc" in success:0|fail:42|interrupt:143) ;; *) echo "$mode failed with $rc" >&2; exit 1 ;; esac
  echo "$mode cleanup passed"
done

# A stopped container pins a separate image, volume and network throughout.
image=$(printf 'FROM scratch\n' | docker build --label "$label" -q -)
network=$(docker network create --label "$label" "$GUILDHALL_TEST_RUN")
volume=$(docker volume create --label "$label")
container=$(docker create --label "$label" --network "$network" -v "$volume:/data" "$image" /unused)
scripts/test.sh stack & first=$!
scripts/test.sh stack & second=$!
rc=0
wait "$first" || rc=1
wait "$second" || rc=1
docker inspect "$container" "$network" "$image" >/dev/null
docker volume inspect "$volume" >/dev/null
echo "Unrelated Docker objects survived"
exit "$rc"
