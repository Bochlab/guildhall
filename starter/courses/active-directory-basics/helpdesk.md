## "I can't sign in"

It is the most common call of all. It has four common reasons, and one command tells them apart:

```powershell
Get-ADUser sam.okoro -Properties LockedOut, PasswordExpired, LastLogonDate, Description
```

| You see | It means | You do |
| --- | --- | --- |
| `Enabled : False` | Somebody disabled the account | Find out why, then `Enable-ADAccount` |
| `LockedOut : True` | Too many wrong passwords | `Unlock-ADAccount` |
| `PasswordExpired : True` | The password is too old | Set a new one |
| None of them | The password is wrong, or it is something else | Set a new one, or look at the machine |

A disabled account was disabled for a reason: a long absence, or somebody who left. Ask before you enable it. And make sure that the caller is who they say they are: "I forgot my password" is also what a stranger says.

## Set a new password

```powershell
Set-ADAccountPassword sam.okoro -Reset -NewPassword (Read-Host -AsSecureString)
Set-ADUser sam.okoro -ChangePasswordAtLogon $true
```

`-Reset` sets a new password without the old one. The second line makes Sam choose another one at the next sign-in, so that you do not know it either.

> [!TIP]
> When somebody leaves, disable the account and keep it for some weeks. A deleted account loses its groups and rights, and a new one with the same name does not get them back.
