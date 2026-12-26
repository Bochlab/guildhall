## Work a call with a partner

Take 19 minutes for the exchange. First, decide individually for four minutes. Then one person takes the endpoint and directory role and one takes the help desk role. Spend six minutes comparing the renamed case to North Quay, then six on the near miss. Use the last three to write one sentence about the observation that changed the handoff. If studying alone, make the decisions before writing the reply from each role.

Compare relationships in a consistent order. Find the computer object and its effective policy, the controller path and machine authentication, the user's sign-in context, then the application decision. Make a mapping from each named actor and report to its job. Use an outcome that would change your action to test whether the relationship stayed the same.

### Renamed call at Marsh Gate

| Exhibit | Supplied fact |
| --- | --- |
| M1 | The Dock Pass booth uses `booth.marsh.example`, joined to `marsh.example`. Controller `beacon.marsh.example` serves the domain. The booth's approved OU is Gate Terminals. Gate Baseline requires cache limit 0. The computer remains in Office Stations with Office Readiness applied, limit 2. |
| M2 | A booth uplink fault prevents controller discovery and reachability. Returning agent Rhea starts a domain session on the booth with 4624 type 11. First-use relief agent Kit receives a domain-unavailable message. The panel only shows a saved vessel list. The staffed counter is available. |
| M3 | After uplink repair, the booth reaches Beacon and its member-computer secure-channel check passes. Kit completes a fresh, corroborated connected domain sign-in. The training vessel lookup succeeds and an approval-only fixture action is denied. The computer policy still reports Office Readiness at limit 2. |

Give Lian's equivalent at Marsh Gate a two-sentence handoff. Map at least four roles or relationships back to North Quay. Decide which team must act next and which result would allow the shift lead to reconsider. Include the counter fallback.

### Near miss at Marsh Gate

Use M1 and M2 unchanged. Replace the entire post-repair exhibit M3 with N3.

| Exhibit | Supplied fact |
| --- | --- |
| N3 | After uplink repair, the booth discovers and reaches Beacon on the expected path. A supervised member-computer channel check receives an explicit machine-authentication rejection from Beacon. Beacon's matching record names the booth computer account. Kit's fresh domain attempt produces no session. The training app check is deferred because there is no fresh clerk session. Cached sign-in policy still reports Office Readiness at limit 2. |

Circle the relationship that changed. State the strongest supported claim about device trust and one plausible inference the exhibits leave open. Name the first technical owner and the two verification results you would require before relying on an application test. Decide whether the policy correction remains open. Keep the same limit on help desk authority.

Save both decisions for the [independent handoff](#write-handoff).
