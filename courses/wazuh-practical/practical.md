## Ticket WM-32 · Trace the rehearsal

The monitoring owner needs to know whether the two changes on this copy reached the manager. You have **35 minutes** after the desk is ready. Complete the [lesson](#trail) first. Start **GOAD-Mini - Wazuh group monitoring** and choose **Open in browser**. Work in one elevated **Windows PowerShell** window on the assigned controller.

The installer added a disabled training account to an empty practice group and then removed it. The Windows agent sent the records to the Ubuntu manager. The instructor prepared an extract of two manager alerts from this Range. Your task is to test whether those alerts correspond to the local records.

> [!WARNING]
> Use only the assigned desk and the two named objects. Create or replace only your two CSV files. Keep all identifiers inside this Range. Leave the receipt, group, user, services and logging unchanged. Do not connect to the manager.

## Confirm a clean desk

```powershell
$env:COMPUTERNAME
(Get-ADDomain).DNSRoot
Test-Path C:\MonitorSource.csv
Test-Path C:\MonitorAlerts.csv
Test-Path C:\ProgramData\ReceiptReview.json
$g = Get-ADGroup ReceiptReview
$u = Get-ADUser sample.reader
$g | Select-Object Name,GroupScope,GroupCategory,SID
$u | Select-Object Name,Enabled,SID
@(Get-ADGroupMember $g).Count
```

Expect KINGSLANDING in sevenkingdoms.local, two absent submission files, a present receipt, a global security group, a disabled account and zero current members. If the first desk differs, stop and ask staff to verify the assignment. An empty roster is a reason to check the history.

## Start with the controller

Find the last matching addition and removal in this Security log. Both filters restrict the query to this member and group. Identify the affected user and the group by comparing their SIDs to the directory results. Keep the record numbers in view.

```powershell
$pair = foreach ($id in 4728,4729) {
  $filter = "*[System[EventID=$id] and EventData[" +
    "Data[@Name='MemberSid']='$($u.SID.Value)' and " +
    "Data[@Name='TargetSid']='$($g.SID.Value)']]"
  Get-WinEvent -LogName Security -FilterXPath $filter -MaxEvents 1
}
$pair | Select-Object Id,RecordId,MachineName,
  @{Name='Utc';Expression={$_.TimeCreated.ToUniversalTime().ToString('o')}}
```

The addition must precede the removal in the same log. If either query fails or the two records appear in reverse order, preserve the error and ask for a copy check. Which field repeats on another addition? Which one identifies this particular addition?

Save one row per change, addition first. Enter the two record numbers from your results. The same user and group should appear on both rows.

```powershell
$added = Read-Host 'Record number for the addition'
$removed = Read-Host 'Record number for the removal'
$ledger = foreach ($item in $pair) {
  $number = if ($item.Id -eq 4728) { $added } else { $removed }
  [pscustomobject]@{
    Record = $number
    Event = $item.Id
    Member = $u.SID.Value
    Group = $g.SID.Value
  }
}
$ledger | Export-Csv C:\MonitorSource.csv -NoTypeInformation
```

## Compare the manager

```powershell
$alerts = Get-Content C:\ProgramData\ReceiptReview.json -Raw |
  ConvertFrom-Json
$alerts | Format-List Record,Event,Rule,SourceUtc,AlertTime
```

For each source row, locate the same record and event in the extract. Check the source time against the controller. Additional trailing zeros can express the same instant. Keep the original strings including the offset. The rule identifies the manager's classification. If a reference is missing or conflicting, hold the handoff and request staff review.

Choose the rule for each change from your observations. The following block retains the two times exactly as the manager provided them.

```powershell
$matches = foreach ($row in $ledger) {
  $a = @($alerts | Where-Object Record -eq $row.Record)
  if ($a.Count -ne 1 -or $a[0].Event -ne $row.Event) {
    throw 'Recheck the source record before continuing'
  }
  $rule = Read-Host "Manager rule for event $($row.Event)"
  [pscustomobject]@{
    Record = $row.Record
    Rule = $rule
    SourceUtc = $a[0].SourceUtc
    AlertTime = $a[0].AlertTime
  }
}
$matches | Export-Csv C:\MonitorAlerts.csv -NoTypeInformation
Import-Csv C:\MonitorAlerts.csv | Format-List
```

## Close only the supported finding

Choose **Submit**. Both Checks must pass together. If a row is wrong, use a Hint and repeat the affected block. A corrected source ledger also needs a fresh comparison. For a technical error, leave the evidence in place for staff.

Describe the interval of membership. Give one reason why the same alert pair could appear while nobody at the duty desk had seen it. Read the Debrief. Destroy your assigned Range when finished. An agreed Reset removes your files and restores the original rehearsal. It does not initiate a new membership change.
