# Guildhall on Kubernetes

Before installation or an update, [verify the release files and image](../SECURITY.md#check-what-you-downloaded). Use the verified copies in place of the download commands below. Keep the existing installation if verification fails.

A Helm chart: one pod, one volume, one Ingress. You can [connect Ludus](ludus.md) during setup or later.

Before you install, check the cluster for:

- An ingress controller.
- A storage class backed by local or block storage. SQLite does not work on NFS.
- Two host names pointing to the controller. Packages from other publishers need their own host so their scripts cannot run on Guildhall's host.

k3s includes ingress and storage. Talos needs both. The tested Talos setup used local-path-provisioner on a user volume and Traefik on the node's own ports. Each ran in a namespace labelled `pod-security.kubernetes.io/enforce=privileged`. Guildhall's namespace needs no such label.

**To run a change of your own**, in a checkout, build the image for your nodes and push it to a registry they can read:

```bash
docker buildx build --platform linux/amd64 -t registry.example.com/guildhall:dev --push .
```

Name it in `values.yaml`, and below give `helm` the folder `charts/guildhall` in place of the downloaded file:

```yaml
image:
  repository: registry.example.com/guildhall
  tag: dev
```

## Install

`values.yaml`:

```yaml
host: guildhall.example.com
publisherHost: content.example.net
ingress:
  tlsSecret: guildhall-tls # a certificate for both names; without it the controller shows its own
```

Once the namespace exists, let cert-manager create the Secret using `ingress.annotations`, or create it yourself.

```bash
kubectl -n guildhall create secret tls guildhall-tls --cert=cert.pem --key=key.pem
```

The chart ends HTTPS at the ingress controller. It handles renewal there. If you write your own Deployment and have Guildhall serve HTTPS itself, mount the whole TLS Secret as a read-only directory. For a mount at `/certs`, set `GUILDHALL_TLS_CERT=/certs/tls.crt` and `GUILDHALL_TLS_KEY=/certs/tls.key`. Use HTTPS for the probes and both upstream ports. A `subPath` mount keeps the old files. Once the volume changes, both ports [take the new pair within a minute](troubleshooting.md#health-says-renewal-refused-or-browsers-still-get-the-old-certificate).

```bash
curl -fsSLO https://github.com/Bochlab/guildhall/releases/download/v0.3.0-rc.1/guildhall-0.3.0-rc.1.tgz
kubectl create namespace guildhall
helm upgrade --install guildhall guildhall-0.3.0-rc.1.tgz -n guildhall -f values.yaml --wait
kubectl -n guildhall exec deploy/guildhall -- /guildhall setup-token
```

## Finish setup

1. **Admin**. Open Guildhall and enter the setup token. Choose your email, password and publishing policy (self-publishing or required peer review).
2. **Ludus**. Enter the [Ludus URL and key](ludus.md) or choose **Skip for now**.
3. **Courses**. Select [starter Courses](authoring.md#ready-made-courses) and press **Publish selected**. Confirm to share them with everyone who signs in. **File permissions** works without Ludus.
4. Press **Go to Guildhall** to finish. You can skip publishing and come back later in **Forge > Library > Ready-made**.

Lost the Admin password? [Make a reset link](troubleshooting.md#someone-forgot-their-password).

- **Networks**: a Range is a `10.N.0.0/16`, and none may be one your cluster uses. `reservedNetworks` has the defaults of k3s and Talos. If your LAN is in `10.0.0.0/8`, add it. If your cluster has others, set it, and `trustedProxies` to the network the ingress controller connects from.
- **Trusted proxies**: every pod in `trustedProxies` can name any address as a person's, and so get around the limit on failed logins. By default that is the whole pod network. If other people's pods run in the cluster, narrow it to the ingress controller: its node's part of the pod network, or the nodes' addresses when it uses the host's network.
- **Other pods**: without more, every pod in the cluster can open Guildhall past the ingress. Set `allowFrom` to the ingress controller, as `values.yaml` shows, and the chart adds a NetworkPolicy for it. It works only where the cluster's network enforces such policies: k3s does, Flannel alone, as on Talos by default, does not.
- **People's addresses**: after ten failed logins from one address, or from one IPv6 network, Guildhall stops an account there for 15 minutes. k3s hides all addresses behind one, so a stranger could keep a person out. This lets the real ones through:

  ```bash
  kubectl apply -f - <<EOF
  apiVersion: helm.cattle.io/v1
  kind: HelmChartConfig
  metadata: { name: traefik, namespace: kube-system }
  spec:
    valuesContent: |-
      service: { spec: { externalTrafficPolicy: Local } }
  EOF
  ```

- **Other settings** of [`.env.example`](../.env.example), such as single sign-on, go into a Secret with those names as its keys: `settingsSecret: <its name>`.
- **Privileges**: none. The pod runs in a namespace that enforces Pod Security `restricted`.
- **One replica**, on purpose: Guildhall keeps its jobs in memory and has one WireGuard identity. An upgrade stops the old pod first, so pages are away for some seconds.
- **An image from a registry of your own**: set `image.repository`, and `image.pullSecret` when it needs a login.

## Postgres with CloudNativePG

```bash
kubectl -n guildhall apply -f - <<EOF
apiVersion: postgresql.cnpg.io/v1
kind: Cluster
metadata: { name: db }
spec:
  instances: 2
  storage: { size: 5Gi }
  postgresql: { synchronous: { method: any, number: 1, dataDurability: preferred } } # while both run, a grade is on both before it counts
  bootstrap: { initdb: { database: guildhall, owner: guildhall } }
EOF
```

Then add to `values.yaml` before the first install:

```yaml
postgres:
  secret: db-app
  caSecret: db-ca
```

Guildhall then checks the server's certificate and name, and takes a renewed CA by itself. When the primary changes it waits for the new one. For another Postgres, make a Secret with the URL under `uri`, and one with its `ca.crt`. The volume stays: it holds Guildhall's keys.

## Back up, restore, upgrade, remove

```bash
(umask 077 && kubectl -n guildhall exec deploy/guildhall -- /guildhall backup > guildhall-backup.tar.gz)
```

To upgrade, back up, verify the new release, update `image.tag` in `values.yaml` to the new version and verified digest, and run the `helm upgrade` above with the new chart.

`helm uninstall guildhall -n guildhall` keeps the volume, and the same install takes it up again. To delete the data too: `kubectl -n guildhall delete pvc guildhall`.

To restore, install as above into a namespace without that volume (and with an empty database), stop Guildhall, and give the backup to a pod of the same kind. It needs `jq`:

```bash
kubectl config set-context --current --namespace guildhall
kubectl scale deploy/guildhall --replicas=0
kubectl wait --for=delete pod -l app.kubernetes.io/name=guildhall --timeout=2m
kubectl get deploy/guildhall -o json | jq '{apiVersion: "v1", kind: "Pod", metadata: {name: "restore"},
  spec: (.spec.template.spec | .restartPolicy = "Never" | .containers[0] |= (.args = ["restore"] | .stdin = true
    | .stdinOnce = true | del(.startupProbe, .livenessProbe, .readinessProbe)))}' | kubectl apply -f -
kubectl wait --for=condition=Ready pod/restore
kubectl attach -i restore < guildhall-backup.tar.gz
kubectl logs restore   # "Restored the backup of ..."
kubectl delete pod restore && kubectl scale deploy/guildhall --replicas=1
```

What a backup holds, what a restore undoes and how to go back to an older release is in [The database](database.md).
