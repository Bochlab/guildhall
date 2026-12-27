## The green light on the wrong test

The second class wants to use three additional machines. The booking clerk has a startup receipt for each one. Before accepting the room, decide which student can use which service and what should happen when their shift ends. Allow five minutes. Use the distinction between sign-in and permission from the authentication Course.

A **provider configuration** requests a machine. An **installer** gives it software and settings. An **acceptance test** compares observed behavior with the owner's rule. A receipt for an earlier step can be genuine even when the next step fails.

> [!NOTE]
> This is optional practice with fictional records. The names come from the [GOAD extension inventory](https://github.com/Orange-Cyberdefense/GOAD/tree/74af01eb9916e524557b3e73f390cb670f403ea1/extensions). These records describe a proposed classroom build. No installation or live connection is required.

## Read one decision together

Apache Guacamole is a gateway that can place a remote desktop in a browser. Rowan has one seat, Desk A. Policy permits a new session there, refuses Desk B and requires the session on A to end when the seat is returned.

| Record | Observed behavior |
| --- | --- |
| G1 | Rowan opened Desk A. The gateway refused a request for Desk B. |
| G2 | At 09:05 the clerk closed the browser tab and returned the seat. |
| G3 | At 09:07 the gateway custodian found the same session active on A. |

The two desk decisions match the rule. The handover fails. Closing the tab removed one view of the desktop. G3 tells us what happened to the session. Hold reuse until the custodian can demonstrate termination and a clean session for the next learner. Compare the [Guacamole user guide](https://guacamole.apache.org/doc/gug/using-guacamole.html) with the local handover rule.

## Make two narrower decisions

| Extension | Owner's rule | Supplied observations |
| --- | --- | --- |
| lx01 · Linux member | A dispatcher may open a fresh session. A visitor must be refused by the access rule. | L1 records a successful directory join. L2 records a fresh dispatcher session. L3 records a visitor request that timed out before a decision. |
| ws01 · Windows workstation | The trainee may read the timetable but cannot change it. | W1 shows the intended policy in a report. W2 records a fresh trainee read. W3 records a saved trainee change to the same test file in that session. |

Which host contradicts a rule? Which host still needs a decision from the access service? If you chose to accept both because the intended settings are present, reread the last observation on each row. A timeout leaves the result unknown. A saved change is affirmative evidence.

Now [follow a message and its copies](#extension-delivery).
