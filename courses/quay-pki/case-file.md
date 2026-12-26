## Join the handoff records

Allow six minutes for this first pass. Every timestamp is local on 17 June 2026 in the exercise. Ages, groups and records refer only to the supplied case. The dispatch office sends these exhibits before the 14:30 decision.

### A. Approval and issuer excerpts

| Evidence | Time | Supplied record |
| --- | --- | --- |
| A1 | 14:08 | Business ticket T-42 approved a replacement badge for Iona, relief clerk, for manifest read. The ticket carries Harbor Issuer request 210. |
| A2 | 14:10 | Harbor Issuer, event 4886, received request 210 for Relief Badge. |
| A3 | 14:12 | Badge desk copied the ticket status as “badge approved.” |
| A4 | 14:19 | Harbor Issuer, event 4889, request 210 pending. The 14:23 disposition export still shows pending. |
| A5 | 14:19 | Standby Issuer, event 4887, request 210 issued. The inventory associates its certificate S-17 with a scheduled dispatch-reader renewal for Bo. |
| A6 | 14:21 | The manifest report records two allowed read actions for Bo and shows a denied release action from Bo's session. It correlates Bo's sign-in to S-17. |
| A7 | 14:24 | Harbor's central feed is current through source time 14:16. A4 came from the issuer's own export. Two expected central delivery confirmations are missing. |
| A8 | 14:25 | The clearance copy of the approval register covers approved badge work through 14:23. The revised administrative approvals register is held by compliance and its extract has yet to arrive. |

Each CA assigns request IDs within its own records. The certificate identifier in a review should carry the issuer as well. Treat the receipt, pending state, issuance event and business approval as separate observations. North Quay's CA audit setup includes the issuance and request categories in the supplied window. A real review needs evidence of both CA auditing settings and Windows audit policy, plus the relevant local and forwarded coverage.

```diagram
alt: Use the work reference to match the badge ticket to the issuer’s record. Match the badge reference to the controller result, then use the session reference to find the manifest service’s decision.
Badge ticket -> Issuer record: work reference
Issuer record -> Controller result: badge reference
Controller result -> Manifest decision: session reference
```

The diagram links decisions for correlation. The service relies on the controller's authentication result and makes its own access decision.

### Rehearse a bounded finding

For Bo, combine A5 and A6 using issuer plus certificate reference. His renewal worked for the observed session and the application kept his release action restricted. This supports defined business continuity for one user and one session. A7 describes delivery scope at Harbor.

**Exercise A.** For Iona, write one sentence with a cutoff time, one evidence reference and one unresolved question. Then name a record that would let you move her status from “waiting” to “issued for the approved purpose.” Explain what you would ask the monitoring owner about A7 so the next shift can judge the central feed.

Next [read the issuance rules](#templates). For CA event meanings and audit coverage, see [Microsoft Learn on CA audit policy](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/plan/security-best-practices/advanced-audit-policy-configuration) and [Microsoft Learn on CA roles and audit evidence](https://learn.microsoft.com/en-us/windows-server/identity/ad-cs/secure-delegate-audit-certification-authority).
