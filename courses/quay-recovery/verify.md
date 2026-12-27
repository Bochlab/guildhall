## Verify both sides of the repair

Dispatch is ready to open the next manifest. The fictional rehearsal ticket authorizes removing the direct `relief.temp` membership from `ManifestEditors` and, after a dependency review, disabling the retired account. `lead.park` must still be able to edit. What would earn your sign-off?

### Use three kinds of proof

**Directory state.** Compare before and after on the correct domain controller (DC), then check replication where there are relevant replicas. Confirm the exact group and member by SID. Check direct membership and any other effective paths through nested memberships or direct resource grants. Treat membership removal, account disablement and account deletion as distinct decisions. Retirement begins with ownership and dependency review, including scheduled jobs and known sessions. The approved disabled state can preserve the identity record while the owner monitors for dependencies during the retention period.

**Effective access.** Directory changes can leave earlier access tokens, Kerberos tickets or open Server Message Block (SMB) sessions in use for a time. Check and, when authorized, end affected sessions in coordination with dispatch. Use a fresh connection to the normal share and a sample manifest for representative tests.

| Identity or path | Expected evidence |
| --- | --- |
| `lead.park` | Fresh authorized write through the normal path on `castelblack` |
| Mina | Read succeeds and write is denied in a fresh session |
| `relief.temp` | Removed edit path in directory and resource evidence. If tested while still enabled under the approved plan, a fresh write is denied. Once disabled, a fresh online sign-in fails. |

**Audit trail.** Reconcile the 4729 and, if disablement was authorized and performed, the 4725 with the approved actor, subject of the change and time window. Check local and collected evidence. Record gaps and unexpected changes for follow-up. A denied sign-in for the disabled account establishes an authentication result. Prove removal of its edit entitlement separately from group and resource evidence. An inability to write because the network path is down tells you little about authorization.

### Read the handover

In this fictional handover, the correct 4729 and 4725 appear on the processing controller. The current directory roster includes `lead.park` and excludes `relief.temp`. Mina reads and receives an access denial on write. The approval desk reports that `lead.park` opened the sample but nobody attempted to save it.

Write what you can sign off now, what is still missing, and one possible cause to check if the lead's write fails. Include a different conclusion if the old `relief.temp` session still has a file open. Keep the findings narrow enough for the next team to reproduce.

Further reading on connections and access checks. [Windows access control](https://learn.microsoft.com/en-us/windows/security/identity-protection/access-control/access-control) and [Windows authentication architecture](https://learn.microsoft.com/en-us/windows-server/security/windows-authentication/windows-authentication-architecture)
