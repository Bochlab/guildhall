# Guildhall starter content

Ready to publish as a repository of its own. Link that repository in the Forge, or upload this folder as an archive, which needs no internet access:

```sh
tar czf starter.tar.gz -C starter .
```

- `blueprints/`: two Range designs, `kali-desktop` and `ad-basic`.
- `ansible/roles/guildhall_xrdp`: the role that lets the browser reach a Linux desktop.
- `courses/`: `linux-first-steps`, which launches `kali-desktop`, so publish that design first (`guildhall check` says so with exit code 4).
- `.agents/skills/`: how an AI agent writes a Course and draws a banner here.

Apache-2.0: see [LICENSE](LICENSE). Use it as the start of your own content.
