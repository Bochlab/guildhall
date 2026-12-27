## A record arrives late

You have fifteen minutes for a first chronology. All rows are synthetic, on 12 May of the case year. Use occurrence time for the timeline. Keep collection time separately. Unless marked otherwise, times are UTC and the clocks agree within one second. The dispatch log uses a fixed UTC+02 offset.

| ID | Occurred | Origin and record |
| --- | --- | --- |
| C1 | 05:58:00 | beacon, Security 4728 record 231. Member vendor.lane, target ReleaseClerks, subject roster.ops. Received 06:09 |
| C2 | 06:00:00 | Controller export. ReleaseClerks has duty.shah and vendor.lane only. All three HQ accounts enabled |
| C3 | 06:02:12 | beacon, Security 4769 success for vendor.lane, service account SUMMIT$ |
| C4 | 06:02:14 | summit, Security 4624 type 3 for vendor.lane, local logon ID 0x71 |
| C5 | 08:03:00 +02 | Dispatch radio log. Yard requests confirmation of consignment F8 |
| C6 | 06:04:00 | summit, application reader. F8 opened in preview mode, session A18. No account field exported |
| C7 | 05:58:00 | Duplicate delivery of beacon Security 231 with the same fields. Received 06:09. Both receipts have minute precision |
| C8 | 06:11:00 | Operations clerk reports no signed receipt for F8 in the binder |

D1. The acting account roster.ops had an approved window to add the named relief clerk only. Its owner confirms a second reviewer was unavailable. The ticket does not name vendor.lane.

D2. The transaction feed missed the interval 05:55–06:10. A separate status feed delivered the preview record. The session-to-account join and the yard gate register are pending. Security logs include no mapping between A18 and 0x71. No clock correction can supply one.

D3. A verified midnight directory backup exists. The last documented restore exercise did not test the application exceptions or its transaction journal. The relief assignment ends when the next shift starts at 14:00 UTC on 12 May. Obtain a new roster before carrying forward any access.

## Build a defensible ledger

For every row, state the strongest supported claim, one competing interpretation and the evidence that would distinguish them. Annotate duplicate records without erasing their arrival histories. Distinguish a request for a ticket, a network logon, an application action and a physical release.

Use the [audit policy reference](https://learn.microsoft.com/en-us/previous-versions/windows/it-pro/windows-10/security/threat-protection/auditing/audit-security-group-management) for field meanings. If you treat a missing record as negative evidence, identify the working collection path that would have delivered it.
