## From Windows to the responder

A **channel** is a named log such as Security. An **agent** forwards selected records. A **manager** evaluates rules. **Correlation** links observations of the same change.

| Compare | Evidence to preserve |
| --- | --- |
| Log history | Computer, channel and uninterrupted collection period |
| Occurrence | Record number, event ID and source time |
| Objects | Member SID and target group SID |
| Global group | 4728 adds a member. 4729 removes one. |
| Manager | Original event reference, rule and alert timestamp with offset |
| Response | A linked, dated acknowledgement from the responsible desk |

## Three different clocks

- **Membership duration** uses removal time minus addition time on the controller.
- **Observed alert delay** uses alert time minus source time for one matched record. Check clock agreement and offsets before interpreting it.
- **Response time** uses the acknowledgement and the start event named by the service agreement.

## Before signing

- [ ] Do the log, time, member and group agree?
- [ ] Have you separated the actor from the affected account?
- [ ] Does each timestamp belong to the stage you are assessing?
- [ ] Could a healthy agent still omit that channel?
- [ ] What evidence would change your decision?

Keep local identifiers inside the Range. Use the two evidence files and **Submit** in Guildhall. This Sheet is for revision.
