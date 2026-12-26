## Review the overnight evidence

At 03:30, the shift manager reads “one compliant, one in progress” as a reason to approve the wave. Allow six minutes to read the packet and use the same device and update identifiers across the exhibits.

### E4 Deployment settings and service limits

Both records specify Required. The deadline behavior permits neither installation nor restart outside an applicable maintenance window. Restart suppression is off. The approved operational plan budgets up to 25 minutes for the update, 10 for restart and 5 for the manifest check. The draft is for 18 July. There is no scheduled supervision after 02:45.

| Deployment | Target | Availability and deadline evidence |
| --- | --- | --- |
| D-41, pilot | C-11 | Available from 20:00 on 16 July. Effective deadline on both clients 00:50 on 17 July. |
| D-42, draft | C-12 | Proposed availability 00:30 and configured deadline 02:00 on 18 July. Effective deadline awaits client evidence if approved. |

| Device membership | Applicable window on the relevant night |
| --- | --- |
| Both pilot desks through Pilot Ring C-11 | 17 July 01:00–01:40 |
| TERN-02 also through Spare Desk Service | 17 July 01:25–02:00 |
| RELIEF-07 through Night Wave C-12 | 18 July 02:00–02:45 |
| RELIEF-07 also through Dock Diagnostics | 18 July 02:30–03:15 |

All four windows are of type Software updates. The supplied window inventory is complete for these devices on those nights. Dispatch clears the two pilot desks for interruption from 01:00 through 02:00. The relief desk's change period is 02:00 through 02:45. Keep these operational limits beside your calculated client windows.

### E5 Pilot client records for D-41 and U-52

These are normalized summaries, not literal log lines. Each row refers to the update group and deployment above. Fresh state for this case means state observed after the recorded restart. The site records each required pilot desk individually.

| Source | TERN-01, 17 July UTC | TERN-02, 17 July UTC |
| --- | --- | --- |
| Deployment evaluation and update scan | 00:42 policy evaluated, 00:44 required | 00:43 policy evaluated, 00:46 required |
| Update handler | 00:46 content cached, 01:01 install began, 01:18 completed requiring restart | 00:48 content cached, 01:19 install began, 01:42 completed requiring restart |
| Restart coordination and system boot evidence | 01:18 restart pending, 01:24 next boot recorded | 01:43 restart pending, no later boot record supplied |
| Client status and site receipt | 01:28 post-boot scan reports installed, 01:33 site records compliant | 01:44 pending restart state sent, 01:56 site records in progress |
| Dispatch test | 01:32 supervisor opened the current manifest and verified relief takeover | No post-restart test supplied |

At 03:30 the dashboard still shows one compliant and one in progress. It does not give a reason for the second device's pending restart. The reviewer requires both named pilot desks to show a completed restart where required, a fresh client update result, matching site status and a passed manifest/takeover test before the wave may proceed.

### Mark the last confirmed step

Put one line per device on your review sheet. For each, write the latest confirmed stage, the time and source, and either the evidence that satisfies the acceptance rule or the missing observations. Use E4 to calculate each effective client window and the latest planned start for RELIEF-07 given the business budget. If an update started at 02:35, would its maximum runtime fit technically? Would dispatch's release rule still fit?

Carry your calculations into [the release hold Check](#check-release). Use [E1 through E3](#packet) when you need to confirm who acts or which desk is in scope.
