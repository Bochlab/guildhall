# Guildhall starter content

Guildhall brings these with it. An Admin publishes them, unchanged, with one button: at the end of the setup, or later under **Forge > Courses > Ready-made**. This also works offline.

To change them first, link your Git repository in the Forge or upload this folder as an archive. What you change goes its own way to being published:

```sh
tar czf starter.tar.gz -C starter .
```

- `blueprints/`: the Range designs. `kali-desktop` and `ad-basic` are plain ones to build on. `linux-server`, `windows-server`, `small-network`, `ssh-gateway` and `office-domain` hold the exercises of the five Courses for administrators.
- `ansible/roles/guildhall_xrdp`: the role that lets the browser reach a Linux desktop. The other roles set up the exercises.
- `courses/file-permissions/` holds a lesson with a diagram, a knowledge check, flashcards, a cheat sheet and a quiz. Choose **Preview** in its project to play it without Ludus.
- `courses/linux-first-steps/` launches `kali-desktop`, so that design is published first (`guildhall check` says so with exit code 4).
- `courses/linux-basics/`, `windows-server-basics/`, `network-basics/`, `ssh-tunnels/` and `active-directory-basics/`: the basics for administrators, to take in this order. Each has lessons, a knowledge check, one Range Unit, flashcards, a sheet and a quiz.
- `courses/sort-the-inbox/`: a CTF for beginners on `kali-desktop`.
- `organizations/`: the example teams that an Owner adds to an empty Organization. They use the Courses above for their training.
- `.agents/skills/`: how an AI agent, or you, makes a good Course, Range design and banner. Guildhall gives the same text over MCP.

Apache-2.0: see [LICENSE](LICENSE). Use it as the start of your own content.
