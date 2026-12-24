# Security

## Report a problem

Please report a vulnerability in private: on the repository's **Security** tab, choose [**Report a vulnerability**](https://github.com/Bochlab/guildhall/security/advisories/new). Do not open an issue for it.

Include the version or commit, the installation method, the impact and steps to reproduce with example data. Remove credentials, cookies, setup tokens, WireGuard configs, private addresses and personal data from logs and screenshots.

You get an answer within a week. For confirmed problems we coordinate the fix and disclosure with you. Let us know if you prefer to remain anonymous.

## Supported versions

Guildhall has no release yet. Report problems on `main` with the commit from `git rev-parse HEAD`. After the first release, only the newest release gets fixes.

## What counts

Guildhall holds an admin key of a Ludus server, runs other people's course packages and grades exams. These matter most:

- getting at that key, at another person's Range, answers or results, or at rights someone does not have;
- a course package that acts as the person who opened it;
- code that reaches the Ludus server without an Admin's approval;
- a grade or a record that is not true.

Ranges are vulnerable on purpose, so a hole in a Range VM is not one in Guildhall. A learner is often an administrator on such a VM and can change what it answers. [Grading](docs/dev/grading.md) says what a Check does and does not prove.

A problem in Ludus itself goes to [its project](https://gitlab.com/badsectorlabs/ludus).
