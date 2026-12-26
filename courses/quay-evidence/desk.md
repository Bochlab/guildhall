## The 06:10 manifest is back on the desk

Mina can read the sailing manifest again. The dispatch supervisor now has a different problem. The early-shift roster lists one editor, but a Windows audit alert names a relief account as a new member of ManifestEditors. Dispatch needs to know whether to trust the vehicle list when loading starts.

In **Notebook**, use **Notes** for your evidence. Record the exhibit ID, time and the claim it can support. **Add to report** copies all notes to a private draft. You can edit it before sharing.

Allow five minutes. Bring the difference between signing in, joining a security group and receiving permission to use a file. If you are joining here, use the access map below. Plan two sessions of about 25 minutes each for pages and short decisions, plus 25 to 35 minutes for written work and review.

All North Quay people, approvals, settings and events in this Course are synthetic. The case borrows host and domain names from Game of Active Directory (GOAD) at revision `74af01eb9916e524557b3e73f390cb670f403ea1`. Use only the supplied exhibits for this investigation. A separate 35-minute Range at the end uses real local logon records to test evidence collection.

### Follow the permission

The north domain, `north.sevenkingdoms.local`, keeps its users and security groups in Active Directory Domain Services (AD DS). Its domain controller in this case is `winterfell`. The member server `castelblack` hosts the manifest and makes the file access decision. The short Windows domain name in these exhibits is `NORTH`.

| Identity or group | Role in the case |
| --- | --- |
| Mina through Dispatch and ManifestReaders | Read the manifest. Dispatch is global and ManifestReaders is domain local. |
| `NORTH\ManifestEditors` | A **global security group** in north. Its members may qualify for edit access through the file permission. |
| `NORTH\lead.park` | The authorized early-shift editor. |
| `NORTH\relief.temp` | A relief clerk whose duties require read access only. |

```diagram
alt: North ManifestEditors membership may reach an edit permission on the file server. The access check uses the session's security context.
North ManifestEditors -> File server access check: group in session
File server access check -> Sailing manifest: allowed file operation
```

The diagram traces a route to permission. A file access decision depends on which directory state is available, which groups are in the session's security context, and which share and file permissions apply.

### Split the supervisor's question

Suppose an earlier report says only that Mina successfully signed in. That places a session on the computer that accepted the sign-in. It leaves three questions open. Did the directory change? Did the owner approve the change? Did anyone use the resulting file permission?

Draw three columns in **Notes** for **directory change**, **approval**, and **file operation**. Beside each, name the system or team that would have the strongest evidence. Then explain which column a current group roster can help corroborate and what time that roster describes. Carry the columns into [Choose the audit evidence](#audit).

Further reading. The Microsoft guide explains how security groups let administrators assign permissions to collections of accounts. [Active Directory security groups](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/manage/understand-security-groups).
