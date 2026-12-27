## Decide what a desktop proves

At a berth office, Tess reaches the desktop after a connection outage. Her colleague sees her initials on the screen and assumes the controller accepted her account. Which record would support that claim?

A cached interactive sign-in can validate a returning domain user locally. It needs an eligible local record and a workstation policy that permits caching. A first-time user may have a valid domain account and still be unable to sign in when the controller is unavailable. The ability to start Windows locally and the ability to use a service that requires current domain validation have different dependencies. [Microsoft Learn on cached domain logon](https://learn.microsoft.com/en-us/troubleshoot/windows-server/user-profiles-and-logon/cached-domain-logon-information)

Windows Security event **4624** on the computer that created a session records a successful logon. Logon type **11** means CachedInteractive. Type **2** means Interactive, and by itself identifies how the session was created. The account realm tells you whether it is the intended domain account or a local identity. A matching successful **4768** on the controller records issuance of a Kerberos ticket-granting ticket (TGT), the ticket that lets a user request other Kerberos tickets. In a controlled connected test, match the domain account, device source and narrow attempt window. The event shows domain activity for that test, while the application record shows what action was authorized. [Workstation logon event 4624](https://learn.microsoft.com/en-us/previous-versions/windows/it-pro/windows-10/security/threat-protection/auditing/event-4624) and [domain-controller event 4768](https://learn.microsoft.com/en-us/previous-versions/windows/it-pro/windows-10/security/threat-protection/auditing/event-4768)

## Test the computer relationship

A domain join gives the workstation a computer account. Its **secure channel** is an authenticated relationship between the member computer and its domain. This is the meaning of device trust in the ferry case. A domain name in inventory shows membership information. A successful member-computer channel check shows that the relationship worked against the named controller at the time tested. A channel test that could not reach a controller leaves that question open. A responding controller's explicit rejection of machine authentication supports a device-trust escalation, even when the underlying cause is still unknown. [Microsoft Learn on the member-computer secure-channel test](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.management/test-computersecurechannel?view=powershell-5.1)

## Read two minutes of evidence

At 09:03, the berth office workstation records 4624 type 11 for Tess's domain account. At 09:08, the controller issues a TGT for Tess from the berth workstation during a documented fresh attempt, and that workstation records 4624 type 2. Specify which attempt supports a claim of connected domain sign-in and which record establishes the cached desktop. Each result belongs to its own time.

Now suppose the controller's 09:08 source is instead the payroll office computer. What can you still say about the berth session, and which observation would you ask for? Carry that distinction into the [North Quay packet](#read-packet).
