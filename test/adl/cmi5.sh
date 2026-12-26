#!/usr/bin/env bash
# Runs the ADL LMS test suite, at its pinned commit, against Guildhall on SQLite, with nothing beside it:
#   scripts/test.sh run test/adl/cmi5.sh [jest arguments]
# Without arguments it passes only when all 87 cases ran and passed; a skipped one fails it.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
: "${GUILDHALL_TEST_RUN:?run it through scripts/test.sh run}"
suite=$(scripts/test.sh adl cmi5)
tmp=$(mktemp -d)
mkdir -m 777 "$tmp/var"
. test/adl/server.sh
# Named after its run from the start: a clean-up of another project deletes images without a name, and another run of ours keeps its own.
image=$(docker build -q -t "guildhall-adl-cmi5:$GUILDHALL_TEST_RUN" --label "guildhall.test=$GUILDHALL_TEST_RUN" -f test/adl/cmi5.Dockerfile "$suite/lts")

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

rc=0
docker run --rm --label "guildhall.test=$GUILDHALL_TEST_RUN" --network host --security-opt label=disable \
  -e CATAPULT_LMS=/lts/lib/guildhall.js -e JEST_PUPPETEER_CONFIG=/lts/guildhall.puppeteer.js -e GUILDHALL_ADL_URL="$url" \
  -v "$PWD/test/adl/cmi5.js:/lts/lib/guildhall.js:ro" -v "$PWD/test/adl/cmi5.puppeteer.js:/lts/guildhall.puppeteer.js:ro" \
  -v "$tmp/var:/lts/var" "$image" npx jest --ci "$@" 2>&1 | sed -E -f test/adl/redact.sed || rc=1
adl_post "$url/stop" >/dev/null 2>&1 || true
wait $server || { rc=1; tail -n 60 "$tmp/server.log" | sed -E -f test/adl/redact.sed; }

report=("$tmp"/var/*.xml)
count() { grep -o "<$1[ />]" "${report[0]}" | wc -l | tr -d " " || true; }
echo "cases $(count testcase), failed $(count failure), skipped $(count skipped)"
[ $# -gt 0 ] || [ "$(count testcase) $(count failure) $(count skipped)" = "87 0 0" ] || rc=1
exit $rc
