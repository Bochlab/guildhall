## Give the review role one read

Allow 25 minutes after launch. The pier supervisor wants reviewers to read the shift summary. The maintenance team owns corrections and permission changes. Rehearse the approval using one disposable NTFS file and an empty local group. The Course applies the same distinction to directory objects and policy.

Launch the Range and open the **WS01** Workstation in MINILAB (Windows hostname WS) using the displayed training login. Open **Windows PowerShell** as administrator in the guest. Work only with the sample folder, file and group. Leave existing files, groups and services alone. Keep all work on WS01. The separate controller is outside this exercise.

### Record the starting grant

Confirm the first line says WS. The two remaining lines should print False on a fresh copy. If either prints True, check whether you are resuming your own work. Ask staff about anything unexpected before continuing.

```powershell
$env:COMPUTERNAME
Test-Path -LiteralPath C:\QuayAuthority
[bool](Get-LocalGroup -Name QuayReportReaders -ErrorAction SilentlyContinue)
```

Run this setup once. The numbered identifiers name the Windows Administrators group and SYSTEM. The leading asterisk makes icacls read each value as a SID.

```powershell
if ($env:COMPUTERNAME -ne 'WS') { throw 'Use the MINILAB WS01 Workstation.' }
$root = 'C:\QuayAuthority'
if ((Test-Path -LiteralPath $root) -or (Get-LocalGroup -Name QuayReportReaders -ErrorAction SilentlyContinue)) {
  throw 'The practice folder or group already exists. Check with staff before continuing.'
}
$file = Join-Path $root 'ShiftSummary.txt'
New-Item -ItemType Directory -Path $root -ErrorAction Stop
Set-Content -LiteralPath $file -Value 'North Quay | Inspected: 12 | Held: 2' -Encoding ASCII
$group = New-LocalGroup -Name QuayReportReaders -ErrorAction Stop
$reviewer = '*' + $group.SID.Value

icacls $file /grant:r '*S-1-5-32-544:(F)' '*S-1-5-18:(F)' "$($reviewer):(F)"
if ($LASTEXITCODE -ne 0) { throw 'The starting grants were not installed.' }
icacls $file /inheritance:r
if ($LASTEXITCODE -ne 0) { throw 'The sample still inherits permissions.' }
icacls $file
```

Expect three explicit full-control entries, marked (F). With full control the review role could change the contents and edit the access list. Keep the new group empty throughout.

### Replace the review grant

Run icacls on $file with /grant:r and one permission argument for the review role. The argument format is "$($reviewer):(permission)". Use R for Read. Preserve the maintenance entries and file contents.

Run the following and compare with the starting grant.

```powershell
icacls $file
Get-Content -LiteralPath $file
```

Expect (R) for the review group, (F) for both maintenance principals and the original numbers. An (I) marker means the entry is inherited. Your elevated session reads through its own rights. Use the grant to predict what a standard reviewer with only that grant could do.

If you closed PowerShell, set $root and $file again, recover $group with `Get-LocalGroup -Name QuayReportReaders` and set $reviewer again. For Access Denied, confirm you opened PowerShell as administrator and targeted the sample. If either maintenance grant is missing, stop and ask staff.

Submit with the file and group still present. Read the Debrief and compare the grant you inspected with the evidence you would collect under a separate review identity.

### Clear the sample after review

Destroy the dedicated Range when finished. If staff need it left running, remove just your sample file and empty group after review.

```powershell
Remove-Item -LiteralPath C:\QuayAuthority\ShiftSummary.txt
[System.IO.Directory]::Delete('C:\QuayAuthority')
Remove-LocalGroup -Name QuayReportReaders
```

The directory deletion refuses a nonempty folder. Leave any unexpected contents for staff. Cleanup removes the state used by Submit.
