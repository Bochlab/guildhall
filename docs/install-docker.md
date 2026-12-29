# Guildhall on Docker

Before installation or an update, [verify the release files and image](../SECURITY.md#check-what-you-downloaded). Use the verified copies in place of the download commands below. Keep the existing installation if verification fails.

One container, with its records in a SQLite file on one volume. It needs Docker Engine 28 or later with Compose. Before it, [make a Ludus admin user](ludus.md).

## Install

**From the release.** Make a folder, such as `/opt/guildhall`, and fetch two files into it:

```bash
base=https://github.com/Bochlab/guildhall/releases/latest/download
curl -fsSLO $base/compose.yaml && (umask 077 && curl -fsSL $base/env.example -o .env)
```

`docker pull` and `curl` cannot say who made a release. To know that these files and the image come from this repository, [check their signature](../SECURITY.md#check-what-you-downloaded).

**From a checkout**, with a change of your own. Build the image there, and name it in `.env`:

```bash
git clone https://github.com/Bochlab/guildhall && cd guildhall
docker build -t guildhall:dev .
(umask 077 && cp .env.example .env && echo GUILDHALL_IMAGE=guildhall:dev >> .env)
```

Either way, go on in that folder. In `.env`, set `GUILDHALL_URL` to the address people will open. `GUILDHALL_BIND` is where Docker lets them in: every address of the machine, or name one. Docker opens a port past the machine's own firewall, `ufw` among them. Put a certificate for that address into `certs/`. One you make yourself works too; browsers warn about it once:

```bash
mkdir -p certs && openssl req -x509 -newkey rsa:2048 -nodes -days 825 -subj /CN=Guildhall \
  -addext "subjectAltName=DNS:guildhall.example.com" -keyout certs/key.pem -out certs/cert.pem   # or IP:192.0.2.10
sudo chown -R 65532:65532 certs && sudo chmod 600 certs/key.pem
```

To let a proxy do HTTPS instead, see [Behind your own proxy](proxy.md). Then start it, and show the setup token:

```bash
docker compose up -d --wait && docker compose exec guildhall /guildhall setup-token
```

Open the address, enter the token, choose the first Admin's email and password, and choose self-publishing or required peer review. Enter [the Ludus URL and key](ludus.md) or skip that step for now. Choose from [the Courses that come with Guildhall](authoring.md#ready-made-courses) and press **Publish selected**. Confirm to make them available to everyone who signs in. **File permissions** needs no Ludus. Press **Go to Guildhall** to finish or skip this step. If that password is ever lost, [`reset-link`](troubleshooting.md#someone-forgot-their-password) makes a link for a new one.

- **Only a browser on this machine**: leave the certificate out, and everything in `.env` but `GUILDHALL_IMAGE`. Guildhall is then at http://localhost:8080.
- **Port 8080 is taken**: publish another in a `compose.override.yaml` of your own beside `compose.yaml`, and put it into `GUILDHALL_URL`:

  ```yaml
  services:
    guildhall:
      ports: !override ["18080:8080", "8444:8444"]
  ```

- **You use the `ludus` CLI on this machine**: run `unset LUDUS_URL LUDUS_API_KEY` before each `docker compose up`. Compose takes a variable from your shell before `.env`, and Guildhall would be tied to that server and key.

## Postgres

To keep the records in a Postgres beside Guildhall, add this to `.env` before the first start, with a password from `openssl rand -hex 24`:

```bash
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

To upgrade, back up, verify the new release, replace `compose.yaml`, update `GUILDHALL_IMAGE` in `.env` to the new verified digest, and run `docker compose up -d --wait`. In a checkout, run `git pull`, `docker build -t guildhall:dev .` and `docker compose up -d --wait`.

`docker compose down` removes the container and keeps the data. `docker compose down -v` deletes the data too.
