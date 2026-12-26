## Keep local recovery available

The relief desk may need local administrator access when its domain sign-in path is unavailable. The help desk wants to use a shared local password for every dispatch computer to avoid delays. How can staff recover one desk while keeping the others separate?

**Windows Local Administrator Password Solution** (Windows LAPS) is built into supported Windows versions. It gives each managed device a strong local administrator password, rotates it, and backs it up to a configured directory. North Quay uses the AD DS backup path in this example. The account it manages is local to the device. A gMSA instead gives a service a managed domain identity with which it can run and reach authorized network resources.

### Make retrieval part of the design

For an AD DS pilot, check supported builds and update levels, extend the directory schema through an approved change and give computers permission to write their own LAPS attributes in the scoped **organizational unit** (OU). Apply a computer policy that selects the backup destination and managed account and sets password age and other requirements. Check that the selected local account exists and is usable for the recovery you intend. Account creation and management capabilities vary by Windows version.

Separate the permission to rotate or expire a password from the permission to read it. Review inherited access on the computer objects, including broadly granted extended rights. When enabling AD password encryption, check that the domain functional level is Windows Server 2016 or later and specify who may decrypt. Encryption and directory read permissions are both part of the design. Test access by the approved support role and denial for an ordinary dispatcher. Ask staff to record the request, device and outcome in the ticket and keep the secret out of the evidence.

Run a tabletop loss-of-connectivity test. If only the desk is offline, a support operator might still reach the directory from an approved workstation. If the whole directory is out of reach, show how the approved emergency access process works independently. In authorized testing, find a successful backup in the device's LAPS operational log, verify retrieval by the proper role, and check rotation after use according to policy.

### Explain an incomplete result

The pilot desk reports a successful password backup. An ordinary dispatcher can also retrieve it. Is the pilot ready to expand? Name a directory permission to inspect and the two retrieval tests you would repeat. Then name a case where a service migration is the right repair instead of LAPS.

Further reading. [Windows LAPS in AD DS](https://learn.microsoft.com/en-us/windows-server/identity/laps/laps-scenarios-windows-server-active-directory), [Windows LAPS architecture](https://learn.microsoft.com/en-us/windows-server/identity/laps/laps-concepts-overview) and [Windows LAPS event logs](https://learn.microsoft.com/en-us/windows-server/identity/laps/laps-management-event-log)
