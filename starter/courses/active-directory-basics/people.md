## Where does a new colleague go?

You could put every account into one long list. Then a rule for the accounting team alone would have to name each person. So the directory has a tree of OUs, and each account lies in one of them.

```diagram
alt: The domain holds the OU Office, which holds OUs for people and groups.
guild.test -> Office
Office -> People
Office -> Groups
```

Every object has a full name, its **distinguished name**. It is read from the object up to the domain:

```text
CN=Sam Okoro,OU=People,OU=Office,DC=guild,DC=test
```

`CN` is the object, `OU` a unit and `DC` a part of the domain's name.

## Open the tools

In **Server Manager**, the menu **Tools** has them all. The one for people is **Active Directory Users and Computers**. In PowerShell, everything is there too:

```powershell
Get-ADUser -Filter * -SearchBase "OU=Office,DC=guild,DC=test" | Select-Object Name, SamAccountName, Enabled
Get-ADOrganizationalUnit -Filter * | Select-Object DistinguishedName
```

`-Filter *` means all. `SamAccountName` is the name people sign in with.

## Make a unit and an account

```powershell
New-ADOrganizationalUnit -Name "Support" -Path "OU=Office,DC=guild,DC=test"
$password = Read-Host -AsSecureString
New-ADUser -Name "Ana Lopes" -SamAccountName ana.lopes -UserPrincipalName ana.lopes@guild.test -Path "OU=Support,OU=Office,DC=guild,DC=test" -AccountPassword $password -Enabled $true -ChangePasswordAtLogon $true
```

With the mouse: right-click the unit, then **New > User**.

- A new account is **disabled** unless you say otherwise. Where the domain has rules for passwords, an account with a password that is too simple is made but stays disabled.
- `-ChangePasswordAtLogon` makes Ana choose her own password at the first sign-in. After that, nobody else knows it, and you neither.

> [!NOTE]
> A new domain wants at least seven characters of at least three kinds: small letters, capital letters, digits or signs. In this Range that rule is switched off. Choose a good password all the same.
