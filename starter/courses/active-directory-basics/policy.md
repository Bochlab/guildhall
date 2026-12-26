## One rule for every screen

Every screen should lock after ten minutes. You could walk to forty computers. Or you write the rule once, as a **Group Policy Object**, GPO for short, and link it to an OU. Every person or computer in that unit then gets it, and in the units below it too.

```diagram
alt: A policy that is linked to the unit Office counts for the units and people below it.
GPO Screen lock -> OU Office: linked to
OU Office -> OU People
OU People -> Everybody in it
```

A policy has two halves:

- **Computer Configuration** counts for computers in the unit, whoever signs in.
- **User Configuration** counts for people in the unit, wherever they sign in.

A user setting that is linked to a unit with only computers does nothing. It is the most common reason for "my policy does not work".

## Make one

Open **Group Policy Management** from the menu **Tools** of Server Manager.

1. Open the tree down to `guild.test` and right-click the OU.
2. Choose **Create a GPO in this domain, and Link it here**, and give it a name that says what it does.
3. Right-click the new GPO and choose **Edit**.
4. Go to the setting, for example **User Configuration > Policies > Administrative Templates > Control Panel > Personalization**.
5. Open the setting, choose **Enabled**, enter the value and press **OK**.

Some things take more than one setting. A screen that locks by itself needs three, side by side in that folder: **Enable screen saver**, **Screen saver timeout** and **Password protect the screen saver**.

In PowerShell, a setting is a value in the registry. This one keeps people from changing the wallpaper:

```powershell
New-GPO -Name "Fixed wallpaper"
Set-GPRegistryValue -Name "Fixed wallpaper" -Key "HKCU\Software\Microsoft\Windows\CurrentVersion\Policies\ActiveDesktop" -ValueName NoChangingWallPaper -Type DWord -Value 1
New-GPLink -Name "Fixed wallpaper" -Target "OU=Office,DC=guild,DC=test"
```

## See whether it arrived

Machines fetch policies at the start, at a sign-in and about every 90 minutes. To do it at once, and to see which ones count for you:

```powershell
gpupdate /force
gpresult /r
```

> [!CAUTION]
> Try a new policy on a small unit first. A mistake in one that is linked to the whole domain reaches every machine within two hours.

## Names in the domain

A domain depends on DNS: computers find their controller through it. Our controller is the DNS server too, so a new name is made there. Open **DNS** from the menu **Tools**, or type:

```powershell
Add-DnsServerResourceRecordCName -ComputerName dc-name -ZoneName guild.test -Name news -HostNameAlias "server01.guild.test"
Resolve-DnsName news.guild.test
```

This is an **alias**, a CNAME: a second name that leads to the first. When the machine gets another address, the alias still fits. The other kind, an **A** record, leads from a name to an address.
