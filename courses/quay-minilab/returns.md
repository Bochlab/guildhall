## Read the two verification returns

At 06:36 the service owner reports a successful test. The kiosk is physically closed to passengers and still staffed. Should the shift lead release it now, or wait for another owner?

### After the network work

| Exhibit | Source and time | Extract |
| --- | --- | --- |
| V1 | Network desk and directory owner, 06:31–06:33 | Uplink repaired. `ws` discovers and reaches `dc` on the expected domain path. The member-computer secure-channel check to `dc` passes. |
| V2 | Endpoint and Ticket Desk records, 06:34–06:36 | Fresh Ivo session on `ws`, domain account, 4624 type 2. Successful `dc` 4768 for Ivo from `ws` within the same supervised attempt. The ticket fixture read returns current marker `TIDE-7`. Supervisor-only fixture authorization is denied, with no change. |
| V3 | Endpoint computer result, 06:36 | `ws`, latest result 06:35. Staff Desks, Office Continuity, cache limit 2. |

Record what is restored, what control remains open and who owns it. Keep V1's timestamp with any statement about trust. The original timeout and the later passing check describe different windows.

### After the approved policy correction

The endpoint and directory owner receives approval at 06:38 to place `ws` in Ticket Kiosks. The approved backout is to keep the kiosk in maintenance and have that same owner restore its recorded pre-change placement if the change disrupts connected service. The shift lead would retain staffed fallback pending review. No backout was invoked.

| Exhibit | Source and time | Extract |
| --- | --- | --- |
| V4 | Directory and endpoint reports, 06:44 | `ws` is in Ticket Kiosks. Computer scope, last successful processing 06:43, Kiosk Baseline, cache limit 0. |
| V5 | Authorized verification sheet, 06:48 | Closed test window, same `ws`. Controller path confirmed unavailable during the planned isolation. Mina, previously observed in K6, attempts one fresh domain sign-in and receives no desktop. The normal path is restored at the end of the check. |
| V6 | Joint verification sheet, 06:52 | `ws` again reaches `dc`, and the member channel passes. Mina's fresh `ws` domain session has type 2 and a matching successful controller 4768 in the same test window. Ticket Desk returns current marker `TIDE-8` for the authorized training read. The supervisor-only fixture action is denied with no fixture change. |

Make a recommendation for 06:52. Cite at least one result from each owner group. Say whose decision releases the kiosk and what would trigger a return to the staffed window. In a separate line, describe what V5's observable outcome establishes about offline access. Then [make the release decision](#release-check).
