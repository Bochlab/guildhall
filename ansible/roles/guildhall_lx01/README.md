# GOAD lx01 enrollment

Use only with the isolated `goad-lx01` teaching design. The [GOAD lx01 extension](https://github.com/Orange-Cyberdefense/GOAD/tree/74af01eb9916e524557b3e73f390cb670f403ea1/extensions/lx01) supplies the member identity, guest allocation and learning context. Its Ludus configuration allocates the Ubuntu VM. Its installer handles the Linux membership and DNS work separately. This role implements that boundary for a directory-only classroom, with no external route for either guest.

## Before approval

- Review all tasks and the [package manifest](vars/main.yml). The role is designed for the Jammy amd64 server template, one domain and one controller. The Windows workstation is that controller. The role derives both IP addresses from the current Ludus inventory so they follow the assigned Range.
- The Ansible controller needs HTTPS access to [Ubuntu's snapshot service](https://snapshot.ubuntu.com/). It stages the packages privately, verifies every SHA-256 digest, transfers them to the guest and removes both temporary directories. The guest package manager sees only the local files. The role refuses package removals. Treat a missing dependency or an image mismatch as a failed preparation.
- The list was resolved without recommendations against the installed packages of a clean Ubuntu 22.04 template. The package paths and digests come from the Ubuntu archive's signed `jammy`, `jammy-updates` and `jammy-security` main indexes at `20261224T000000Z`. Package files are not bundled. Check support, security updates and license obligations before each semester. For a new template, resolve `adcli`, `sssd-ad` and `libnss-sss` again against its installed versions with signed index verification. Review any upgrades and replacement hashes, test on a fresh Range and approve a new revision. Never disable digest or signature checks to resolve drift.

## What runs

The member uses the domain controller for its private DNS suffix. Enrollment uses the Range's existing administrative settings through standard input with task logging suppressed. A pre-existing machine keytab is left intact. A failed [machine test](https://manpages.ubuntu.com/manpages/jammy/man8/adcli.8.html) stops the role. The [SSSD client](https://documentation.ubuntu.com/server/how-to/sssd/with-active-directory/) resolves one assigned training identity. Its access provider denies directory sign-in. No interactive login or service entitlement is granted by this role.

The final task on the Windows controller adds the one expected A record if absent and refuses a conflicting record. It refreshes a dated observation of the completed machine test and name lookup. It never modifies learner work. That observation is a classroom record, editable by a local administrator. It cannot certify current membership after a snapshot restore.

Require an enabled computer, one matching address, one Linux identifier and the correct assigned principal before a graded sitting. Check the clean, partial and corrected cases in Guildhall. Recheck the receipt and empty submission paths after Reset. Destroy a disposable copy after the session.
