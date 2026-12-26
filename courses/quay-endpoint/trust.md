## Authorize the report across forests

Allow six minutes. The partner asks to extend report review to another user with the same group display name. Where should directory and resource owners look before approving access?

```diagram
alt: The partner identity must pass the named computer’s authentication check. The report requires a read-only grant. Check the separate database mapping to determine the remote role.
Partner identity -> Authentication gate: named computer
Authentication gate -> Report permissions: allow read only
Report permissions -> Database mapping: check remote role
```

GOAD’s root and child domains share an Active Directory forest. Treat their privileged administration as part of the same security boundary. A distinct partner forest is a separate administration boundary. Kerberos can use referrals between realms to reach a service. A cross-forest trust permits authentication in the authorized direction, and the service still evaluates resource permissions. Selective authentication narrows the computers where partner identities may authenticate. Verify the named computers and explicit authentication grants independently of file, application or database permissions. [Microsoft trust concepts](https://learn.microsoft.com/en-us/entra/identity/domain-services/concepts-forest-trust) · [Microsoft selective authentication](https://learn.microsoft.com/en-us/dotnet/api/system.directoryservices.activedirectory.forest.getselectiveauthenticationstatus)

A security identifier (SID) identifies a principal. SID history can preserve old access during a managed migration with a retirement date. SID filtering checks authorization data at trust boundaries according to trust type. Compare foreign group membership, stable IDs and resource grants with the approval. Keep partner administrator accounts and credentials distinct even where roles have similar names. Review delegation narrowly for the required service and keep full ticket-granting ticket (TGT) delegation across forests blocked. Verify effective settings and expiry on any exception. [Microsoft SID filtering](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-pac/55fc19f2-55ba-4251-8a6a-103dd7c66280) · [Microsoft cross-trust TGT delegation](https://support.microsoft.com/en-us/servicing/os/windows-server/2019/08/updates-to-tgt-delegation-across-incoming-trusts-in-windows-server)

A Structured Query Language (SQL) linked server can use a separate mapped login downstream. Review its effective role and the link's scope with the database owner. A report receipt proves the application produced a report. T4 still leaves open whether the database grants more than the agreed read. [Microsoft linked server security mappings](https://learn.microsoft.com/en-us/sql/relational-databases/linked-servers/create-linked-servers-sql-server-database-engine)

Use T1–T5 to draft three test receipts in **Notes**: approved read, denied write, and blocked authentication for a partner identity outside scope. Assign each to the owner of the enforcing gate. Independently state what you would conclude if a stable ID showed the retired migration group in T3 was a distinct principal. Go to the [trust decision](#trust-check).
