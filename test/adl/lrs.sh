#!/usr/bin/env bash
# Runs the ADL LRS conformance suite for xAPI 1.0.3, at its pinned commit, against Guildhall's record store on
# SQLite, with nothing beside it:
#   scripts/test.sh run test/adl/lrs.sh [pattern]
# Without a pattern it passes only when all 1365 cases ran and the failing ones are exactly those of
# test/adl/lrs.failing: a new one fails it, and so does a listed one that passes. WHY=1 also prints why each failed.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
: "${GUILDHALL_TEST_RUN:?run it through scripts/test.sh run}"
suite=$(scripts/test.sh adl lrs)
tmp=$(mktemp -d)
mkdir -m 777 "$tmp/logs"
. test/adl/server.sh
# Named after its run from the start: a clean-up of another project deletes images without a name, and another run of ours keeps its own.
image=$(docker build -q -t "guildhall-adl-lrs:$GUILDHALL_TEST_RUN" --label "guildhall.test=$GUILDHALL_TEST_RUN" -f test/adl/lrs.Dockerfile "$suite")

adl_compiled
adl_server >"$tmp/server.log" 2>&1 &
server=$!
url=''
for _ in {1..600}; do
  url=$(sed -n 's/^Guildhall adl serving //p' "$tmp/server.log")
  [ -z "$url" ] || break
  kill -0 $server 2>/dev/null || break
  sleep 0.5
done
[ -n "$url" ] || { cat "$tmp/server.log"; exit 1; }
adl_post "$url/lrs" >/dev/null

rc=0
# Its exit status is the number of failed cases modulo 256, so the log is what counts.
docker run --rm --label "guildhall.test=$GUILDHALL_TEST_RUN" --network host --security-opt label=disable -v "$tmp/logs:/lrs/logs" \
  "$image" node bin/console_runner.js -x 1.0.3 -e "$url/record-store" -a -u suite -p suite ${1:+-g "$1"} >"$tmp/run.log" 2>&1 || true
docker run --rm --label "guildhall.test=$GUILDHALL_TEST_RUN" --network none --security-opt label=disable -e WHY="${WHY:-}" \
  -v "$tmp/logs:/logs:ro" -v "$PWD/test/adl/lrs.js:/lrs.js:ro" "$image" node /lrs.js /logs >"$tmp/failing" 2>"$tmp/counts" ||
  { rc=1; tail -n 40 "$tmp/run.log"; }
cat "$tmp/counts"
adl_post "$url/stop" >/dev/null 2>&1 || true
wait $server || { rc=1; tail -n 60 "$tmp/server.log"; }

if [ $# -gt 0 ]; then
  cat "$tmp/failing"
elif ! grep -q '^cases 1365,' "$tmp/counts"; then
  echo "FAILED: not all 1365 cases ran"
  rc=1
elif ! diff <(LC_ALL=C sort test/adl/lrs.failing | sed '/^$/d') <(LC_ALL=C sort "$tmp/failing" | sed '/^$/d'); then
  echo "FAILED: the failing cases are not those of test/adl/lrs.failing (< listed, > this run)"
  rc=1
fi
grep '^record store:' "$tmp/server.log" | sort | uniq -c || true
exit $rc
