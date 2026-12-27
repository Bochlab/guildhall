## Configuration review record

In **Notebook**, choose **Add this Sheet to notes** to keep the template with your evidence.

One record per finding makes its scope easy to review.

| Field | Record |
| --- | --- |
| Business need | Who needs to do what, where, and why |
| Expected scope | Object or service, operation, eligible identities |
| Source | Exhibit ID, owner, time, and capture context |
| Observed authority | Principal, relevant allow or deny, and inherited or direct scope |
| Uncertainty | Missing condition and the evidence that could resolve it |
| Proposed decision | Narrowest approved scope, accountable owner, and review date |
| Verification | Expected success and expected refusal, each tied to a target and a record |

## Match the question to the artifact

| Area | Look for |
| --- | --- |
| Group Policy | Link, GPO section, user or computer, filters, link order, Enforced, Block Inheritance, loopback, and Results |
| Delegated administration | Effective rights on the exact directory object, operation, target class, and inheritance |
| Service delegation | Front end, back end and account scope, accountable resource owner, and user identity in the decision |
| Forest trust | Trusting side, account side, host authentication scope, and resource permission |
| Certificate trust | Presented chain, expected name and purpose, expiration, fresh status, and client decision |
| Certificate issuance | Issuer list, enrollment and editing rights, identity source, purposes, and issuance records |
| Independence | Effective group memberships, ability to edit, approval record, and who reviews the outcome |

## Before giving a decision

- [ ] Separate the approved design, a prediction, and an observed result.
- [ ] Identify the request that should still succeed.
- [ ] Identify an out-of-scope request and the gate expected to refuse it.
- [ ] Link each claim to an exhibit and mark each unverified dependency.
