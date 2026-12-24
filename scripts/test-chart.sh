#!/usr/bin/env bash
# Checks the Helm chart without a cluster.
set -euo pipefail
cd "$(dirname "$0")/.."

render() { helm template guildhall charts/guildhall --set host=guildhall.example.com,publisherHost=content.example.net "$@"; }
has() { grep -qF -- "$1" <<<"$2" || { echo "the chart lacks: $1" >&2; exit 1; }; }

helm lint --strict charts/guildhall --set host=guildhall.example.com,publisherHost=content.example.net

sqlite=$(render)
has 'replicas: 1' "$sqlite"
has 'type: Recreate' "$sqlite"
has 'helm.sh/resource-policy: keep' "$sqlite"
has 'value: "10.42.0.0/16,10.43.0.0/16,10.244.0.0/16,10.96.0.0/12"' "$sqlite"
[[ $sqlite != *DATABASE_URL* && $sqlite != *PGSSL* ]] || { echo "SQLite comes with settings of Postgres" >&2; exit 1; }
# What Pod Security "restricted" asks for.
for rule in 'runAsNonRoot: true' 'seccompProfile: { type: RuntimeDefault }' 'allowPrivilegeEscalation: false' 'drop: [ALL]'; do
  has "$rule" "$sqlite"
done

postgres=$(render --set postgres.secret=db-app,postgres.caSecret=db-ca)
has 'secretKeyRef: { name: db-app, key: uri }' "$postgres"
has 'value: verify-full' "$postgres"
has 'items: [{ key: ca.crt, path: ca.crt }]' "$postgres"

[[ $sqlite != *NetworkPolicy* ]] || { echo "a NetworkPolicy nobody asked for" >&2; exit 1; }
policy=$(render --set-json 'allowFrom=[{"namespaceSelector":{"matchLabels":{"kubernetes.io/metadata.name":"kube-system"}}}]')
has 'kind: NetworkPolicy' "$policy"
has 'kubernetes.io/metadata.name: kube-system' "$policy"

for name in host publisherHost; do
  if render --set "$name=" >/dev/null 2>&1; then echo "the chart installs without $name" >&2; exit 1; fi
done
