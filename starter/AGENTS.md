# Content for Guildhall

These instructions apply to the starter content. Use this directory as the working directory, whether you have a Guildhall checkout or a standalone copy of the content.

For a change to Guildhall itself, use the repository's tests with fake Ludus. The steps below apply only when the owner has authorized a connection to a Guildhall installation.

- Read the rules first: `GET $GUILDHALL_URL/api/forge/instructions` with the header `Authorization: Bearer $GUILDHALL_API_KEY`. Never print the key or commit it.
- Write a Course with the skill `.agents/skills/guildhall-course-authoring/SKILL.md`, a Range design with `.agents/skills/guildhall-range-design/SKILL.md`, and a banner with `.agents/skills/guildhall-art/SKILL.md`.
- Confirm the destination before running `guildhall check .`. It uploads this directory and writes drafts to the server. A person reviews and publishes them.
