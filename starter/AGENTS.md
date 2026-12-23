# Content for Guildhall

This repository holds Range designs, the Ansible roles they use, and Courses for Guildhall, in Ludus's source layout plus `courses/`.

- Read the rules first: `GET $GUILDHALL_URL/api/forge/instructions` with the header `Authorization: Bearer $GUILDHALL_API_KEY`. Never print the key or commit it.
- Write a Course with the skill `.agents/skills/guildhall-course-authoring/SKILL.md`, and a banner with `.agents/skills/guildhall-art/SKILL.md`.
- `guildhall check .` saves everything here as drafts and prints what is wrong. A person publishes.
