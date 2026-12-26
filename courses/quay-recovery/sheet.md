## Review a recovery decision

In **Notebook**, choose **Add this Sheet to notes** to keep the template with your evidence.

| Question | Evidence to ask for |
| --- | --- |
| Who can change membership? | Owner's approval, the named delegated operator and the scope of delegation |
| Which identity can do the job? | Business role and minimum rights. For a group managed service account (gMSA), also confirm the approved computers that can retrieve its password. |
| Who can recover one device? | Windows Local Administrator Password Solution (LAPS) backup and authorized retrieval, denied retrieval for ordinary staff and rotation evidence |
| What did the policy reach? | Group Policy Object (GPO) scope, baseline comparison, resultant policy and workload tests for pilot and comparison machines |
| Which audit event fits the decision? | Security 4728 adds a member to a global security group, 4729 removes one, and 4725 disables a user account |
| Can dispatch reopen? | Fresh positive and denied access tests, current directory state, reconciled audit records and service owner's acceptance |

## Before sign-off

- [ ] Capture the affected identity, group, system, time window, authorized change and before state.
- [ ] Record the after state. Look for other entitlement paths and consider earlier sessions.
- [ ] Verify the editor can write. Verify the reader can read and is denied a write.
- [ ] Match the event to the actor, object and time in the approval. Check source and collector coverage.
- [ ] Record the recovery time and data gap against the recovery time objective (RTO) and recovery point objective (RPO).
- [ ] Document any hold or exception, who owns it and what test will close it.
