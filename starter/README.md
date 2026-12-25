# Guildhall starter content

In an empty Forge, choose **Add starter content** to get these projects as drafts, even offline.

To bring in your own changes, link your Git repository in the Forge or upload this folder as an archive:

```sh
tar czf starter.tar.gz -C starter .
```

- `blueprints/`: two Range designs, `kali-desktop` and `ad-basic`.
- `ansible/roles/guildhall_xrdp`: the role that lets the browser reach a Linux desktop.
- `courses/file-permissions/` holds a lesson with a diagram, a knowledge check, flashcards, a sheet to print and a quiz. Choose **Preview** in its project to play it without Ludus.
- `courses/linux-first-steps/` launches `kali-desktop`, so publish that design first (`guildhall check` says so with exit code 4).
- `courses/sort-the-inbox/`: a CTF for beginners on `kali-desktop`.
- `.agents/skills/`: how an AI agent writes a Course and draws a banner here.

Apache-2.0: see [LICENSE](LICENSE). Use it as the start of your own content.
