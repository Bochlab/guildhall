## Trace the morning batch

Allow six minutes to read and 15 minutes for the evidence table. Academy Web says “The portal is healthy.” That could describe the browser response, the portal’s data source or the process that publishes the archive. Give the duty manager a statement that says exactly which operation worked.

```diagram
alt: Noor, the dispatcher, views the Academy board. The board and scheduled publisher use separate service identities to read the roster database. The publisher updates the archive copy.
Operator dispatcher -> Academy board: views roster
Academy board -> Roster database: service read
Scheduled publisher -> Roster database: separate service read
Scheduled publisher -> Archive copy: updates copy
```

The board and publisher are separate workloads on `web` in the fictional case. They both ask `sql` for roster data. The requested write is a separate decision on `share`.

### Follow the identity that acted

Authentication establishes the identity a system recognized. Authorization evaluates the requested operation against that system’s rules. IIS runs application code in a **worker process**. Its identity can differ from the user whose request the portal handled. A **principal** is an identity, such as a person, group, computer or service, that can be evaluated by an access decision.

In a separate academy example, a canteen display admits Rowan, who is allowed to view meal slots. The booking database records a successful view read under the display’s service identity. That record answers who read the booking data at the database. To show Rowan saw the correct data, correlate it with the authorized portal response and the body’s batch field. To establish any direct database entitlement for Rowan, you would need separate evidence from the database owner.

In SQL Server, a **login** can identify a connection to the server. The login in this case maps to a **database user**, whose database role can authorize operations. A successful view read establishes effective access to that view for that request. A table update is a different operation on a different object.

### Separate the rows

Use [E1–E5](#records). Make one row for each decision below. Record the principal as seen by the enforcing system, the target and action, the result, the evidence reference and the owner who can attest to it.

1. Noor views the portal roster.
2. The board reads the view for `R-12`.
3. The publisher reads the view for `P-42`.
4. The publisher writes the archive copy for `P-42`. Give the share and file decisions separate cells.
5. The reviewer reads the copy for `P-42`.

> [!TIP]
> Pair observations by their request or job reference. When an artifact could have been produced earlier, carry its batch identifier into the table as well.

Now write two sentences independently. State the last successful operation in the publisher’s run before the refusal and the first unsuccessful operation. Then mark whether the two matching row counts can settle the release decision. Put the answer into [a handoff](#handoff).

Further reading on process identities and database permissions. [Microsoft Learn on IIS identities](https://learn.microsoft.com/en-us/troubleshoot/iis/understanding-identities) · [Microsoft Learn on Database Engine permissions](https://learn.microsoft.com/en-us/sql/relational-databases/security/authentication-access/getting-started-with-database-engine-permissions?view=sql-server-ver15).
