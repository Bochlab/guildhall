At North Quay Ferries, the departures board runs on Ubuntu. After a rebuild, the Linux engineer reports that the board can look up a dispatcher in Active Directory. The shift supervisor asks whether the dispatcher can now sign in. What would you be willing to sign?

In **Notebook**, use **Notes** for your evidence. Record your predictions and redacted observations about Linux identity. Choose **Add to report** to copy all notes into your private **Report**. Your Range work is graded through the Course.

Allow **12 minutes** to read the case, **5 minutes** for the [Knowledge check](#decide) and **30 minutes** for the [Range](#enrollment) after it is ready. You should already be able to read a DNS address record and distinguish an account from a session. Keep the [field guide](#reference) handy.

## What it means to join

An organization can let Linux use its central directory instead of maintaining another list of people. The computer has its own account in Active Directory. Joining establishes a relationship between that computer and the domain. A machine authenticates on its own behalf. A human requests access to a particular service under a separate identity.

On the GOAD **lx01** extension, the Ubuntu computer is `dragonstone`. The controller `kingslanding` serves the domain `sevenkingdoms.local`. An **A record** connects the computer’s full DNS name to an IPv4 address. A computer account has its own object identifier. Deleting a computer account and creating another under the same name gives the new object a different identifier. A stale address record can outlive the old machine.

```diagram
alt: On dragonstone, adcli tests the machine relationship with kingslanding. The separate lookup of a dispatcher can use a local cache. Neither observation proves a user session opened.
dragonstone -> kingslanding: Computer test
dragonstone -> Name service: User lookup
Name service -> Local cache: May answer
```

## Two observations from Ubuntu

The directory client on this Ubuntu image is the **System Security Services Daemon** (SSSD). The operating system can ask it for an account through the Name Service Switch, the mechanism that chooses where to look for information such as names. SSSD can retain directory data in a local cache. The answer can remain available while the directory is unreachable.

The following lines are a **fictional transcript**. The engineer ran the machine test with the permissions needed to read the machine’s own enrollment material. The second command asks for the numeric Linux user identifier (UID) of one assigned training identity.

```text
08:10:03 UTC   adcli testjoin                       succeeded
08:10:05 UTC   id -u dispatch@sevenkingdoms.local  184201107
08:15:00 UTC   controller link interrupted
08:16:21 UTC   id -u dispatch@sevenkingdoms.local  184201107
```

The machine demonstrated its relationship at 08:10. The later lookup shows that the host could still supply a number at 08:16. A cached answer is a plausible explanation. There is no record of the source of that answer. The number alone cannot prove a fresh directory response.

A **security identifier** (SID) names a Windows security principal. Linux uses numeric UIDs for users. SSSD can map a directory identity to a UID. Comparing the two strings for equality would reject a perfectly normal mapping. Keep both with the name, domain and source that supplied each one.

## Work the shift handoff

Imagine that the controller now shows a different account identifier under the same computer name. The current address matches the old ticket. A supervisor wants to reuse the old ticket’s approval.

1. Start with the address. Its agreement supports the current name-to-address comparison.
2. The changed identifier breaks continuity with the original computer object. Hold the approval. Ask the rebuild owner for a dated enrollment test on the replacement.
3. A login decision needs an authorized test for the intended person, service and time. A denied session can coexist with a successful identity lookup. This teaching member deliberately restricts directory users to identity lookup.

> [!NOTE]
> A timeout during a machine test leaves its result unresolved. Preserve the error and check service readiness. Resetting an account on the strength of a timeout can interrupt a healthy service.

## Your decision

At 09:10 the computer test succeeded. At 09:12 the local lookup returned a UID. At 09:14 the service refused a new interactive session under the visitor policy. Write two sentences for the supervisor. Which part of the decision could be working exactly as designed? Try the [ticket review](#decide) before consulting the reference.

Read [Ubuntu’s guide to SSSD and Active Directory](https://documentation.ubuntu.com/server/how-to/sssd/with-active-directory/), the [Jammy adcli manual](https://manpages.ubuntu.com/manpages/jammy/man8/adcli.8.html) and the [SSSD caching explanation](https://sssd.io/contrib/architecture.html) for the limits of each observation.
