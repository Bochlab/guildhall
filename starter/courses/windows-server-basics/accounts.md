## Two people need the same folder

Jo and Kim both write the newsletter in `C:\Shares\News`. You could give the right to each of them. When Kim leaves and Ali comes, you would then have to find every folder that names Kim.

Give the right to a **group** instead, and put people into the group. Who comes and goes then changes one list.

```diagram
alt: People belong to a group, and the group has the right to the folder.
Jo -> Group News
Kim -> Group News
Group News -> Shared folder: may change files
```

## Accounts and groups

```powershell
$password = Read-Host -AsSecureString
New-LocalUser jo -Password $password -FullName "Jo Lind"
New-LocalGroup News
Add-LocalGroupMember News jo
Get-LocalGroupMember News
```

`Read-Host -AsSecureString` lets you type the password without showing it. Windows Server wants at least three kinds of characters in it: small letters, capital letters, digits or signs. The name of the account may not be part of it.

With the mouse, it is the same in **Computer Management > Local Users and Groups**. Start it with `lusrmgr.msc`.

These accounts are **local**: they exist on this one server. In a company with many machines, a domain keeps them in one place. That is the Course **Active Directory basics**.

## Rights on a folder

Each file and folder has a list of who may do what, its **ACL**. Look at it first:

```powershell
icacls C:\Shares\News
```

```text
C:\Shares\News BUILTIN\Administrators:(I)(OI)(CI)(F)
               BUILTIN\Users:(I)(OI)(CI)(RX)
```

| Letters | Mean |
| --- | --- |
| `F` | Full control, also over the rights |
| `M` | Modify: read, change, add and delete |
| `RX` | Read and run |
| `(OI)(CI)` | Also for the files and folders inside |
| `(I)` | Inherited from the folder above |

Give the group what it needs, and no more:

```powershell
icacls C:\Shares\News /grant "News:(OI)(CI)M"
```

**Modify** is enough for people who work with files. With **Full control**, they could change the rights themselves.

With the mouse, right-click the folder, then **Properties > Security > Edit**.

> [!NOTE]
> Somebody who is signed in gets a new group at their next sign-in only.
