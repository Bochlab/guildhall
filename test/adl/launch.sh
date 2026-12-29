#!/usr/bin/env bash
# Another cmi5 LMS launches a Range Unit here: ADL's CATAPULT player, at its pinned commit, with SQL LRS as its record store.
# Guildhall runs against the fake Ludus:
#   scripts/test.sh run test/adl/launch.sh
# TestAnIndependentLMSLaunchesARangeUnit imports the exported package there, fails and passes the Range Unit, and reads
# what arrived.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
: "${GUILDHALL_TEST_RUN:?run it through scripts/test.sh run}"
suite=$(scripts/test.sh adl cmi5)
label="guildhall.test=$GUILDHALL_TEST_RUN"
# Named after its run from the start: a clean-up of another project deletes images without a name, and another run of ours keeps its own.
image=$(docker build -q -t "guildhall-adl-launch:$GUILDHALL_TEST_RUN" --label "$label" -f test/adl/launch.Dockerfile "$suite/player")

net=$GUILDHALL_TEST_RUN-launch
docker network create --label "$label" "$net" >/dev/null
# Databases in memory; MySQL's own place would be a volume.
mysql=$(docker run -d --label "$label" --network "$net" --network-alias rdbms --tmpfs /var/lib/mysql \
  -e MYSQL_RANDOM_ROOT_PASSWORD=yes -e MYSQL_USER=catapult -e MYSQL_PASSWORD=quartz -e MYSQL_DATABASE=catapult_player \
  mysql:8.0.31@sha256:3d7ae561cf6095f6aca8eb7830e1d14734227b1fb4748092f2be2cfbccf7d614 --character-set-server=utf8mb4 --collation-server=utf8mb4_unicode_ci --default-authentication-plugin=mysql_native_password)
store=$(docker run -d --label "$label" --network "$net" --network-alias lrs --tmpfs /db -e LRSQL_DB_NAME=/db/lrs.db \
  -e LRSQL_API_KEY_DEFAULT=suite -e LRSQL_API_SECRET_DEFAULT=suite -e LRSQL_ADMIN_USER_DEFAULT=suite -e LRSQL_ADMIN_PASS_DEFAULT=suitesuite \
  -p 127.0.0.1::8080 --platform linux/amd64 yetanalytics/lrsql:v0.9.13@sha256:a2efcda6fe864721d0ae28a5b788d24903082090d98f82c9e809b6cdea98c864)
wait_for() { # container, command...
  local id=$1
  shift
  for _ in {1..120}; do ! "$@" >/dev/null 2>&1 || return 0; sleep 0.5; done
  echo "FAILED: a server did not start"
  docker logs --tail 40 "$id" 2>&1 | sed -E -f test/adl/redact.sed
  exit 1
}
# The player sets its tables up once, as it starts.
wait_for "$mysql" docker exec "$mysql" mysqladmin status -h 127.0.0.1 -ucatapult -pquartz
player=$(docker run -d --label "$label" --network "$net" -p 127.0.0.1::3398 -e DB_HOST=rdbms -e DB_NAME=catapult_player \
  -e DB_USERNAME=catapult -e DB_PASSWORD=quartz -e API_KEY=suite -e API_SECRET=suite -e TOKEN_SECRET=suite \
  -e CONTENT_URL=http://localhost/content -e LRS_ENDPOINT=http://lrs:8080/xapi -e LRS_USERNAME=suite -e LRS_PASSWORD=suite "$image")
lrs=http://$(docker port "$store" 8080/tcp)/xapi
lms=http://$(docker port "$player" 3398/tcp)
wait_for "$store" curl -sf "$lrs/about"
wait_for "$player" curl -s "$lms/"

rc=0
GUILDHALL_ADL_LMS=$lms GUILDHALL_ADL_LRS=$lrs go test -tags adl -count=1 -timeout 5m -v -run '^TestAnIndependentLMSLaunchesARangeUnit$' ./internal/server >"$TMPDIR/test.log" 2>&1 || rc=1
grep -v '^{' "$TMPDIR/test.log" | sed -E -f test/adl/redact.sed
grep -q '^--- PASS: TestAnIndependentLMSLaunchesARangeUnit' "$TMPDIR/test.log" || rc=1
[ "$rc" = 0 ] || docker logs --tail 40 "$player" 2>&1 | sed -E -f test/adl/redact.sed
exit $rc
