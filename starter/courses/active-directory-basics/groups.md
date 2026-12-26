## Who may open this folder?

An OU says where an account **lies**. A group says what it **may do**. They look alike in the tools, and you cannot give an OU a right to a folder.

```powershell
New-ADGroup -Name "Support" -GroupScope Global -Path "OU=Support,OU=Office,DC=guild,DC=test"
Add-ADGroupMember "Support" ana.lopes
Get-ADGroupMember "Support" | Select-Object Name
```

Now give the group the right, on the server that holds the folder. A group of the domain has the domain's short name in front:

```powershell
icacls C:\Shares\Support /grant "GUILD\Support:(OI)(CI)M"
```

`M` is **Modify**: read, change, add and delete. When the next person joins the team, you add them to the group and never touch the folder again.

```diagram
alt: A person is in a group, and the group has the right to the folder.
Ana Lopes -> Group Support: member of
Group Support -> Shared folder: may modify
```

> [!NOTE]
> A shared folder has two lists of rights: those of the **share**, for whoever comes over the network, and those of the **folder**. Both must allow it. A common way is to leave the share open to everybody who signed in, and to decide in the folder.

## Groups with great power

A few groups come with the domain, and their members can do nearly everything:

| Group | Its members |
| --- | --- |
| Domain Admins | Are administrators of every machine in the domain |
| Enterprise Admins | The same, for all domains of a forest |
| Administrators, on the domain controller | Control the directory itself |

Look at them often. People get in for one weekend of work and are forgotten there:

```powershell
Get-ADGroupMember "Domain Admins" -Recursive | Select-Object Name, SamAccountName
Remove-ADGroupMember "Domain Admins" some.account
```

`-Recursive` also shows people who are in a group that is in the group. Everybody else, administrators too, should do their daily work with an ordinary account.
