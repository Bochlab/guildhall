## Put the shift back in order

Dispatch recalls approving a change just before the shift. There are two global-group additions within that window and a third addition to a similarly named group. Work out what each approval covers before deciding how many incidents to open.

Allow six minutes for the worked join and 10 minutes for your own timeline. Use [Normalize the deliveries](#normalize) and the source fields from [Read the membership event](#fields).

### Exhibit E · Selected Security records

All times are on February 3, 2026, in UTC. Host names are shortened here. All rows are from the source Security channel and the Microsoft Windows Security Auditing provider. Identity letters refer to Exhibit I. In the 4624 rows the ID is the New Logon ID. It is the Subject Logon ID in the membership and file rows.

| Ref | Time | Source and record | Event | Selected fields |
| --- | --- | --- | --- | --- |
| W4 | 10:48:00 | winterfell 8244 | 4728 | Subject A, group G, member R, ID `0x2b14` |
| X3 | 10:55:04 | castelblack 31040 | 4663 | Subject L, ID `0x2b14`, `WriteData` (`0x2`), `D:\Sailings\0610.csv` |
| W2 | 10:46:00 | winterfell 8241 | 4728 | Subject A, group G, member L, ID `0x2a03` |
| W1 | 10:45:50 | winterfell 8240 | 4624 | New Logon A, ID `0x2a03`, type 3 (network) |
| X2 | 10:54:35 | castelblack 31038 | 4624 | New Logon L, ID `0x2b14`, type 3 (network) |
| W3 | 10:47:45 | winterfell 8243 | 4624 | New Logon A, ID `0x2b14`, type 3 (network) |
| X1 | 10:47:30 | castelblack 31020 | 4732 | Subject `CASTELBLACK\file.ops`, group C, member L, ID `0x100e` |

### Exhibit C · Change ledger

The dispatch owner says all approved changes to these manifest groups for the shift are represented below. At 06:00 dispatch time, the owner confirms there is no emergency approval for `relief.temp` and that the relief duty is read-only.

| Change | Approved at dispatch time | Authorized window at dispatch time | Scope |
| --- | --- | --- | --- |
| CHG-181 | 05:40 | 05:45–05:50 | Add L to G through A for the early shift. |
| CHG-182 | 05:42 | 05:45–05:50 | `CASTELBLACK\file.ops` adds L to C for practice files only. |

A worked join starts with W2 and W1. They name the same account SID A and the same session on `winterfell`, with W1 earlier. Match W2 to CHG-181 by comparing the action, group G, member L, actor A and time. The local 05:45–05:50 approval window is 10:45–10:50 UTC. W2 satisfies all of those conditions. The successful logon can support session correlation, while the ledger supplies approval.

Record numbers order entries within a source log. The same number on another computer has its own meaning. A logon ID also belongs to the local computer and session context. X2's `0x2b14` has a different host and account from W3's `0x2b14`. Close timestamps alone are weak evidence of a relationship.

### Reconstruct the case

Build one chronological table with date, UTC time, evidence reference, what happened and the limit of the claim. Include the seven distinct events, both approvals, the owner confirmation and the file server gap from [Choose the audit evidence](#audit). Place the gap as an interval. D3 belongs in the delivery notes for W4. Retain a qualification for ordering across computers where clock error is unmeasured.

Write two sentences comparing W4 to the routine examples. Identify the field on which CHG-181 and W4 disagree. Explain why X1 does not grant the north production permission even though its group has the same name. Then identify the logon you would use to add session context to W4 and to X3.

Further reading. Review Microsoft's definitions of network logon and the New Logon fields before making a session join. [Event 4624](https://learn.microsoft.com/en-us/windows/security/threat-protection/auditing/event-4624).
