## A name that reaches the right server

Noor opens the manifest through `castelblack.north.sevenkingdoms.local`. A shorter name on an old desk card reaches the same computer, but the controller cannot issue a ticket for the service name that client requested. Why can both observations be true?

## Match the name to a service identity

A client builds a **service principal name** (SPN) for the requested service. For SMB, the service class is typically `cifs`, a name carried over from Common Internet File System. In the worked example, the desired identity is `cifs/castelblack.north.sevenkingdoms.local`.

```diagram
alt: The client forms a service principal name from the service class and host in the request. The controller looks up the associated account. The file service needs the matching account key to open the ticket.
Path name -> Requested SPN: class + host
Requested SPN -> Service account: directory lookup
Service account -> File service: matching key
```

DNS routes the client to a host. The KDC uses the SPN to pick the account that represents the service and protect the ticket for it. Each requested SPN must identify a single account in the forest. A host can have several SPNs for distinct services or approved names. Windows can resolve common service classes through the computer account’s `HOST` SPN when the specific SPN is absent. A separate application identity must have the SPNs that clients use for that application.

| Provided record | Known path | Alias on the old card |
| --- | --- | --- |
| Host resolution | Reaches `castelblack` | Reaches `castelblack` |
| KDC result | Service ticket issued for the requested SPN | Requested service principal unknown |
| File service | Kerberos exchange accepted | No Kerberos exchange recorded for this attempt |

The alias evidence points first to name-to-account resolution at the KDC. Both names resolved to the same host. Neither grants any file rights on its own. An ambiguous SPN can also stop ticket issuance. If issuance succeeds but the service cannot open the ticket, compare the identity that received the ticket with the one the service actually uses.

## Pick the identity a workload needs

A service account is the identity Windows uses to start and run a workload. A dedicated identity lets staff grant access narrowly and trace actions to the service. The built-in file service on a domain member commonly uses the computer identity for Kerberos. `LocalSystem` has extensive rights on its own host and presents the computer identity remotely. `NetworkService` has fewer local rights and also presents the computer identity remotely. `LocalService` has few local rights and presents anonymous credentials on the network.

A standalone managed service account (sMSA) can serve a supported workload on one host. A group managed service account (gMSA) can provide one domain identity to a workload across authorized hosts, with Windows managing its password. Use only the hosts and resource permissions the workload needs. The application owner still needs to confirm support and which service names clients use.

Independently, sketch an identity for a supported two-host timetable processor that must read one published share. State what proves that either host is authorized to use the identity and what separate evidence proves it can read the share. Then [compare the two directory clients](#protocols).

Compare Microsoft’s distinction between the name clients request and the account used to run the service. [Service principal names](https://learn.microsoft.com/en-us/windows/win32/ad/service-principal-names), [Windows service accounts](https://learn.microsoft.com/en-us/windows/security/identity-protection/access-control/service-accounts)
