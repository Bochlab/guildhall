## Recognize the next unapproved addition

The first alert fired on the text “ManifestEditors”. It counted two copies of the same event, raised a separate alarm for the training folder, and gave reviewers no way to see why the lead editor was expected. Design a rule that would have helped the morning shift.

Allow five minutes to read and eight minutes to test your proposed rule in **Notes**. Use [the change ledger](#timeline) and [identity references](#normalize).

### Start with a protected group

A useful rule begins with the thing the business protects. Here it is the north global group whose SID is G and whose membership can grant edit access to the sailing manifest. Use the source provider, Security channel, event ID 4728 and exact target group SID. Apply the rule to the North domain controller log sources that can record those writes. Only `winterfell` is supplied here. Deduplicate identical deliveries and preserve the source record references.

A missing target SID makes the event impossible to match to this group. Preserve it in the data-quality queue, flag the coverage gap and request the source record. Never clear it as routine. For a confirmed target with missing member or required actor information, use the unverified disposition below.

Compare each candidate with a ledger entry approved before the event. Require the same action, group SID, member SID, approved event-time window and actor SID when the approval specifies one. Separate three dispositions.

| Evidence | Disposition |
| --- | --- |
| Unique protected-group change with a matching approval | Record as approved and keep it searchable for review. |
| Unique protected-group change with no matching approval in an authoritative ledger | Alert for review. Resolve business status with the group owner. |
| Unique protected-group change with missing member or required actor fields or an unavailable or delayed ledger | Flag for review as approval unverified. Keep the raw event and retry the enrichment when information arrives. |

A matching actor or an addition during office hours cannot justify suppression by itself. A sound alert includes the actor, group and member SIDs, source record, event time, first receipt time and the reason approval did not match. A later ticket should be checked for approval time and scope. A ticket created afterward does not satisfy a requirement for preapproval.

For a worked example, CHG-181 matches W2 at 10:46 UTC. This is true even though receipt was 10:49:10 UTC. In a different case, a record might arrive after the window and still document an in-window action. Using receipt time would make that legitimate change look anomalous.

### Give the rule test cases

Write the rule in three or four sentences. Apply it to D1, D2, D3 and X1. Give the expected outcome and reason for each. Then test one additional case in which the approval feed is unavailable. Name one independent coverage check, such as expected source freshness, effective audit policy verification or an approved positive test whose record should arrive. Explain what it detects that the membership rule cannot. Decide where you would record scope limits if other groups can grant the same edit right.

Further reading. Use Microsoft's event catalog to select related removal or scope-change events for a broader inventory. [Events to monitor](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/plan/appendix-l--events-to-monitor).
