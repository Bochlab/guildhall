## Give the service its own identity

The manifest publisher runs unattended and deposits an export in one folder. Operations wants a second publisher host for shift handover. The existing job uses the departing operator's domain account. Changing that person's password could stop delivery while the ferry is loading. Which identity would you choose for the job?

A **service account** is the identity a service uses to start and request resources. Inventory the service owner, startup and failover hosts, how the workload signs in, file and share rights, directory or database dependencies, the restart window, and evidence of use. Check scheduled tasks, Windows services and application pools. An account called “temporary” still warrants a dependency check.

### Decide what the account needs to do

| Need | Candidate | What to verify |
| --- | --- | --- |
| One host and local resources | A supported virtual service account | Local rights, including the exact files the service needs. For network access a virtual account uses the host's computer identity. |
| One host and a distinct managed domain identity | A standalone managed service account (sMSA) | Service support and the host binding. |
| Several hosts share one service identity | A group managed service account (gMSA) | Workload support, authorized hosts, network and service permissions. |
| Application requires a conventional domain account | A dedicated account with a documented exception | Vaulted secret, named owner, tested rotation and a date to reassess. |

For a supported two-host publisher, inventory the current dependencies, then pilot a gMSA. Active Directory manages the password through the **Key Distribution Service** (KDS). Only authorized principals, normally a small group of the approved computer accounts, should be able to retrieve the managed password. Check the relevant operating system and functional levels, presence and replication of a ready KDS root key, and that the service supports gMSAs. When clients use Kerberos to reach the service, check the **service principal name** (SPN), the directory name that identifies the service. It needs to identify the intended account without a conflicting registration.

The host retrieval group answers “where may the account run?” Give the service its own narrow resource grants and any required service or batch logon right. Keep ordinary interactive sign-in off the service account's approved use. Rotation reduces password administration and leaves the account's resource grants in force.

Before retiring the old identity, demonstrate startup, a complete publish, restart and handover. Check a denial outside the intended folder, then monitor scheduled runs and record the rollback owner and trigger. Now suppose a report reader runs on one host and only reads local files. Pick an identity, one minimum grant and two tests. Explain what would change if it later needed a distinct domain identity.

Further reading. [Manage group managed service accounts](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/manage/group-managed-service-accounts/group-managed-service-accounts/manage-group-managed-service-accounts)
