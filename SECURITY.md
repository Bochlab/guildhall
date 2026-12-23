# Security

## Report a problem

Please report a vulnerability in private: on the repository's **Security** tab, choose [**Report a vulnerability**](https://github.com/Bochlab/guildhall/security/advisories/new). Do not open an issue for it.

Say which version you run, what someone could do, and how to see it happen. Leave out real keys, WireGuard configs and people's data.

You get an answer within a week. When the problem is confirmed, the fix comes in a new release with an advisory that names you, unless you would rather not be named.

## Supported versions

Only the newest release gets fixes.

## What counts

Guildhall holds an admin key of a Ludus server, runs other people's course packages and grades exams. These matter most:

- getting at that key, at another person's Range, answers or results, or at rights someone does not have;
- a course package that acts as the person who opened it;
- code that reaches the Ludus server without an Admin's approval;
- a grade or a record that is not true.

Ranges are vulnerable on purpose, so a hole in a Range VM is not one in Guildhall. A learner is often an administrator on such a VM and can change what it answers. [Architecture](docs/architecture.md#decisions) says what a Check does and does not prove.

A problem in Ludus itself goes to [its project](https://gitlab.com/badsectorlabs/ludus).
