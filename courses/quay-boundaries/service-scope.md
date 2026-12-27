## Keep the reader's identity at the records service

Dispatch is testing a new portal. Mina signs in and asks to see the manifest. The portal team proposes one broad service account permission so every request will work. The records owner needs each request to be evaluated under the clerk's identity, with Mina still limited to reading. Which configuration belongs in the review?

Allow five minutes. Recall how a Kerberos service ticket identifies the service a user is contacting.

## Trace two service requests

The portal is the **front end** that receives Mina's web request. The records service on `castelblack` is the **back end** that checks access to the manifest. If the portal uses its own identity at the second step, the records service sees the portal's rights. With approved Kerberos **service delegation**, a front end can ask the directory's Key Distribution Center (KDC) for a back-end service ticket on an eligible user's behalf. The back end still applies its permissions to the resulting user context.

```diagram
alt: Mina makes a request to the portal. An approved delegated request at the records service carries Mina's identity so the records service can apply her read-only permissions.
Mina -> Dispatch Portal: user request
Dispatch Portal -> Records service: delegated identity
```

The first arrow is Mina's request. The second is contact by the portal acting for Mina. The diagram shows who the records service should evaluate.

| Delegation model | Who specifies the scope |
| --- | --- |
| Unconstrained | The configuration gives the front end broad authority to act for eligible users at services beyond a named destination list |
| Constrained | A list associated with the front-end identity identifies which back-end services it may reach on a user's behalf |
| Resource-based constrained | The owner of the back-end account controls which front-end identities may act for users to services on that account |

This review needs a single authorized portal identity and one records service. When reading a resource-based proposal, confirm which services share the back-end account. Account scope may cover several services. In the supplied design the records service has its own identity, a named owner, and no other services on that account.

### Exhibit D2

The approved flow says “Dispatch Portal to Records service, per-clerk decisions.” The owner can provide an authorization summary for both services. The portal's account has no direct manifest permission in this design.

As a worked example, Mina can open a sailing record through the portal if delegation works and the records service recognizes her expected read permission. A proposed configuration that routes all requests using the portal's own account would require different permissions and would lose this back-end distinction between Mina and an approved editor.

For a guided comparison, say where an administrator reviews the target list in front-end constrained delegation. Then review a different proposal. It names Dispatch Portal and a second front end called Reports Preview on the records account. The business approval only names Dispatch Portal. In two sentences identify the unsupported scope, the record the owner should compare, and one allowed and one denied outcome you would expect to see in supplied validation reports.

Read [Microsoft's Kerberos constrained delegation overview](https://learn.microsoft.com/en-us/windows-server/security/kerberos/kerberos-constrained-delegation-overview). Focus on who manages the configuration when the resource owner sets it.
