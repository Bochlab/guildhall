# Behind your own proxy

For Guildhall on Docker, and [on Linux or Proxmox VE](#without-docker). The Helm chart sets up its Ingress itself.

Guildhall serves plain HTTP on port 8080, and [packages of other publishers](packages.md) on 8444, and your proxy does HTTPS. The proxy must:

- pass `Host` unchanged
- pass WebSockets, which the console uses
- neither buffer nor cut long answers, as pages follow changes over one that stays open

A health probe asks for `/api/ready` under `GUILDHALL_URL`'s name.

## Set it up

The examples run the proxy in the same Compose project, on a network with a fixed address, and stop publishing Guildhall's own ports, so nobody can go around the proxy. Each is a whole `compose.override.yaml`, a file of your own that Compose reads beside `compose.yaml`. In `.env`:

```bash
GUILDHALL_URL=https://guildhall.example.com
GUILDHALL_TRUSTED_PROXIES=172.30.0.10
GUILDHALL_TLS_CERT=
GUILDHALL_TLS_KEY=
```

Then run `docker compose down` once, as the network changes, and `docker compose up -d --wait`. Traefik 3.7 and Caddy 2.11 were tested this way.

Guildhall takes a client's address, by which it limits failed logins, from `X-Forwarded-For` only when the connection comes from `GUILDHALL_TRUSTED_PROXIES`. It reads no other `X-Forwarded-*` header.

**A proxy on the host itself** reaches Guildhall as the network's gateway. Keep the `networks` block, trust `172.30.0.1`, and publish the ports on loopback only: `ports: !override ["127.0.0.1:8080:8080", "127.0.0.1:18444:8444"]`.

### Without Docker

With the proxy on the same machine, have Guildhall listen there alone, in `/etc/guildhall/guildhall.env`:

```bash
GUILDHALL_LISTEN=127.0.0.1:8080
GUILDHALL_DELIVERY_LISTEN=127.0.0.1:18444
GUILDHALL_TRUSTED_PROXIES=127.0.0.1
```

The proxy then serves 443, and 8444 for packages. With the proxy on another machine, Guildhall speaks plain HTTP over the network between them, so keep that network private, and let the firewall take TCP 8080 and 8444 from the proxy's address alone. Whoever reaches them directly goes around the proxy.

### Traefik

```yaml
# compose.override.yaml
services:
  guildhall:
    ports: !reset []
  traefik:
    image: traefik:v3.7
    restart: unless-stopped
    command:
      - --entrypoints.websecure.address=:443
      - --entrypoints.publisher.address=:8444
      - --entrypoints.web.address=:80
      - --entrypoints.web.http.redirections.entrypoint.to=websecure
      - --providers.file.filename=/etc/traefik/guildhall.yml
      - --certificatesresolvers.le.acme.tlschallenge=true
      - --certificatesresolvers.le.acme.email=admin@example.com
      - --certificatesresolvers.le.acme.storage=/acme/acme.json
    ports: ["80:80", "443:443", "8444:8444"]
    volumes:
      - ./traefik.yml:/etc/traefik/guildhall.yml:ro
      - acme:/acme
    networks:
      default: { ipv4_address: 172.30.0.10 }
    logging: { driver: json-file, options: { max-size: 10m, max-file: "3" } }
networks:
  default:
    ipam: { config: [{ subnet: 172.30.0.0/24 }] }
volumes:
  acme:
```

```yaml
# traefik.yml
http:
  routers:
    guildhall:
      rule: Host(`guildhall.example.com`)
      entryPoints: [websecure]
      service: guildhall
      tls: { certResolver: le }
    publisher:
      rule: Host(`guildhall.example.com`)
      entryPoints: [publisher]
      service: publisher
      tls: { certResolver: le }
  services:
    guildhall:
      loadBalancer:
        servers: [{ url: http://guildhall:8080 }]
    publisher:
      loadBalancer:
        servers: [{ url: http://guildhall:8444 }]
```

Traefik passes WebSockets and streams by default, and replaces any `X-Forwarded-For` a client sends.

### Caddy

```yaml
# compose.override.yaml
services:
  guildhall:
    ports: !reset []
  caddy:
    image: caddy:2.11
    restart: unless-stopped
    ports: ["80:80", "443:443", "443:443/udp", "8444:8444"]
    volumes:
      - ./Caddyfile:/etc/caddy/Caddyfile:ro
      - caddy:/data
    networks:
      default: { ipv4_address: 172.30.0.10 }
    logging: { driver: json-file, options: { max-size: 10m, max-file: "3" } }
networks:
  default:
    ipam: { config: [{ subnet: 172.30.0.0/24 }] }
volumes:
  caddy:
```

```
# Caddyfile
guildhall.example.com {
	reverse_proxy guildhall:8080
}
guildhall.example.com:8444 {
	reverse_proxy guildhall:8444
}
```

Caddy gets the certificate itself, passes WebSockets and streams by default, and replaces any `X-Forwarded-For` a client sends.

### Envoy and others

Envoy needs three settings beside the usual ones, on both listeners: `upgrade_configs: [{ upgrade_type: websocket }]`, `timeout: 0s` on the route, as its default cuts an answer after 15 seconds, and `use_remote_address: true`. For any other proxy, see what it must do above.

## Keep diagnostics private

Leave access logging off for **both** the Guildhall and publisher hosts. The Traefik example omits access logs and the Caddy example has no site log directive. Check inherited settings at the ingress, load balancer and CDN too. On an NGINX proxy use `access_log off;` in each server block. Error logs, debug traces and upstream retries can still contain complete URLs.

If access records are necessary, allow only time, numeric status, duration and the upstream response’s generated X-Request-Id where present. Avoid raw paths, query strings, client addresses, cookies, authorization, referrers, WebSocket details and bodies. Restrict logs to operators and rotate them on a short local schedule.

In an isolated test, send a request to each host with a different fictional marker in the path, query and a dummy header. Include a successful health probe on Guildhall and a missing resource on the publisher. Repeat after a retry. Check every proxy layer, its error log and any trace collector for both markers. Remove the test captures and fix any disclosure before opening access. See [safe support summaries](troubleshooting.md#share-a-support-summary).
