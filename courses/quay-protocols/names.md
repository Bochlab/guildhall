## Follow the name the desk actually uses

Allow five minutes. The monitoring dashboard passed an ordered check against Castelblack's canonical fully qualified domain name (FQDN). Mina's shortcut uses a short label. Which one represents the desk's real dependency?

DNS supplies the location. Kerberos uses an SPN to identify the service instance to which the client is requesting a ticket. An approved DNS name can still fail if the application requests a different SPN, the registration points to an unexpected service account, or the service cannot accept the ticket. A shortcut that works by another authentication method can hide that mismatch. Compare the application target name, resolver result, directory registration and accepting service. Prefer the approved FQDN and its verified service identity. [Microsoft on SMB name and signing behavior](https://learn.microsoft.com/en-us/windows-server/storage/file-server/smb-signing) · [Microsoft on SPN registration](https://learn.microsoft.com/en-us/sql/database-engine/configure-windows/register-a-service-principal-name-for-kerberos-connections)

```diagram
alt: The resolver returns the host location and the KDC issues the service ticket to the client. The client presents that ticket to the receiving service.
Approved resolver -> Service client: return host location
Kerberos KDC -> Service client: issue service ticket
Service client -> Receiving service: present ticket
```

The diagram shows the evidence relationships. The client presents its issued ticket to the service. The Key Distribution Center (KDC) issues that ticket, while the resolver answers where the endpoint is.

## Keep fallback decisions separate

Link-Local Multicast Name Resolution (LLMNR), multicast DNS (mDNS) and the NetBIOS Name Service (NBT-NS, here associated with NetBIOS over TCP/IP) are distinct local name resolution mechanisms. Remove dependencies on short or unregistered names before changing defaults. Apply the supported policy for LLMNR and separately verify effective NetBIOS behavior on every in-scope adapter. Review application mDNS needs and restrict that traffic with tested endpoint and segment rules where it is unnecessary, on both Internet Protocol versions. Some device discovery features need mDNS. Ask for an application-specific return or retain the device outside the pilot. Microsoft's policy called “Turn off multicast name resolution” documents LLMNR. It does not attest to an application's mDNS rule. [Microsoft DNS client policies](https://learn.microsoft.com/en-us/windows/client-management/mdm/policy-csp-admx-dnsclient) · [Windows Firewall rule scope](https://learn.microsoft.com/en-us/windows/security/operating-system-security/network-security/windows-firewall/rules)

Dynamic Host Configuration Protocol for IPv6 (DHCPv6) can provide configuration including resolver information. IPv6 router advertisements advertise routing and prefix information. Network Services should identify the authorized DHCPv6 and routing sources, restrict their messages at the relevant switch or virtual network boundary, and verify the installed platform's handling of each. Use independently reported DHCPv6 and router-advertisement outcomes. Compare authorized configuration and functioning DNS over both required address families with the rejection records for out-of-policy sources. Preserve required IPv6 and routing behavior. [IPv6 configuration](https://learn.microsoft.com/en-us/troubleshoot/windows-server/networking/install-configure-ip-version-6) · [Microsoft on Hyper-V virtual switch protections](https://learn.microsoft.com/en-us/windows-server/virtualization/hyper-v/virtual-switch)

## Trace the proposed fix

Draw two columns for A4. In the first, write changes the endpoint owner must verify for the relief desk. In the second, write the return that only Network Services can supply. Include one approved operation that must still succeed after each group of changes. Decide whether a successful lookup on the relief desk could clear the handheld's release gate. Then [review who runs the service](#protect-identities).
