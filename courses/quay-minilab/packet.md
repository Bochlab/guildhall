## Take the 06:20 incident call

North Quay has 35 minutes before the next boarding decision. Build a four-line evidence brief for help desk lead Lian. Preserve record IDs, target, local time and scope. The records below are simplified extracts. Times share a clock. The service record labels are specific to this fictional operator.

### Before the first attempt

| Exhibit | Source and time | Extract |
| --- | --- | --- |
| K1 | Approved kiosk rule, on file | Public-facing ticket work uses the Ticket Kiosks computer OU. Kiosk Baseline sets the cached interactive logon limit to 0. The staffed window can take over when Ticket Desk is unavailable. |
| K2 | Setup ticket and directory snapshot, 06:05 | `ws` moved physically from the staff office yesterday. The setup ticket covers the physical move. The workstation object remains in Staff Desks, which has the Office Continuity GPO. Both GPOs are enabled. |
| K3 | Policy report on `ws`, 06:06 | Computer scope, last successful processing 06:04, source Office Continuity, cache limit 2. A separate report shows ordinary user settings for Mina. |
| K4 | Shift roster and supervised staging note, 06:08 | Standard ticket clerk assignments for Mina and Ivo. Mina completed a connected domain sign-in on `ws` during staging. Ivo has never signed in on `ws`. |

### What happened at the kiosk

| Exhibit | Source and time | Extract |
| --- | --- | --- |
| K5 | Endpoint and network desk, 06:12–06:19 | Kiosk-side discovery and reachability checks to `dc` time out. The network desk isolates a local uplink fault at the kiosk. A facilities status board shows the controller is healthy from the back office. No connected channel check ran from `ws` in this window. |
| K6 | Windows Security log on `ws`, 06:14 | 4624, logon type 11, new session for Mina's domain account. |
| K7 | Supervised attempt note, 06:16 | Ivo uses his own domain account at the same kiosk and receives a domain-unavailable message. The attempt produces no desktop. |
| K8 | Ticket Desk panel and service record, 06:17 | Panel shows yesterday's saved list. Mina's request for the current training sailing times out. The report records no service authorization decision for that request. |
| K9 | Supervisor message, 06:20 | “Controller is green and Mina is in. Can we reset Ivo's password and reopen?” |

## Separate four questions

Begin with K1, K2 and K3. Write one line that predicts the approved behavior and describes the behavior the workstation policy currently allows. Then use K4–K7 to explain how Mina and Ivo can get different results on the same workstation. Which piece of evidence establishes that Mina used the cache?

Write a third line about device trust at 06:20. Give one observation that would distinguish an unreachable controller from a responding controller that rejects the computer. Then use K8 to answer the reopening question. Identify one action Lian can take for the queue while the technical owners investigate.

> [!TIP]
> A symptom becomes an incident statement when you give its source and time. “Device trust failed” is a stronger claim than a discovery timeout.

Bring your brief to [triage the kiosk](#triage-check).
