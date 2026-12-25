# Sourced by the suites that run against TestADLServer, with $tmp set, before they build their $image: the server is
# compiled meanwhile. adl_compiled waits for it.
# The parent may look for the URL before the background shell opens its output.
: >"$tmp/server.log"
for_docker=()
[ "$(uname)" != Darwin ] || for_docker=(CGO_ENABLED=0 GOOS=linux)
env "${for_docker[@]}" go test -c -tags adl -o "$tmp/server.test" ./internal/server >"$tmp/compile.log" 2>&1 &
compile=$!
adl_compiled() { wait $compile || { cat "$tmp/compile.log"; exit 1; }; }

if [ "$(uname)" != Darwin ]; then
  adl_server() { (cd internal/server && exec "$tmp/server.test" -test.timeout 30m -test.v -test.run '^TestADLServer$'); }
  adl_post() { curl -sSf -X POST "$1"; }
else
  # Docker's host network is that of its VM there, so the server runs in it too, beside the suite. A forwarded port loses
  # a request now and then.
  adl_server() {
    docker run --rm --label "guildhall.test=$GUILDHALL_TEST_RUN" --network host -e GUILDHALL_TEST_DATABASE_URL \
      -v "$PWD:$PWD:ro" -v "$tmp/server.test:/server.test:ro" -w "$PWD/internal/server" "$image" \
      /server.test -test.timeout 30m -test.v -test.run '^TestADLServer$'
  }
  adl_post() { docker run --rm --label "guildhall.test=$GUILDHALL_TEST_RUN" --network host "$image" curl -sSf -X POST "$1"; }
fi
