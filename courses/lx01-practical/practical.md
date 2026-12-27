## Ticket LX-28 · Can the board return to service?

The owner needs a traceable comparison between Ubuntu enrollment and the directory as it appears now. Allow 30 minutes. Complete the [lesson](#evidence) first. Launch **GOAD-Mini - lx01 Linux membership** and use **Open in browser**. Your Workstation is the directory controller. The installer has collected a dated observation on Ubuntu. You will verify its scope from the controller.

> [!WARNING]
> Use only this assigned copy. Read one computer and the named training account. Create only the two review files below. Leave the enrollment record, accounts, DNS and services unchanged. Do not attempt a user sign-in on the member.

## Check the assignment

Open Windows PowerShell as administrator. Run each block in the same window.

```powershell
$env:COMPUTERNAME
Test-Path C:\LX01Host.csv
Test-Path C:\LX01User.csv
$note = Get-Content C:\ProgramData\LX01.json -Raw | ConvertFrom-Json
$note | Format-List
```

Expect **KINGSLANDING**, two False results on first entry, a UTC timestamp, the full name `dragonstone.sevenkingdoms.local`, one address, a successful machine test and a principal with a numeric Linux UID. If anything is missing, a file already exists on first entry or the domain differs, stop and ask staff to check the copy.

## Trace the computer

```powershell
$pc = Get-ADComputer -Identity dragonstone
$pc | Select-Object DNSHostName,ObjectGUID,Enabled
$ip = @(Resolve-DnsName $pc.DNSHostName -Type A -DnsOnly |
  Where-Object Type -eq A)
$ip | Select-Object Name,IPAddress
```

Check for one address and an enabled computer. Compare the **full name and address** to the Ubuntu observation. If the results disagree, hold the ticket for review. The current object identifier belongs in the record even when both values agree. Which record would you need to prove that the same object existed last week?

```powershell
[pscustomobject]@{
  HostName = $pc.DNSHostName
  ObjectId = $pc.ObjectGUID
  Address = $ip[0].IPAddress
  Enabled = $pc.Enabled
} | Export-Csv C:\LX01Host.csv -NoTypeInformation
```

## Reconcile the person

Read the name to the left of `@` in the enrollment record. Type only that assigned account name when prompted. Confirm the directory result is the expected account. The long Windows SID and the Linux UID represent different identifier systems.

```powershell
$name = Read-Host 'Assigned account name without the domain'
$person = Get-ADUser -Identity $name
$person | Select-Object SamAccountName,SID,Enabled
$note | Select-Object ObservedUtc,Principal,LinuxUid
```

Preserve the time **of the Linux observation** exactly as shown in the file. Enter the UID from that same observation. Use the current account object for the Windows fields.

```powershell
$stamp = Read-Host 'Observation time including the final Z'
$number = Read-Host 'Linux UID'
[pscustomobject]@{
  ObservedUtc = $stamp
  Principal = $note.Principal
  LinuxUid = $number
  WindowsSid = $person.SID.Value
  Enabled = $person.Enabled
} | Export-Csv C:\LX01User.csv -NoTypeInformation
Import-Csv C:\LX01User.csv | Format-List
```

## Report the limit

Choose **Submit**. Both Checks must pass together. If a reference is wrong, use a Hint, compare the saved row with each source and replace only your own affected file. For a technical failure, leave the records intact and request staff review.

Give the supervisor one current finding, one historical finding and a separate decision about sign-in. Do not claim a fresh Linux test. Read the Debrief. Destroy the assigned Range when finished. An agreed Reset removes your files. Check both paths and reread the enrollment record before a retry. Keep all machine records inside the Range.
