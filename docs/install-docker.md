# Guildhall on Docker

Before installation or an update, [verify the release files and image](../SECURITY.md#check-what-you-downloaded). Use the verified copies in place of the download commands below. Keep the existing installation if verification fails.

Guildhall runs in one container and stores its SQLite database on one volume. You need **Docker Engine 28 or later** with Compose. You can [connect Ludus](ludus.md) later.

## Install

Choose **one** source below. For a local trial, leave out the certificate and all settings in `.env` except `GUILDHALL_IMAGE`. Skip from your chosen source to [Start Guildhall](#start-guildhall) and open http://localhost:8080.

For access from other machines, [set the address and certificate](#set-the-address-and-certificate) before starting.

### From a release

Make a folder such as `/opt/guildhall` and fetch both files into it.

```bash
base=https://github.com/Bochlab/guildhall/releases/latest/download
curl -fsSLO $base/compose.yaml && (umask 077 && curl -fsSL $base/env.example -o .env)
```

`docker pull` and `curl` cannot say who made a release. To know that these files and the image come from this repository, [check their signature](../SECURITY.md#check-what-you-downloaded).

### From a checkout

If you changed the source, build the image in your checkout and name it in `.env`.

```bash
git clone https://github.com/Bochlab/guildhall && cd guildhall
docker build -t guildhall:dev .
(umask 077 && cp .env.example .env && echo GUILDHALL_IMAGE=guildhall:dev >> .env)
```

### Set the address and certificate

In the same folder, edit `.env`.

- **`GUILDHALL_URL`** is the address people open in their browser.
- **`GUILDHALL_BIND`** lets Docker listen on all addresses or on one you specify.

> **Check network access.** Docker can expose a port past the host firewall, including `ufw`.

Put a certificate for that address in `certs/`. For a self-signed certificate, replace the example name or IP below. Browsers will warn about it.

```bash
mkdir -p certs && openssl req -x509 -newkey rsa:2048 -nodes -days 825 -subj /CN=Guildhall \
  -addext "subjectAltName=DNS:guildhall.example.com" -keyout certs/key.pem -out certs/cert.pem   # or IP:192.0.2.10
sudo chown -R 65532:65532 certs && sudo chmod 600 certs/key.pem
```

If your proxy handles HTTPS, follow [Behind your own proxy](proxy.md).

### Start Guildhall

If you use the Ludus CLI here, run `unset LUDUS_URL LUDUS_API_KEY` before each `docker compose up`. Compose gives shell variables priority over `.env` and would connect to that server with that key.

Start the container and print the one-time setup token.

```bash
docker compose up -d --wait && docker compose exec guildhall /guildhall setup-token
```

## Finish setup

1. **Admin**. Open Guildhall and enter the setup token. Choose your email, password and publishing policy (self-publishing or required peer review).
2. **Ludus**. Enter the [Ludus URL and key](ludus.md) or choose **Skip for now**.
3. **Courses**. Select [starter Courses](authoring.md#ready-made-courses) and press **Publish selected**. Confirm to share them with everyone who signs in. **File permissions** works without Ludus.
4. Press **Go to Guildhall** to finish. You can skip publishing and come back later in **Forge > Courses > Ready-made**.

Lost the Admin password? [Make a reset link](troubleshooting.md#someone-forgot-their-password).

### Other Docker settings

- **Port 8080 is taken**: publish another in a `compose.override.yaml` of your own beside `compose.yaml`, and put it into `GUILDHALL_URL`:

  ```yaml
  services:
    guildhall:
      ports: !override ["18080:8080", "8444:8444"]
  ```

## Postgres

To keep the records in a Postgres beside Guildhall, add this to `.env` before the first start, with a password from `openssl rand -hex 24`:

```env
COMPOSE_PROFILES=postgres
POSTGRES_PASSWORD=
```

For a Postgres elsewhere, see [The database](database.md).

## Back up, restore, upgrade, remove

```bash
(umask 077 && docker compose exec -T guildhall /guildhall backup > guildhall-backup.tar.gz)
```

Copy `compose.yaml`, `.env` and `certs/` too. To restore, put those into a folder, with no volumes yet, and:

```bash
docker compose run --rm -T guildhall restore < guildhall-backup.tar.gz && docker compose up -d --wait
```

What a backup holds, what a restore undoes and how to go back to an older release is in [The database](database.md).

### Upgrade

Back up first and verify the new release.

- **Release**. Replace `compose.yaml` and set `GUILDHALL_IMAGE` in `.env` to the new verified digest.
- **Checkout**. Run `git pull` and rebuild with `docker build -t guildhall:dev .`.

Apply the update in the same folder.

```bash
docker compose up -d --wait
```

### Remove

`docker compose down` removes the container and keeps the data.

> **Data loss.** `docker compose down -v` deletes the data too.
