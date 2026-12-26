## Keep the older client visible

At North Quay the dispatch application signs in and reads the directory for staff names. A replacement client works with the stronger settings proposed for the pilot. The night export still appears in an older authentication log. The team wants to enforce all restrictions before tomorrow's departure. What must it learn first?

### Measure one dependency at a time

Kerberos authenticates domain identities with tickets. Before restricting the older NT LAN Manager (NTLM) protocol, inventory where it is still used. Look at domain-controller NTLM audit data and, as needed, incoming or outgoing activity on the affected servers and clients. Relate each entry to a workload, owner, host and scheduled time. Audit through a representative business cycle, including overnight jobs and handover. A successful dispatch sign-in covers only the path it exercised.

When an application should use Kerberos but the audit shows NTLM, check how it names the service, Domain Name System (DNS) resolution, clock synchronization, the registered SPN and the application's authentication configuration. Recheck which protocol the application actually used after correcting the dependency. Observe regular and failover paths before restricting use. If a dependency needs time to migrate, document a narrow exception where the controls support one, with an owner, compensating controls, a review date and a removal test.

### Distinguish directory connection protections

**Lightweight Directory Access Protocol** (LDAP) is how the application queries the directory. Signing protects message integrity. **Transport Layer Security** (TLS) protects the connection, including confidentiality. Simple LDAP binds should use TLS with normal certificate validation. For applicable integrated authentication over TLS, channel binding ties authentication to the specific TLS session. Check LDAP diagnostics and client capability before tightening each requirement. Windows Server 2025 requires signing by default in new AD DS deployments. Check actual effective policy, updates and deployment history before assuming the same for an existing domain.

For human admins, pilot strong authentication on the privileged access path. AD DS **Protected Users** adds restrictions to eligible human accounts, including limits on NTLM and credential caching where the documented prerequisites are met. Confirm modern Kerberos support and test approved access and emergency access before broadening enrollment. Keep service and computer accounts outside the group. For a supported privileged role, an authentication policy or silo can also constrain which approved devices the role can authenticate from. Use audit mode where available to test expected and blocked paths before enforcement.

### Choose the next setting

A day shift's manifest edit succeeds with Kerberos. The separate night job last used NTLM, and a directory lookup from that job has no recorded signing or TLS test. Write the next two pieces of evidence you need, who owns each, and which enforcement step you would hold pending results.

Further reading. [NTLM domain auditing](https://learn.microsoft.com/en-us/previous-versions/windows/it-pro/windows-10/security/threat-protection/security-policy-settings/network-security-restrict-ntlm-audit-ntlm-authentication-in-this-domain), [LDAP signing](https://learn.microsoft.com/en-us/windows-server/identity/manage-ldap-signing-group-policy), [LDAP channel binding](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/ldap-channel-binding), [Protected Users](https://learn.microsoft.com/en-us/windows-server/security/credentials-protection-and-management/protected-users-security-group) and [Authentication policies and silos](https://learn.microsoft.com/en-us/windows-server/security/credentials-protection-and-management/authentication-policies-and-authentication-policy-silos)
