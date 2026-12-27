## Release the archive for one group

After reviewing the partner design, the ferry operator receives a configuration extract and three rehearsal results. The operator wants to celebrate a successful read and close the review. What would convince you that the arrangement also preserves the approved boundary?

Allow five minutes. Use the approved scope in [the partner proposal](#forest-trust) as the baseline.

## Separate three decisions

| Question | Ask for this evidence |
| --- | --- |
| Who may change a rule? | A directory object's permissions or a scoped administrative grant |
| Whose identity reaches the service? | The forest direction and host authentication scope, or a service delegation record for a front end acting for a user |
| What may that identity do? | The service's decision and the resource permissions for the requested operation |

The trust for the archive has one job. It supplies a way for Essos to accept identities from the Seven Kingdoms forest. Approved schedulers use their own identities. This exhibit has no front end acting for users. Issuing an approval to a directory administrator to manage an object is a separate operation again. An organizational unit can make the directory right narrower. The archive's file permissions still need their own owner.

### Exhibit T2

The extract shows the one-way direction and selective authentication from T1, with no extra grants. The account summaries below reflect current membership. File permission evidence is available for the sailing archive. No rehearsal supplied evidence for any other host.

| Synthetic rehearsal | Result |
| --- | --- |
| Approved scheduler reads archive through `braavos` | Allowed |
| Same scheduler writes to the archive | Denied by archive |
| North clerk outside Crossing Schedulers reads archive | Denied at host authentication |

The scheduler's allowed read and denied write test two operations for the same identity. The clerk's denied result tests another identity at an earlier gate. These records support the intended narrow workflow on `braavos` for the tested accounts. The owner would need broader evidence to make a claim about every server or identity.

In a guided review, write the scope of the two negative tests. Include the identity, operation, and gate that made each decision.

Now imagine the third result says “read allowed.” Keep the first two results. Draft a three-sentence handover. In the first sentence state the discrepancy. In the second name the two evidence sets you would request to separate a stale membership assumption from a scope error. In the third give an expected allow and denial to check in the owner's follow-up rehearsal. A successful read alone cannot tell you which configuration decision drifted.

Continue to [the boundary decisions](#trust-check). See [Microsoft Learn's forest trust explanation](https://learn.microsoft.com/en-us/entra/identity/domain-services/concepts-forest-trust) for direction and paths. This reading uses managed-domain examples, so focus on the general trust principles.
