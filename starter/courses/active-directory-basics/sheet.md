## People and groups

| To do this | Type |
| --- | --- |
| Find an account | `Get-ADUser -Filter "Name -like '*okoro*'"` |
| Everything about it | `Get-ADUser NAME -Properties *` |
| New unit | `New-ADOrganizationalUnit -Name NAME -Path "OU=...,DC=...,DC=..."` |
| New account | `New-ADUser -Name "FIRST LAST" -SamAccountName NAME -Path "OU=..." -AccountPassword (Read-Host -AsSecureString) -Enabled $true` |
| New group | `New-ADGroup -Name NAME -GroupScope Global -Path "OU=..."` |
| Add to a group | `Add-ADGroupMember GROUP NAME` |
| Who is in it? | `Get-ADGroupMember GROUP -Recursive` |
| Take out of it | `Remove-ADGroupMember GROUP NAME` |

## Help desk

| To do this | Type |
| --- | --- |
| Why can't they sign in? | `Get-ADUser NAME -Properties LockedOut, PasswordExpired` |
| Unlock | `Unlock-ADAccount NAME` |
| Disable | `Disable-ADAccount NAME` |
| Enable again | `Enable-ADAccount NAME` |
| New password | `Set-ADAccountPassword NAME -Reset -NewPassword (Read-Host -AsSecureString)` |
| Must choose another | `Set-ADUser NAME -ChangePasswordAtLogon $true` |

## Policies and DNS

| To do this | Type |
| --- | --- |
| Fetch policies now | `gpupdate /force` |
| Which ones count for me? | `gpresult /r` |
| Which are linked here? | `Get-GPInheritance -Target "OU=..."` |
| Look a name up | `Resolve-DnsName NAME` |

## Programs with a window

| Name | Start with |
| --- | --- |
| Active Directory Users and Computers | `dsa.msc` |
| Group Policy Management | `gpmc.msc` |
| DNS | `dnsmgmt.msc` |

## Once a month

- [ ] Who is in Domain Admins, and does each one still need it?
- [ ] Which accounts did nobody use for 90 days?
- [ ] Which policies are linked to the whole domain?
