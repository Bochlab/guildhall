## Follow the power to change access

The dispatch owner can approve a new manifest editor. A directory operator can execute approved membership changes. The server team can change the file permissions. All three affect who can edit a manifest, and each has a different job. Where should a request to add the next editor go?

### Separate the decision from the execution

Tie the request to a person, role, group, expiry or review date, and the accountable owner. Have the owner approve the business need and a named operator apply the change through an account delegated to manage only the intended membership. Have an independent reviewer compare the request, directory state and audit trail. A shift lead needs edit rights. Membership-management rights belong to a different role.

```diagram
alt: Dispatch approves the request, a delegated operator applies the approved membership change, and the reviewer checks the state and event against the request.
Dispatch owner -> Delegated operator: approval
Delegated operator -> Directory group: membership change
Directory group -> Reviewer: state and event
```

Give a person a daily account for email, browsing and dispatch work. Give an operator a separate named admin identity for each administrative scope they need. Begin privileged work from a hardened, managed **privileged access workstation** (PAW), where ordinary browsing and email are excluded. Use time-limited elevation when available and require approved strong authentication, such as phishing-resistant multifactor authentication where supported by the access path. Keep a separately controlled and monitored emergency access path, with a custodian, test schedule and alerts on use.

### Classify by what the system controls

In the on-premises AD DS tier model, Tier 0 controls identity, including domain controllers and the infrastructure or accounts able to control them. Tier 1 administers member servers and applications, such as the manifest file server. Tier 2 administers ordinary workstations and end-user accounts. Match the admin identity and starting workstation to the tier. The **enterprise access model** extends that reasoning across on-premises and cloud environments, distinguishing the control plane, enterprise management plane, individual data or workloads, and user and application access.

A Tier 1 operator signs in to a Tier 1 PAW to manage `castelblack`. The directory operator uses the approved directory administration path for delegated membership work. If a backup console can restore a domain controller, it has Tier 0 impact even when it sits next to the tools used for ordinary servers. Evaluate indirect control as well as the system's name.

Now classify the relief desk and a management console that can change policy on every domain controller. For each, name who should administer it and where that session should start. Then explain why a second username alone leaves the risk in place when both accounts sign in on the relief desk.

Further reading. [AD DS tier model](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/tier-model) and [Enterprise access model](https://learn.microsoft.com/en-us/security/privileged-access-workstations/privileged-access-access-model)
