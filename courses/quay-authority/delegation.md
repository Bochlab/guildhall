## Match delegation to a request

Allow six minutes. Rate Board displays a public tariff. Manifest Desk must carry Mina's identity through to Manifest SQL. Their service owners have different reasons for connecting to a back end.

A service can connect under its own identity where that matches the business rule. Kerberos delegation serves a different requirement. It permits a front end to use a caller's identity at another service. The back end still makes an authorization decision. A service principal name identifies a Kerberos service, and the service account and its approved host are part of the boundary. Record where delegation is approved and who can change that record.

| Model | What the defender reviews |
| --- | --- |
| Unconstrained | The service's delegation trust lacks a target-service list. Remove this broad authority from a non-controller service when its task can run under its own identity. |
| Traditional constrained, Kerberos only | The front-end account carries a target list. Confirm that the workload uses an inbound Kerberos context and needs each listed back-end service. |
| Traditional constrained with protocol transition | The front end can present Kerberos to the approved back end following a supported non-Kerberos inbound sign-in. Review how the application verifies callers and why transition is still needed. |
| Resource-based constrained delegation | The resource account carries the permitted front ends. Review who can change that target-side descriptor as well as its approved entries. Assess protocol transition and authorization at the resource independently of the traditional front-end flag. |

```diagram
alt: The clerk signs in to Manifest Desk. It presents the clerk’s delegated identity to Manifest SQL, which decides whether that clerk may read the Sailings view.
Clerk -> Manifest Desk: authenticates
Manifest Desk -> Manifest SQL: presents caller identity
Manifest SQL -> Sailings view: authorizes read
```

Microsoft documents that resource-based constrained delegation can allow protocol transition without the traditional front-end flag. When the back-end design uses Windows authorization decisions that distinguish service-asserted and authentication-authority-asserted identities, review that policy with the resource owner. Keep privileged identities out of routine delegated paths and review protections for accounts designated as sensitive and unable to be delegated. Include the normal clerk workflow when evaluating those protections.

### Compare the approvals

For S1–S4 write a disposition and identify the owner of each allowlist or trust setting. For S3, specify the single missing workload fact that changes whether you would retain transition in a time-limited exception. For S4, explain why a successful ArchiveRefresh receipt gives no verdict on Archive Intake. End with an allowed caller and a refused caller or destination for each surviving delegation.

Read [Microsoft's Windows Server Kerberos delegation overview](https://learn.microsoft.com/en-us/windows-server/security/kerberos/kerberos-constrained-delegation-overview) and [Microsoft's account posture guidance](https://learn.microsoft.com/en-us/defender-for-identity/security-assessment-unconstrained-kerberos). Then [decide who joins a device](#join).
