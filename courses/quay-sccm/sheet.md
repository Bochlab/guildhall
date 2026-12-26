## Fleet maintenance review

In **Notebook**, choose **Add this Sheet to notes** to keep the template with your evidence.

Return to [the request exhibits](#packet) or [the schedule and pilot exhibits](#pilot) for evidence.

| Term | Look for |
| --- | --- |
| Security role | Permissions on the object types the action uses |
| Security scope | Assigned instances of securable objects, such as an update group |
| Assigned collection | Devices the relevant grant can manage |
| Target membership | Members in an evaluated export for the right collection and time |
| Maintenance window | Eligible client time across relevant device collections |
| Deadline behavior | Separate policy for install and restart outside defined windows |
| Pilot clearance | Per-device update and restart evidence plus a dispatch functional test |

### Record the evidence

| Test | Evidence to bring |
| --- | --- |
| Authority | Principal, applicable role, scope, collection, allowed and denied actions |
| Target | Deployment and group IDs, limit, candidate rules, exclusions, evaluated members |
| Timing | All applicable windows and types, effective deadline, overrides, runtime, restart, functional check |
| Client | Device, deployment, update, latest confirmed stage, UTC timestamp and source |
| Service | Approved interruption, return to duty, supervisor, verification and stop condition |

- [ ] Identify the decision, owner and next review time.
- [ ] Reconcile the observed target to the approved roster.
- [ ] Reserve time for restart and the service test before handback.
- [ ] Check outstanding client and dispatch evidence before expansion.
