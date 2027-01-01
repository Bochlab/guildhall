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

Guildhall is a training platform for a homelab, a class or a whole organization. Draw a lab, and let people learn on real machines in it. Help them while they work, sign what they can do, and see who is ready.

It is one Go program in one container, without special privileges. It manages your Ludus server from any machine, with a URL and an admin key.

![A learner's Kali desktop in the browser, signed in to a server in the terminal, and beside it the instructions, the Checks and the machine's own keys](docs/assets/console.webp)

## What you can do with it

**Draw the lab.** Draw a Range on a map with its YAML beside it: machines, VLANs, and rules for the traffic you allow. Ludus builds it anew for each person. A Test run proves on real machines that the Checks tell undone work from done.

![A Range design in the Forge: a map of the internet, the router and three VLANs, with green arrows for tcp 22 and tcp 22 and 80, and beside it the YAML, with the lines of the chosen gateway marked](docs/assets/range-design.webp)

**Learn in it.** Take Courses made of pages, quizzes and Range Units. Open a Linux or Windows desktop in the browser with the lesson beside it, or use remote desktop over your own WireGuard profile. Every Submit says which Checks passed, and can give a hint for the others. [Paths](docs/tour.md#follow-a-path), flashcards, cheat sheets and a private notebook go with you.

**Help while it happens.** Run a Simulation for a group and see each participant's screen. When somebody is stuck, take control and work on it together. They always [read who helps](docs/tour.md#help-during-a-simulation).

![The participant's console while a trainer helps: a banner says that Amara Diallo helps on your screen and that both have its keyboard and pointer](docs/assets/helped.webp)

**Sign what they can do.** A Work Role is a job people train for. Its Skillbook lists what somebody shows before they work alone. A trainer signs each item, on a phone beside them if they like, and an Owner certifies the whole. [Train and sign off](docs/sign-off.md).

![A trainer signs the Skillbook of Priya Nair: four line items are signed with a name and a date, and a fifth is chosen with a note](docs/assets/skillbook.webp)

**See who is ready.** Draw your teams as deep as they go, and say how many people each one needs. Readiness shows each place as ready, on the way or open: as cards, as a board of every team beside every qualification, or as a map of your teams. [The way through a role](https://guildhall.bochlab.dev/organizations/) shows all of it in nine steps, and [Run an Organization](docs/organizations.md) how to begin.

![Home of an Organization: an arrow leads to each team, and below the chart a table names the people of each team with their role and level](docs/assets/org-home.webp)

![Readiness as cards: a ring says that 48 percent of 31 places are ready, and each qualification has a card with a block for each place, those that nobody fills yet first](docs/assets/readiness.webp)

| Board | Team map |
| --- | --- |
| ![Readiness as a board: a row for each qualification and a column for each team, and below it who fills the places of the Red Team, with two that nobody fills yet](docs/assets/readiness-board.webp) | ![Readiness as a map: each team with a ring and its places, and a dashed red arrow to the two teams where nobody fills a place yet](docs/assets/readiness-map.webp) |

**Teach a Class.** See where each learner is, [compare assignments](docs/tour.md#teach-a-class) and open submitted work from the roster. In a [Campaign](docs/authoring.md#offer-one-course-or-a-campaign), you can review portfolios, share feedback and release grades. An Exam is open on set days with a set number of Submits, and an Instructor signs it off.

**Compete.** Play a CTF in the Arena, with a Scoreboard. Guildhall can write new flags into every Range, so an answer passed on is worth nothing.

**Write your own content.** Write pages as the learner sees them: type / for a console, a table or a diagram, which you draw by hand. The Forge keeps it all as plain files, and you can link a Git repository instead. With self-publishing enabled, you can [publish now or request peer review](docs/authoring.md#publish-or-request-review). An Admin can also require review for the team.

**Bring your own AI agent.** Claude Code, Codex, opencode and others work in the Forge [over MCP](docs/ai-agents.md) with a key that can write drafts and start Test runs, and can never publish. A second kind of key opens your Organizations, for an agent or for [your own programs](docs/api.md).

**Fit in with what you have.** Guildhall is a [cmi5](https://aicc.github.io/CMI-5_Spec_Current/) LMS with its own record store. It plays [packages of other publishers](docs/packages.md), another LMS can launch its Range Units, and other systems can read its records over xAPI. People sign in with a password or through your OpenID Connect provider.

[Take the visual tour](docs/tour.md) to see all of it in pictures.

<details>
<summary>More pictures of Paths, Classes, the Arena and the Forge</summary>

![Two GOAD Courses passed and Course 3 expanded to show the next lesson](docs/assets/path.webp)

![Eight learners at different stages of a Campaign, with a portfolio ready for review](docs/assets/class.webp)

![The Arena: the CTF Harbor lights with its challenges and a Scoreboard of eight people](docs/assets/scoreboard.webp)

![A page of a Course in the Forge's editor: a console block, and a diagram that is being drawn, with one box chosen and its name to fill in below](docs/assets/editor.webp)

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
| [Visual tour](docs/tour.md) | Courses, Ranges, portfolios, Simulations, Organizations and Ludus Sources |
| [Run an Organization](docs/organizations.md) | for Owners: teams, Work Roles, requests, certifying and readiness |
| [Train and sign off](docs/sign-off.md) | for trainers: requests, Skillbooks, signatures and Simulations |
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

This page and the guides beside it describe `main`, which can be ahead of the newest release. [The site](https://guildhall.bochlab.dev/) describes the newest release.

The [newest release](https://github.com/Bochlab/guildhall/releases/latest) says what is new and what its limits are. Guildhall is young: before version 1.0 a new release may change how things work, and its notes say so. Your data moves along with each upgrade. Make a [backup](docs/database.md) before one. What comes next is in the [issues](https://github.com/Bochlab/guildhall/issues).

Known limits: one Guildhall runs at a time for one Ludus server, and grading needs UDP 51820 from Guildhall to that server.

## Taking part

[Report a bug or suggest a feature](https://github.com/Bochlab/guildhall/issues/new/choose), [make a change](CONTRIBUTING.md) or read the [code of conduct](.github/CODE_OF_CONDUCT.md). Please [report security problems privately](SECURITY.md).

## License

[Apache-2.0](LICENSE), copyright 2026 Bochlab. Guildhall includes [work of others](NOTICE) under their own licenses.
