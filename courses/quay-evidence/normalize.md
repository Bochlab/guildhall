## Keep the event and its delivery separate

Two copies of the same membership event reach the collector several minutes apart. At the same time, the routine editor addition arrives late. A timeline ordered by collector receipt would reverse the two real membership changes.

Allow five minutes. Work with UTC throughout your timeline, then translate the times that dispatch needs. In this packet the dispatch clock is UTC−05:00, so 05:48:00 dispatch time is 10:48:00 UTC. The `Z` at the end of a timestamp means UTC.

### What did the analyst know at 10:44?

Try a smaller example first. A controller records two routine changes, A and B. Its clock and the collector’s clock agree. The arrows show elapsed time in UTC. They make no claim about cause.

```diagram
alt: The controller records A at 10:40 UTC and B at 10:42. The collector receives B at 10:43 and A at 10:45. At 10:44 the collector has only B, even though A happened first.
1040 UTC (A recorded) -> 1042 UTC (B recorded): Two minutes
1042 UTC -> 1043 UTC (B arrives): One minute
1043 UTC -> 1045 UTC (A arrives): Two minutes
```

At 10:44 an analyst using only the collector can report B. The analyst cannot yet say it was the first change. At 10:45 the earlier event arrives. Keep the original report time when correcting the chronology so a reviewer can see why the first decision made sense.

### Exhibit D · Deliveries of directory events

All rows are dated February 3, 2026. Source computer is `winterfell.north.sevenkingdoms.local` and source channel is `Security`. Source record numbers here come from the same continuous log. The provider is `Microsoft-Windows-Security-Auditing`.

| Copy | Source UTC | Collector receipt UTC | Event ID | Source record | Member label |
| --- | --- | --- | --- | --- | --- |
| D1 | 10:48:00 | 10:48:06 | 4728 | 8244 | relief.temp |
| D2 | 10:46:00 | 10:49:10 | 4728 | 8241 | lead.park |
| D3 | 10:48:00 | 10:52:20 | 4728 | 8244 | relief.temp |

The original event time is when Windows logged the event. The collector timestamp marks when that copy arrived. Use the original time for ordering and the difference between timestamps to investigate delivery. Across machines, event order is an estimate when clock error is comparable to the gap between events. Record the offset and any known clock uncertainty. The packet provides a dispatch offset but no measurements of cross-host clock error.

### Exhibit I · Identity references

Letters in the later packet stand for these full SIDs. An analyst's durable record should keep the full identifier even when a display table abbreviates it.

| Ref | Account or group | SID |
| --- | --- | --- |
| A | `NORTH\svc.quayops` | `S-1-5-21-1111111111-2222222222-3333333333-1401` |
| G | `NORTH\ManifestEditors` | `S-1-5-21-1111111111-2222222222-3333333333-2302` |
| L | `NORTH\lead.park` | `S-1-5-21-1111111111-2222222222-3333333333-1508` |
| R | `NORTH\relief.temp` | `S-1-5-21-1111111111-2222222222-3333333333-1512` |
| C | `CASTELBLACK\ManifestEditors` | `S-1-5-21-4444444444-5555555555-6666666666-2106` |

### Normalize a record

Normalization maps different source field names onto a consistent set of fields so the next analyst can compare them. Keep the originals and link each normalized row back to its exhibit and record. For these membership rows record the event time in UTC, the receipt time or times, source computer, channel, provider, event ID, source record number, action, outcome, actor SID, target group SID, member SID and logon ID. Use an explicit unknown when a field is unavailable. You can add approval status as a separate annotation with its own reference.

Consider a worked mapping from W4 and D1. The source `SubjectUserSid` becomes `actor_sid = A`, `TargetSid` becomes `group_sid = G`, and `MemberSid` becomes `member_sid = R`. Record `action = member added` and `outcome = success`. Success describes the operation recorded by Windows. The approval decision must come from a different source.

Write normalized rows for the deliveries in Exhibit D. For D2, use the following source extract: `SubjectUserSid = A`, `TargetSid = G`, `MemberSid = L`, `SubjectLogonId = 0x2a03`. For D1 and D3 compare the source computer, channel, continuous log and record number, then confirm the event content matches. Say how many additions are represented, retain all delivery times in your notes, and put the additions in event order. If you later receive records from another host or another log generation, verify their provenance before treating a repeated record number as a duplicate.

Further reading. The schema distinguishes the time Windows logged the event from the number it assigned in the event log. [TimeCreated](https://learn.microsoft.com/en-us/windows/win32/wes/eventschema-timecreated-systempropertiestype-element) · [EventRecordID](https://learn.microsoft.com/en-us/windows/win32/wes/eventschema-eventrecordid-systempropertiestype-element).
