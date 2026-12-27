## Bound the claim about the file

The file server shows a successful use of the write right shortly before loading. A dispatcher asks whether that proves the relief clerk edited the list. Check whose session used the right and what evidence is available for the rest of the window.

Allow five minutes to read and five minutes to write your findings. Use the [timeline exhibits](#timeline) alongside the configuration below.

### Exhibit S · Authorized configuration extracts

The directory and file owners supplied these views as of 10:56 UTC on February 3, 2026. No file versions or earlier permission snapshots are supplied.

| View | Observation |
| --- | --- |
| North directory membership on `winterfell` | Both L and R are direct members of G. |
| Production file on `castelblack` | `D:\Sailings\0610.csv` has an Allow Modify permission for G and an Allow Read permission for `NORTH\ManifestReaders`. |
| Production share | The share allows Change for G and Read for `NORTH\ManifestReaders`. The supplied permissions describe this access route. |
| Same-named group C | The local group has a grant on a practice folder only. The production file and share permission extracts have no entry for C. |

W4 identifies an addition. The membership view corroborates that R was still listed on `winterfell` at 10:56 UTC. The share and file entries identify a plausible path to modification if a session includes G and the applicable permissions allow the request. A group snapshot does not date the first session that could edit. Replication and an already-issued security context can separate a membership change from the moment a session can use it.

### Work up from the strongest observation

For X3, check the source computer, object path, access used and subject SID. It records a `WriteData` operation on the production file under L, the approved editor. X2 provides logon context for that same account and computer. The audit record gives neither the altered rows nor a checked copy of the file.

For R, the packet has no corresponding file write evidence. Exhibit P identifies a gap in the relevant source. Even outside the gap, the SACL and event selection cover specific activity. An edit through a different file operation, such as replacing a file via its parent directory, could require evidence about a different object or right. A repeated 4663 search over the same packet cannot settle whether the relief account accessed or changed the manifest.

Write three findings for your case notes. Label a **confirmed fact**, a **supported risk**, and an **unresolved question**. Cite specific exhibits for each. Then name one evidence request for the human or job behind A, and one for the accuracy of the 06:10 manifest. Explain which uncertainty each request could reduce. Add a sentence saying why a matching 4624 for R, if later recovered, would still leave the file question open.

Further reading. Compare an object access right actually used with a request to open a handle. Neither event contains a file diff. [Event 4663](https://learn.microsoft.com/en-us/previous-versions/windows/it-pro/windows-10/security/threat-protection/auditing/event-4663) · [Event 4656](https://learn.microsoft.com/en-us/previous-versions/windows/it-pro/windows-10/security/threat-protection/auditing/event-4656).
