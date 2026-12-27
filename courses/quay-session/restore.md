## Reopen the manifest before departure

Mina’s supervisor confirms that the Dispatch assignment was approved. The file service authenticated her, and the access rule grants readers the rights they need. Use the order of the records to decide what to refresh.

## Put the clock next to the identity

| Time | Supplied record |
| --- | --- |
| 05:38 | Mina signs in at the relief desk. The TGT’s group data lacks Dispatch |
| 05:44 | The supervisor’s approved addition of Mina to Dispatch is recorded |
| 05:46 | `winterfell` shows Mina in Dispatch, nested in ManifestReaders |
| 05:51 | A file service ticket is issued using the 05:38 TGT. The server accepts Kerberos and creates a network context without ManifestReaders |
| 05:52 | The 06:10 manifest read is denied. Share and file entries match the approved reader policy |

The 05:51 service ticket is newer than the assignment. Its source TGT is older. The server still evaluates a network context that lacks the group SID used by both permission layers. The directory record establishes approved eligibility, while the network record establishes what the server could use on that request.

### Predict a clean retry

Have Mina save open work, end the old file connection and sign out of Windows. For an online sign-in, the desk needs to reach a controller that sees the approved membership. Sign in as Mina, then reconnect to the same share path so the server establishes a new network context. Merely unlocking the desk or reopening a document can leave the existing context in use. Starting with fresh group data and a new network session makes the prediction testable.

Write the expected identity, enabled group and two file outcomes before reading the confirmation.

| Time | Supplied confirmation |
| --- | --- |
| 05:56 | New online sign-in as Mina. `winterfell` issues a fresh TGT containing Dispatch |
| 05:57 | Fresh Kerberos service session on `castelblack` shows ManifestReaders enabled for Mina |
| 05:58 | Read succeeds through the original share path. A write-open probe on the same manifest is denied before any data is written |

This is a read-only recovery. Dispatch can load the record for boarding, and the sailing record still has its intended write restriction. Both outcomes are needed for the handoff. A later retry that still fails calls for checking the controller’s membership view, the ticket’s origin, the server’s new session, and the actual share and file rules in that order.

Now suppose the 05:57 context contains ManifestReaders and the share permits Read, yet the file still refuses Read. Write the two file-level facts you would compare before proposing a change. Then [choose the next support action](#session-check).

Read Microsoft’s explanation of the distinction between old TGTs and old resource sessions. The article’s specific connectivity scenario concerns remote users. [Group changes and existing sessions](https://learn.microsoft.com/en-us/troubleshoot/windows-client/group-policy/group-membership-changes-not-updating-over-some-vpn-connections)
