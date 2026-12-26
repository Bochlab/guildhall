## Membership investigation worksheet

Use this printable sheet with the supplied exercises. Copy the exact identifiers into your case notes and cite the source of each claim.

| Record | What to record |
| --- | --- |
| Source | Computer, channel, provider, identified log generation, source record number, exhibit |
| Time | Source timestamp in UTC, original offset if available, each receipt timestamp, clock limitations |
| Change | Event ID, action, outcome, actor SID, group SID, member SID, local logon ID |
| Approval | Entry reference, scope, authorized group and member, required actor, approved window, lookup status |
| File | Host, object path, principal, right used, applicable permissions, audit subcategory and SACL, coverage |
| Follow-up | Fact and reference, supported risk, unresolved question, requested evidence, owner and update time |

### Questions to carry into a handoff

- Do two receipts point to the same original record?
- Does the logon correlation use the same host, account SID, session ID and plausible timing?
- Does the approval cover this member and group at event time?
- Which windows and operations could the collected evidence actually show?
- Which record would change the decision about the sailing?

Return to [Brief the sailing supervisor](#report).
