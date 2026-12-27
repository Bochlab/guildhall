## Approve one archive relationship

Allow five minutes. ArchiveRefresh has returned a count. Finance asks whether that confirms ArchiveRoute is safe for the whole local instance. Which local callers and remote permissions did the receipt actually cover?

A linked server defines a database connection from a local instance to a remote data source. Its mapping determines the identity used on the far side. The remote instance authorizes that identity's operations. Review the explicit mappings, the handling of unmapped callers and the remote grants together. Review data access and RPC Out separately. A read-only requirement can still need data access while lacking a requirement for outbound procedure calls.

```diagram
alt: ArchiveRoute explicitly maps ArchiveRefresh to VoyageSummary. The remote instance lets VoyageSummary read the Summary view. Callers without an explicit mapping depend on ArchiveRoute’s default decision.
ArchiveRefresh -> ArchiveRoute -> VoyageSummary: explicit mapping
VoyageSummary -> Summary view: remote read grant
Unmapped caller -> ArchiveRoute: default decision
```

Transport Layer Security (TLS) encryption and peer identity validation answer different questions. A connection can be encrypted without sufficient evidence that the intended peer was verified. Record the provider and version, destination identity, certificate acceptance evidence and applicable encryption requirements. This is the transport review, separate from which login the remote service observes.

### Prepare the archive acceptance note

From Q4–Q5, write four settings or grant decisions with the named owner on each side. Include the explicit mapping, the default behavior, the remote grant and RPC Out. Add a fifth decision for the peer verification record. Require an approved summary read with both principals identified, a refused unmapped caller, and evidence of denied writes and unneeded remote procedure execution. Separate an authorization refusal from a connection failure by asking which stage produced each result.

Read [Microsoft's linked-server configuration and security guidance](https://learn.microsoft.com/en-us/sql/relational-databases/linked-servers/create-linked-servers-sql-server-database-engine). Try [the archive decision](#data-check).
