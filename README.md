<p align="center">
  <img src="docs/assets/banner.webp" alt="Guildhall, powered by Ludus and Proxmox. People approach a lantern-lit guild hall beneath four flags." width="100%">
</p>

<h1 align="center">Hands-on security training you host yourself</h1>

<p align="center">Learn by doing, on real virtual machines that <a href="https://docs.ludus.cloud">Ludus</a> builds for each person.</p>

<p align="center">
  <a href="#try-it"><strong>Try it</strong></a> ·
  <a href="https://guildhall.bochlab.dev/docs/">Docs</a> ·
  <a href="https://guildhall.bochlab.dev/api/">API reference</a> ·
  <a href="#install">Install</a> ·
  <a href="CONTRIBUTING.md">Contribute</a>
</p>

<p align="center">
  <a href="https://github.com/Bochlab/guildhall/releases/latest"><img src="https://img.shields.io/github/v/release/Bochlab/guildhall?label=release&color=2563eb" alt="The newest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/Bochlab/guildhall?color=2563eb" alt="License: Apache-2.0"></a>
  <a href="docs/ludus.md"><img src="https://img.shields.io/badge/Ludus-2.3.11%20or%20later-2563eb" alt="Works with Ludus 2.3.11 or later"></a>
</p>

Guildhall is a training platform for a homelab, a team or a whole organization. A learner opens a lesson, launches its Range, works on the machines in the browser and presses Submit. Guildhall then looks at the machines and grades what was done there.

It is one Go program in one container, without special privileges. It manages your Ludus server from any machine, with a URL and an admin key.

![A learner's Kali desktop in the browser, signed in to a server in the terminal, and beside it the instructions, the Checks and the machine's own keys](docs/assets/console.webp)

## What you can do with it

**Learn.** Take Courses made of pages, quizzes and Range Units. Open a Linux or Windows desktop in the browser with the lesson beside it, or use remote desktop over your own WireGuard profile. Every Submit says which Checks passed, and can give a hint for the others. Flashcards come up again on Home when they are due, and cheat sheets go with you as text or on paper.

[Take the visual tour](docs/tour.md) to see Course previews, Paths and optional Ranges.

**Follow a Path.** Continue the next lesson from Home or switch to the [Course map](docs/tour.md#follow-a-path) to see what opens next. Keep a private notebook and share a report when you’re ready.

![Two GOAD Courses passed and Course 3 expanded to show the next lesson](docs/assets/path.webp)

**Compete.** Play a CTF in the Arena, with a Scoreboard. Guildhall can write new flags into every Range, so an answer passed on is worth nothing.

![The Arena: the CTF Harbor lights with its challenges and a Scoreboard of eight people](docs/assets/scoreboard.webp)

**Teach.** See where each learner is in a Class, [compare assignments](docs/tour.md#teach-a-class) and open submitted work from the roster. In a [Campaign](docs/authoring.md#offer-one-course-or-a-campaign), you can review portfolios, share feedback and release grades. An Exam is open on set days with a set number of Submits, and an Instructor signs it off.

![Eight learners at different stages of a Campaign, with a portfolio ready for review](docs/assets/class.webp)

**Run your organization.** Draw your teams as deep as they go and see who is where. Make a Work Role for each job people train for, with proficiency levels in your own words. Learners ask for a role, and its trainers or an Owner answer. [See how it works](docs/tour.md#run-an-organization). This is new since v0.3.0 and comes with the next release.

![The home of an Organization: an arrow leads to each team, and each box names the people right there with their job and level](docs/assets/teams.webp)

**Make content.** Draw a Range on a map with its YAML beside it, and write pages as the learner sees them: type / for a console, a table or a diagram, which you draw by hand. The Forge keeps it all as plain files, and you can link a Git repository instead. A Test run proves on a real Range that the Checks tell undone work from done. With self-publishing enabled, you can [publish now or request peer review](docs/authoring.md#publish-or-request-review). An Admin can also require review for the team.

![A Range design in the Forge: a map of the internet, the router and three VLANs, with green arrows for tcp 22 and tcp 22 and 80, and beside it the YAML, with the lines of the chosen gateway marked](docs/assets/range-design.webp)

![A page of a Course in the Forge's editor: a console block, and a diagram that is being drawn, with one box chosen and its name to fill in below](docs/assets/editor.webp)

**Bring your own AI agent.** Claude Code, Codex, opencode and others work in the Forge [over MCP](docs/ai-agents.md) with a key that can write drafts and start Test runs, and can never publish. A second kind of key opens your Organizations, for an agent or for [your own programs](docs/api.md).

**Fit in with what you have.** Guildhall is a [cmi5](https://aicc.github.io/CMI-5_Spec_Current/) LMS with its own record store. It plays [packages of other publishers](docs/packages.md), another LMS can launch its Range Units, and other systems can read its records over xAPI. People sign in with a password or through your OpenID Connect provider.

<details>
<summary>More pictures of a Range Unit, the Course catalog and the Forge</summary>

![MINILAB instructions with a network map control and Launch Range button](docs/assets/range-unit.webp)

![Course cards for GOAD, DRACARYS and other directory labs with Range labels](docs/assets/courses.webp)

![The Courses of the Forge as cards, each with its picture and its live version](docs/assets/ready.webp)

</details>

## Try it

Try the **File permissions** lesson and quiz with Docker Engine 28 or later with Compose. You only need [Ludus](https://docs.ludus.cloud) for Ranges (2.3.11 or later, including Community).

Run these commands in a new terminal. The `unset` line keeps Compose from connecting to a Ludus server configured in your shell.

```sh
mkdir guildhall && cd guildhall
curl -fsSLO https://github.com/Bochlab/guildhall/releases/latest/download/compose.yaml
unset LUDUS_URL LUDUS_API_KEY
docker compose up -d --wait
docker compose exec guildhall /guildhall setup-token
```

Keep the setup token private. It lets the first person who uses it create an Admin.

1. Open **[localhost:8080](http://localhost:8080)** in a browser on the same machine. Enter the token, and choose the first Admin's email and password. Choose self-publishing to decide on each release, or require peer review.
2. Enter the URL and key of [a Ludus admin user made for Guildhall](docs/ludus.md), or skip this for now.
3. On **Your first Courses**, select **File permissions**, press **Publish selected** and confirm. Choose **Go to Guildhall**.

**Check the result.** Open **Learn > Courses**. You should see **File permissions**, a lesson and quiz you can take without Ludus.

You can also skip publishing and [bring your own content](docs/authoring.md#the-files).

Run `docker compose down` to stop the trial and keep its data. To start again, clear any Ludus credentials and repeat the `docker compose up` line.

For access from other machines, [configure an address and a certificate](docs/install-docker.md#install).

## Courses to start with

The image includes a starter library: Linux, Windows, networks, SSH and Active Directory, with a first CTF.

To add [20 Courses on Active Directory](courses/README.md) and seven Range designs based on GOAD, open **Forge > Courses > Bring in files > Link a Git repository** and enter `https://github.com/Bochlab/guildhall`. Choose a reviewed revision containing [source.yml](source.yml). For the Range designs alone, [add the same repository in Ludus](docs/ludus.md#browse-sources).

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
| [Visual tour](docs/tour.md) | Courses, Paths, Range controls, portfolios, Organizations and Ludus Sources |
| [Connect Ludus](docs/ludus.md) | the admin user, certificate, tunnel and optional [GOAD Source](docs/ludus.md#browse-sources) |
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

The [newest release](https://github.com/Bochlab/guildhall/releases/latest) says what is new and what its limits are. Guildhall is young: before version 1.0 a new release may change how things work, and its notes say so. Your data moves along with each upgrade. Make a [backup](docs/database.md) before one. What comes next is in the [issues](https://github.com/Bochlab/guildhall/issues).

Known limits: one Guildhall runs at a time for one Ludus server, and grading needs UDP 51820 from Guildhall to that server.

## Taking part

[Report a bug or suggest a feature](https://github.com/Bochlab/guildhall/issues/new/choose), [make a change](CONTRIBUTING.md) or read the [code of conduct](.github/CODE_OF_CONDUCT.md). Please [report security problems privately](SECURITY.md).

## License

[Apache-2.0](LICENSE), copyright 2026 Bochlab. Guildhall includes [work of others](NOTICE) under their own licenses.
