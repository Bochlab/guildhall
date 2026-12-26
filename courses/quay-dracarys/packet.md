## Make a timeline from the first packet

The monitoring desk lists the board capture ahead of a share event. Did the board change before Syrax made a file request? Allow five minutes to read the records, then compare your timeline with a partner.

These fictional extracts are the information available at the 06:28 briefing. Every time is in Coordinated Universal Time (UTC) on the same day. The offices verified the source clocks agree within two seconds for this exercise. Event time is when the source recorded a fact. Received time is when the monitoring desk received the copy. The exports show selected fields and use aliases for people and services.

### A1 to A3 establish the baseline

| Exhibit | Source | Record |
| --- | --- | --- |
| A1 | Engineering continuity procedure | The duty engineer alone confirms a ramp release in the inspection ledger. By exception, that engineer may use a witnessed paper sign-off while the digital status is under review. The board is a convenience copy. The next engineering handoff is 06:35. |
| A2 | 06:14 ledger checkpoint copied by the duty engineer | Vhagar ledger entry R4‑218, revision 6, is `PENDING`. The previous job for the same ramp, R4‑203, is recorded as `RELEASED` on revision 4. These are distinct jobs. |
| A3 | Previous three completed run summaries | Syrax builds the board for the current job. The normal receipt includes the requested job, revision, source job and displayed status. The control team expects the source job to equal the requested job. |

### A4 to A8 describe the discrepancy

| Exhibit | Event / received UTC | Source / observation |
| --- | --- | --- |
| A4 | 06:20:10 / 06:20:16 | Balerion Security event 4769, success. Account `board-reader`, service account field `VHAGAR$` (Vhagar’s computer account). |
| A5 | 06:20:21 / 06:27:02 | Vhagar Security event 5145, success. Subject `board-reader`, share `EngineeringRead`, target `index/active-jobs.csv`, `ReadData` allowed at the share. |
| A6 | 06:20:33 / 06:21:01 | Syrax service journal. Packaging run `P-620` was published for requested job R4‑218. This abbreviated receipt leaves out the input job, revision and displayed status. |
| A7 | 06:26:00 / 06:26:20 | Crew supervisor’s saved board capture. Ramp 4, job R4‑218, run `P-620`, status `RELEASED`. |
| A8 | 06:28:00 / 06:28:00 | Duty engineer tells the incident desk that no approval was issued by the engineer for R4‑218 and no paper exception was requested. The 06:14 checkpoint is the latest ledger copy available to the desk at this point. |

Put A4 through A8 in event order. A5 preceded the board capture by more than five minutes even though its copy arrived later. Use A6 and A7’s shared run ID to connect the packaging message to the supervisor’s capture. A4 and A5 share an account and close timing with that run, which supports a candidate association. The packet supplies no request identifier joining either of those Windows rows to P-620.

Write down the maximum claim from A5 alone. Then name the row you would use to confirm what crews saw. Continue with [a source and claim check](#source-check).
