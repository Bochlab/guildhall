# Working on Guildhall with an agent

The same rules hold for people and agents. Read [CONTRIBUTING.md](CONTRIBUTING.md) for the rules and the commands, [docs/architecture.md](docs/architecture.md) for how it is built and why, and [docs/development.md](docs/development.md) for what costs time once. The project's words are in [GLOSSARY.md](GLOSSARY.md), and the look is in [docs/design/README.md](docs/design/README.md).

- Never print or commit API keys, WireGuard configs, Range credentials or Ludus user secrets. Read them from the environment.
- Drive Ludus only through its API or CLI, and never change Proxmox on a Ludus host. Ask before you deploy, destroy or change anything on a Ludus server that is not a test server.
- Run the tests a change affects (`scripts/test.sh`), and look at every page you change.
- When written instructions and the code disagree, say so.
