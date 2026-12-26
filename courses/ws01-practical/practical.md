## Ticket WS-17 · Open the desk?

The ticket desk needs a documented startup policy run and a current reading of the Domain firewall profile. The owner expects that profile to be enabled. If you find a discrepancy, report it. A correct reading earns credit even when the setting needs attention.

Allow 30 minutes after deployment. Finish the [evidence lesson](#evidence) first. Launch **GOAD-Mini - WS01 policy review**, choose **Open in browser** and use the Workstation login in Guildhall. This is a historical Windows training image. Work only on your assigned WS01. Open Windows PowerShell as administrator.

**If Submit pauses** · Guildhall checks the computer’s connection to its domain first. If it cannot confirm that connection, your work stays on the workstation and no Attempt is recorded. Give Windows time to start, then try again. If the message returns, tell your Instructor. Keep the Range running and leave the domain settings alone.

> [!WARNING]
> Read the local evidence. Create only the two named CSV files on your own fresh workstation. Leave policy, logs, accounts and services unchanged. Never force a policy refresh. Stop if the machine or domain differs, or if either file already exists on first entry.

## Collect the current observation

Run these commands. Confirm both file tests return False, the name is casterlyrock, the domain is sevenkingdoms.local and PartOfDomain is True.

```powershell
Test-Path -LiteralPath C:\WS01Profile.csv
Test-Path -LiteralPath C:\WS01Cycle.csv
$pc = Get-CimInstance Win32_ComputerSystem
$pc | Select-Object Name,Domain,PartOfDomain
gpresult /scope computer /r
```

Read the applied computer policy names if available. Record the collection time privately. If the summary is unavailable, flag that gap to the reviewer. The next read uses the effective configuration store. Predict whether the value will match the owner’s requirement.

```powershell
$boot = (Get-CimInstance Win32_OperatingSystem).LastBootUpTime
$fw = Get-NetFirewallProfile -Name Domain -PolicyStore ActiveStore
$fw | Select-Object Name,Enabled
[pscustomobject]@{
  Computer = $pc.Name
  Domain = $pc.Domain
  Joined = $pc.PartOfDomain
  BootUtc = $boot.ToUniversalTime().ToString('o')
  Profile = $fw.Name
  Enabled = $fw.Enabled
} | Export-Csv -LiteralPath C:\WS01Profile.csv -NoTypeInformation
```

Review the saved row with `Import-Csv C:\WS01Profile.csv`. The boot time identifies this session of Windows. It differs from the time you read the profile. Which observation would make you hold the desk?

## Find the corresponding start

In the Group Policy Operational channel, work back from the **latest recorded 8000**. A newer incomplete run could exist. State which successful run you reviewed. The command below displays candidate events in newest-first order.

```powershell
$log = 'Microsoft-Windows-GroupPolicy/Operational'
$events = Get-WinEvent -FilterHashtable @{
  LogName = $log
  ProviderName = 'Microsoft-Windows-GroupPolicy'
  Id = 4000,8000
}
$events | Format-List Id,RecordId,ActivityId,TimeCreated,Message
```

Find the 4000 event with the same full activity identifier. Check the source, wording and order against the [reference](#reference). If the log or either matching event is unavailable, preserve the gap and contact staff. Never substitute a nearby entry. Enter the two **record numbers** below when prompted, starting with the 4000 entry.

```powershell
$first = [long](Read-Host 'Start record number')
$last = [long](Read-Host 'Completion record number')
$pair = @($events | Where-Object { $_.RecordId -in $first,$last })
if ($pair.Count -ne 2) { throw 'Recheck the two record numbers' }
$pair | Sort-Object RecordId | ForEach-Object {
  [pscustomobject]@{
    Computer = $_.MachineName
    Channel = $_.LogName
    Provider = $_.ProviderName
    EventId = $_.Id
    Record = $_.RecordId
    Activity = $_.ActivityId.ToString('B')
    Utc = $_.TimeCreated.ToUniversalTime().ToString('o')
  }
} | Export-Csv -LiteralPath C:\WS01Cycle.csv -NoTypeInformation
Import-Csv C:\WS01Cycle.csv | Format-List
```

## Make the decision

Compare the displayed identifiers and calculate the interval between the two UTC timestamps. What would be wrong with describing that interval as total boot time? Give the shift lead one finding about the completed run, one about the current profile and one unresolved question about the source of the setting.

Choose **Submit**. Both Checks must pass. Use one Hint at a time. If a record number is wrong, correct your selection and replace only your own corresponding file. If Guildhall reports a technical error, leave both files in place and ask staff to verify readiness. Do not count a grader outage as evidence of a failed policy.

Read the Debrief before closing the desktop. Guildhall saves your scored Attempt. Keep raw records inside the Range. Reset discards your local files and may change the latest event pair. Use it only for an agreed retry. Destroy your Range when the review ends.
