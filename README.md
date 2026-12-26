<p align="center">
  <img src="docs/assets/banner.webp" alt="Guildhall. Pixel art of a guild hall at night: people walk up to its open door, and four flags hang between the lit windows." width="100%">
</p>

<h1 align="center">A cyber university in a box</h1>

<p align="center">Learn by doing, on real virtual machines that <a href="https://docs.ludus.cloud">Ludus</a> builds for each person.</p>

<p align="center">
  <a href="#try-the-development-version"><strong>Try it</strong></a> ·
  <a href="https://guildhall.bochlab.dev/docs/">Docs</a> ·
  <a href="https://guildhall.bochlab.dev/api/">API reference</a> ·
  <a href="#install">Install</a> ·
  <a href="CONTRIBUTING.md">Contribute</a>
</p>

> [!WARNING]
> **Guildhall is in development and is not in a working state yet.** There is no release. Expect missing and broken parts, and do not use it for real classes or keep data in it that you need.

Guildhall is a training platform you host yourself. A learner opens a lesson, launches its Range, works on the machines in the browser and presses Submit. Guildhall then looks at the machines and grades what was done there.

It is one Go program in one container, without special privileges. It manages your Ludus server from any machine, with a URL and an admin key.

![A learner's Kali desktop in the browser, signed in to a server in the terminal, and beside it the instructions, the Checks and the machine's own keys](docs/assets/console.webp)

## What you can do with it

**Learn.** Take Courses made of pages, quizzes and Range Units. Open a Linux or Windows desktop in the browser with the lesson beside it, or use remote desktop over your own WireGuard profile. Every Submit says which Checks passed, and can give a hint for the others. Flashcards come up again on Home when they are due, and cheat sheets go with you as text or on paper.

Five Courses teach the basics of running systems: Linux, Windows, networks, SSH with tunnels, and Active Directory.

![A Course on Linux basics drawn as a path of ten stops: four are done, and the fifth says You are here](docs/assets/path.webp)

**Compete.** Play a CTF in the Arena, with a Scoreboard. Guildhall can write new flags into every Range, so an answer passed on is worth nothing.

![The Arena: the CTF Harbor lights with its challenges and a Scoreboard of four people](docs/assets/scoreboard.webp)

**Teach.** Put people into Classes, assign Courses and Campaigns with dates, and see where everyone stands. An Exam is open on set days with a set number of Submits, and an Instructor signs it off.

![A Class of four people in Teach, with each person's progress on five Courses](docs/assets/class.webp)

**Make content.** Draw a Range on a map with its YAML beside it, and write pages as the learner sees them: type / for a console, a table or a diagram, which you draw by hand. The Forge keeps it all as plain files, and you can link a Git repository instead. A Test run proves on a real Range that every Check fails before the work and passes after it. Then one button publishes it, or a colleague approves it first, as you choose.

![A Range design in the Forge: a map of the internet, the router and three VLANs, with green arrows for tcp 22 and tcp 22 and 80, and beside it the YAML, with the lines of the chosen gateway marked](docs/assets/range-design.webp)

![A page of a Course in the Forge's editor: a console block, and a diagram that is being drawn, with one box chosen and its name to fill in below](docs/assets/editor.webp)

**Bring your own AI agent.** Claude Code, Codex, opencode and others work in the Forge [over MCP](docs/ai-agents.md) with a key that can write drafts and start Test runs, and can never publish.

**Fit in with what you have.** Guildhall is a [cmi5](https://aicc.github.io/CMI-5_Spec_Current/) LMS with its own record store. It plays [packages of other publishers](docs/packages.md), another LMS can launch its Range Units, and other systems can read its records over xAPI. People sign in with a password or through your OpenID Connect provider.

<details>
<summary>More pictures: a lesson with its Range, the Course catalog and what comes with Guildhall</summary>

![A lesson: seven numbered jobs on a server, and beside them the learner's running Range with its login](docs/assets/range-unit.webp)

![The Course catalog, with a pixel-art banner and the learner's progress on each Course](docs/assets/courses.webp)

![The Forge's Library: the Courses, the CTF and the Range designs that come with Guildhall, ready to publish](docs/assets/ready.webp)

</details>

## Try the development version

Try the **File permissions** lesson and quiz with Git and Docker Engine 28 or later with Compose. You only need [Ludus](https://docs.ludus.cloud) for Ranges (2.3.11 or later, including Community).

Run these commands in a new terminal. The `unset` line keeps Compose from connecting to a Ludus server configured in your shell.

```sh
git clone https://github.com/Bochlab/guildhall && cd guildhall
unset LUDUS_URL LUDUS_API_KEY
docker build -t guildhall:dev .
GUILDHALL_IMAGE=guildhall:dev docker compose up -d --wait
docker compose exec guildhall /guildhall setup-token
```

Keep the setup token private. It lets the first person who uses it create an Admin.

1. Open **[localhost:8080](http://localhost:8080)** in a browser on the same machine. Enter the token, and choose the first Admin's email and password.
2. Enter the URL and key of [a Ludus admin user made for Guildhall](docs/ludus.md), or skip this for now.
3. Press **Publish** on the page with your first Courses. **File permissions**, a lesson with a quiz, needs no Ludus: take it under **Learn > Courses**. See [how to bring your own content](docs/authoring.md#the-files).

Run `docker compose down` to stop the trial and keep its data. To start again, clear any Ludus credentials and repeat the `docker compose up` line with the same image.

For access from other machines, [configure an address and a certificate](docs/install-docker.md#install).

## Install

| Where | What you get |
| --- | --- |
| [Docker](docs/install-docker.md) | one container with Compose, on SQLite or Postgres |
| [Kubernetes](docs/install-kubernetes.md) | a Helm chart, with a volume or a CloudNativePG cluster |
| [Linux](docs/install-linux.md) | one program and a systemd service, on amd64 or arm64 |
| [Proxmox VE](docs/install-proxmox.md) | one command that makes a container |

## Guides

| Guide | What it covers |
| --- | --- |
| [Connect Ludus](docs/ludus.md) | the admin user, the certificate, the tunnel, a new key or server |
| [Single sign-on](docs/single-sign-on.md) | your own identity provider, for Guildhall and for Ludus |
| [The database](docs/database.md) | SQLite or Postgres, backup, restore, going back |
| [Behind your own proxy](docs/proxy.md) | Traefik, Caddy and others |
| [Publisher packages](docs/packages.md) | cmi5 packages from elsewhere, and what they may do |
| [Audit and records](docs/records.md) | who did what, exports, erasing a person |
| [Your first CTF](docs/first-ctf.md) | the CTF that comes with Guildhall, from one button to a Scoreboard |
| [Windows classes](docs/windows-checks.md) | what to look at the day before |
| [Write content](docs/authoring.md) | Range designs and Courses, from draft to release |
| [API reference](docs/api.md) | authentication, endpoints and examples |
| [AI agents and CI](docs/ai-agents.md) | MCP, API keys, `guildhall check` |
| [Troubleshooting](docs/troubleshooting.md) | symptoms, causes and fixes |

For people who work on Guildhall itself: [contributing](CONTRIBUTING.md), [architecture](docs/dev/architecture.md) and [what is in `docs/dev`](docs/dev).

## State of the project

**In development, and not in a working state yet.** There is no full release yet, only release candidates to try an installation with. Nothing is promised to keep working or to keep its data. What comes next is in the [issues](https://github.com/Bochlab/guildhall/issues).

Known limits: one Guildhall runs at a time for one Ludus server, and grading needs UDP 51820 from Guildhall to that server.

## Taking part

[Report a bug or suggest a feature](https://github.com/Bochlab/guildhall/issues/new/choose), [make a change](CONTRIBUTING.md) or read the [code of conduct](.github/CODE_OF_CONDUCT.md). Please [report security problems privately](SECURITY.md).

## Licence

[Apache-2.0](LICENSE), copyright 2026 Bochlab. Guildhall includes [work of others](NOTICE) under their own licences.
