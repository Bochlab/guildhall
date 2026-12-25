# Guildhall starter content

Guildhall brings these with it. An Admin publishes them, unchanged, with one button: at the end of the setup, or later under **Forge > Library > Ready-made**. This also works offline.

To change them first, link your Git repository in the Forge or upload this folder as an archive. What you change goes its own way to being published:

```sh
tar czf starter.tar.gz -C starter .
```

- `blueprints/`: two Range designs, `kali-desktop` and `ad-basic`.
- `ansible/roles/guildhall_xrdp`: the role that lets the browser reach a Linux desktop.
- `courses/file-permissions/` holds a lesson with a diagram, a knowledge check, flashcards, a sheet to print and a quiz. Choose **Preview** in its project to play it without Ludus.
- `courses/linux-first-steps/` launches `kali-desktop`, so that design is published first (`guildhall check` says so with exit code 4).
- `courses/sort-the-inbox/`: a CTF for beginners on `kali-desktop`.
- `.agents/skills/`: how an AI agent, or you, makes a good Course, Range design and banner. Guildhall gives the same text over MCP.

Apache-2.0: see [LICENSE](LICENSE). Use it as the start of your own content.
