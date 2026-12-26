## Kiosk decision reference

Use this optional sheet when reading an incident packet. The unit's Print action produces a paper copy.

| Term | What to look for |
| --- | --- |
| Computer scope | Policy result for the kiosk itself, with processing time and winning setting |
| CachedInteractive | Workstation 4624 type 11, showing local use of previously cached domain sign-in information |
| Connected interactive | A fresh interactive domain session and corroborating controller evidence from the same test |
| Secure channel | An authenticated domain relationship for the computer account |
| Authorization | The service's decision about the requested action in the named role |
| Fixture | A known training record with a current marker and an expected result |

## Match the question to an owner

| Question | Owner |
| --- | --- |
| Does the kiosk reach the expected controller? | Network desk |
| Does the controller accept the workstation and did device policy take effect? | Endpoint and directory owner |
| Can the clerk read current data and are supervisor actions restricted? | Ticket Desk owner |
| When can the kiosk reopen and where do passengers go meanwhile? | Shift lead |

## Check the decision before handoff

- [ ] Identify the exact workstation, identity, attempt window and action.
- [ ] Compare the approved workstation policy with a current computer-scope result.
- [ ] Label cached or connected sign-in, and qualify device trust by test time and path.
- [ ] Use the same returning account for a controlled offline comparison.
- [ ] Confirm the restored connected path, current fixture and expected action denial.
- [ ] Name the next owner, the condition for release and the staffed fallback.

Return to the [incident packet](#read-packet), [verification plan](#plan-verification) or [handoff](#write-handoff).
