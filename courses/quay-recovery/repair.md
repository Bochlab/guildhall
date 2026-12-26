## Ticket NQ-41

The contract owner confirms that relief.temp has finished all duties. Retire that assignment and disable the account. Preserve lead.park as the sole enabled ManifestEditors member. Leave mina.chen enabled. The only other authorized work is the local test on one new temporary file. Preserve the records before you edit.

Allow 60 minutes after deployment, including 15 minutes for a local permission test. Finish the verification lesson first. Launch this Range, then choose **Open in browser**. Use the Workstation login shown by Guildhall. This disposable adaptation of GOAD-Mini has one controller, kingslanding, and no live ferry data. In operations use a separate administrative workstation. Here the controller is also your lab desktop. Never try the lab login elsewhere.

## Establish a baseline

> [!NOTE]
> After a Reset, wait for a successful directory read before changing anything. A working desktop can appear first. If the roster query fails, wait and retry the read. Ask staff to check readiness if it still fails. A grading error is a reason to pause, never an instruction to repeat a change.

Open Windows PowerShell **as administrator**. Confirm the domain is sevenkingdoms.local and the group contains lead.park and relief.temp. Stop if the host, domain or roster differs. Record the time, SIDs and enabled states in your change note. Use a private lab note and redact identifiers before sharing.

```powershell
hostname
Get-ADDomain | Select-Object DNSRoot
Get-ADGroup ManifestEditors | Select-Object Name,SID,GroupScope
Get-ADGroupMember ManifestEditors | Select-Object Name,SID
'relief.temp','lead.park','mina.chen' | ForEach-Object {
  Get-ADUser $_ | Select-Object SamAccountName,Enabled,SID
}
auditpol /get /subcategory:"Security Group Management"
```

Record an enabled state for each of the three people before starting. Repeat the three-account query afterward. Only relief.temp should change state. This exercise accepts the account read for disablement. Look for event 4725 as separate corroboration and note any gap in User Account Management auditing. For Security Group Management, expect success auditing. If it is missing, pause for the instructor. Missing tools or a directory error just after launch can indicate that services are starting. Wait for the directory to answer before retrying. Do not reset repeatedly.

## Perform the approved change

1. Open Active Directory Users and Computers with `dsa.msc`. Expand the domain and Crownlands. On the group’s Members tab, remove only the expired assignment and apply it.
2. Disable the expired user. Keep the object. Alternatively, the approved PowerShell operations are shown below. Use one method only.
3. Repeat the observations and verify the lead and reader remain enabled. Take a dated note of each result.

```powershell
Remove-ADGroupMember -Identity ManifestEditors -Members relief.temp
Disable-ADAccount -Identity relief.temp
```

## Corroborate independently

```powershell
Get-ADUser lead.park | Select-Object Enabled
Get-ADUser mina.chen | Select-Object Enabled
Get-WinEvent -FilterHashtable @{LogName='Security'; Id=4729} -MaxEvents 3 |
  Format-List TimeCreated,Id,Message
```

Match the removed member and target group with your original SIDs. Record the acting account separately. If records disagree, preserve the results and ask for review before trying another change.

## Test a local read and write

The reviewer asks whether you would notice if the change blocked everybody. Test that possibility on a new, disposable file. Keep the same console, account and file throughout. Start a new open for every test. A handle opened before a change can give you a misleading answer.

### Establish the control

In your own Range, create one temporary file with a synthetic sailing number. Confirm the write and read both succeed. Give the file a short label in your notes. Never submit its path.

```powershell
$sample = (New-TemporaryFile -ErrorAction Stop).FullName
[IO.File]::WriteAllText($sample, 'Sailing 41')
[IO.File]::ReadAllText($sample)
```

Expect **Sailing 41**. A failure here invalidates the comparison. Stop if you lost the original console or if the sample differs.

### Predict the change

The ticket permits a new permission list on this file alone. The lab operator and Mina should retain Read. The editor group needs Modify. Windows SYSTEM keeps Full control. The new rules replace inherited grants on the sample. Predict what the same operator will be able to do after this change.

> [!WARNING]
> Use the newly created sample only. Never substitute a path, a folder or a wildcard. Leave the parent directory, the account permissions and the system configuration alone.

```powershell
$operator = whoami
icacls $sample /inheritance:r /grant:r "${operator}:R" "mina.chen:R" "ManifestEditors:M" "*S-1-5-18:F"
if ($LASTEXITCODE -ne 0) { throw 'Stop and ask the reviewer' }
icacls $sample
```

Read the list. **R** means Read, **M** means Modify and **F** means Full control. The numeric identifier names SYSTEM. Stop if the list differs from the four expected grants. Do not change a second object to make the test pass.

### Compare actual operations

```powershell
[IO.File]::ReadAllText($sample)
try {
  $stream = [IO.File]::Open($sample, 'Open', 'Write')
  $stream.Dispose()
  'Write opened'
} catch [UnauthorizedAccessException] {
  'Write refused'
}
```

Look for **Sailing 41** followed by **Write refused**. The second operation requests a write handle without changing the data. If you see **Write opened**, the restriction failed for this operator. A missing file, sharing violation or other error leaves the result unresolved. Record the discrepancy and pause for review.

### Compare the named roles

```powershell
$editors = (Get-ADGroup ManifestEditors).SID.Value
'lead.park','mina.chen','relief.temp' | ForEach-Object {
  $groups = Get-ADAccountAuthorizationGroup $_ -ErrorAction Stop
  [pscustomobject]@{Person=$_; Editor=($groups.SID.Value -contains $editors)}
}
```

Compare the returned security groups with the file grants. Which person has a group route to Modify? Which has direct Read? The lookup needs a working global catalog. If the lookup fails, preserve the gap. An empty or failed lookup cannot verify removal.

You exercised the operator’s rights. Treat the lead’s and Mina’s expected operations as **predictions** until their own sessions are tested. The owner may be able to change the permissions again. This trial cannot establish the rights of an existing network session or the safety of the production share.

### Reverse the local trial

After recording the result, restore inheritance on the sample, repeat the write and read, then delete only that file. If the reversal fails, leave the Range for staff review.

```powershell
icacls $sample /reset
if ($LASTEXITCODE -ne 0) { throw 'Stop and ask the reviewer' }
[IO.File]::WriteAllText($sample, 'Sailing 42')
[IO.File]::ReadAllText($sample)
Remove-Item -LiteralPath $sample -ErrorAction Stop
Test-Path -LiteralPath $sample
```

Expect **Sailing 42** and then **False**. Keep the directory change intact for grading.

Submit. If a Check fails, use one Hint at a time. Explain what the group and log prove, then give a positive and a negative file test you would still need on the member server in the full case. That server is absent here.

### NQ-41 record for the optional Campaign grade

The Range’s **NQ-41 Checks** contribute four points. Prepare the **NQ-41 record** in **Report** for four more points. Include the approved scope, dated before and after observations and the event reference for two points. For another point, report the operator’s baseline, local read and write results, reversal and cleanup. For the final point, connect the lead’s and reader’s account states and group results to the grants. Give the service owner a prediction and a test for each. Include the observation that would make you stop reopening.

If assigned, copy the redacted **NQ-41 record** into Learn’s **Campaign assessment** and choose **Submit portfolio** with your earlier sections intact.

Read the Debrief and keep the approved, redacted notes in **Notebook**. Reset loses the changes and local evidence. Use it only for an agreed retry. Destroy the Range when finished.

Review [Windows file permissions](https://learn.microsoft.com/en-us/windows-server/administration/windows-commands/icacls) and the [security group lookup](https://learn.microsoft.com/en-us/powershell/module/activedirectory/get-adaccountauthorizationgroup).
