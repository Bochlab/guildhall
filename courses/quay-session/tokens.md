## The same name in two records

The relief desk has a local record labelled Mina. The directory has Mina’s domain account. The file server has an access rule for a group. Which identifiers let you match the folder rule to the identity acting in a specific session?

## Windows compares identities by SID

A **security identifier** (SID) is Windows’ identifier for a security principal such as a user, computer or security group. A local account belongs to one computer’s account store. A domain account belongs to AD DS. The records may display the same name and still carry different SIDs. Renaming an account preserves its SID. A newly created account with the old name receives a different SID.

| Principal | Job in this case | Where it belongs |
| --- | --- | --- |
| Mina | Clerk who signs in | Domain account on the directory |
| Relief desk computer | Domain member that can authenticate as a computer | Its own domain account |
| Dispatch | Approved role for the shift | Global security group in the north domain |
| ManifestReaders | Group referenced by file and share permissions | Domain-local security group in the resource domain |

Use these exhibit labels as stand-ins for SIDs. On the file server an old network session shows user `Mina-domain` with enabled groups `Staff` and `Authenticated`. The share’s relevant rule names `ManifestReaders`. Since the rule’s SID is absent from that network context, this rule supplies no permissions. The similarly named local account plays no role in this comparison.

## A ticket carries data that Windows uses

In Windows domain Kerberos a ticket typically includes a **Privilege Attribute Certificate** (PAC), which carries information such as account and group identity data. The KDC uses information from the TGT in issuing a service ticket and can add relevant resource-domain groups when building that service ticket. An online domain sign-in can itself involve a Kerberos service ticket for the workstation. After successful authentication, Windows builds an **access token** for the logon context. It includes the user’s SID, group SIDs and attributes, and applicable local privileges. Privileges concern system operations. Permissions govern particular objects such as a file.

A running process has a **primary token**. When a server performs work on behalf of an authenticated client, it can use an **impersonation token** on the thread doing the work. That gives Windows the client’s context for the check. The relief desk’s interactive token and the file server’s network token are distinct contexts. A directory change also leaves previously issued tickets and existing access tokens in place. A recently issued service ticket can still draw on group information from an older TGT.

Try a variation. An account is renamed from “Clerk A” to “Clerk B” and retains exhibit SID `Clerk-X`. A second account is created as “Clerk A” with SID `Clerk-Y`. An access rule still allows `Clerk-X`. Identify which account matches and which field would link a later network session to the same rule. Then [compare both permission layers](#permissions).

Look for the fields a Windows token carries, then compare them with the authorization-related data a controller supplies. [Access tokens](https://learn.microsoft.com/en-us/windows/win32/secauthz/access-tokens), [PAC overview](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-pac/54d570b1-fc54-4c54-8218-f770440ec334)
