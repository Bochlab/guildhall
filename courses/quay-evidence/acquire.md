## The collector missed a delivery

Allow 35 minutes after launch. Complete the exhibit timeline first. The audit lead asks whether an analyst can recover two distinct source records from the member server if the collector is unavailable. A copied row has lost its original channel. How will another reviewer find the right event?

You may read local logon metadata and save two reference rows on the assigned **castelblack** member server in this GOAD-Light adaptation. The fictional memberships and ferry application exist in the earlier exhibits only. Do not change audit policy, clear a log or copy account names to your report.

### Confirm the collection point

> [!NOTE]
> After a Reset, the desktop may return before the member can reach its controller. If the secure channel test fails, wait for startup and repeat the read-only checks. Do not export records or submit while the result is uncertain.

Launch your Range. When the Range is ready, choose **Open in browser** for the SRV02 Workstation. Use its displayed training login. If the button or login is missing, send the instructor the Unit title and Range status through the private class channel and wait. Keep the redacted comparison for your investigation handoff. Open 64-bit Windows PowerShell as administrator. Keep the login and tunnel private.

```powershell
$machine = Get-CimInstance Win32_ComputerSystem
$machine | Select-Object Name,Domain,DomainRole
Test-ComputerSecureChannel
Test-Path C:\ShiftEvidence.csv
```

Expect castelblack, north.sevenkingdoms.local, role 3 (member server), a working computer trust channel and no prior file. If any differ, pause. Ask staff to check the child domain join and whether this copy is fresh. Never repair a channel yourself.

### Preserve two references

Event 4624 means that the receiving computer created a logon session. Its type distinguishes a network session from an interactive one. A logon record alone does not establish a manifest edit. Choose two different local Security records. This example presents the latest candidates.

```powershell
$events = Get-WinEvent -FilterHashtable @{LogName='Security';Id=4624} -MaxEvents 6
$events | Select-Object MachineName,LogName,RecordId,TimeCreated,Id
```

In Event Viewer, open **Windows Logs → Security**. Compare a candidate's Details XML with the row above. Find EventRecordID, Computer, Channel and TimeCreated. Check the UTC suffix in the XML. Expect the time display to depend on your local settings. A record number alone is meaningful only in its originating log and generation.

Use the first two candidates, or choose two others from the same list. The file below contains only the references. If the first attempt produced an incorrect file, inspect it before replacing your own export.

```powershell
$events[0,1] | Select-Object MachineName,LogName,RecordId,Id,
  @{Name='Utc';Expression={$_.TimeCreated.ToUniversalTime().ToString('o')}} |
  Export-Csv C:\ShiftEvidence.csv -NoTypeInformation
Import-Csv C:\ShiftEvidence.csv
```

### Challenge the reconstruction

Find the older row by its record number on this host. Compare time, event number and channel. Now imagine receiving a second copy with a later arrival time. Which fields remain the same? What evidence would you seek if the log had been cleared or the server rebuilt?

Submit both rows in place. An access error calls for checking the assigned context. If fewer than two events exist or the records have rolled out, preserve the gap and tell the instructor. Do not manufacture a sign-in. The Range’s **Event references Checks** count for three points in the optional Campaign grade.

### Event references record

Draft the **Event references record** in **Report**. For an assigned portfolio, copy the redacted record beneath your incident timeline in Learn’s **Campaign assessment**. The written record earns another three points.

- For half the credit, identify the authorized source and time of collection. Compare the starting state with the saved two-row reference file. Use a short host label and record references. Omit names, raw logs and connection details.
- For the other half, use the older row to find its source again in Event Viewer. Report the fields that matched or differed and one limit on repeating that lookup. Explain what this tells the audit lead about continuing the investigation during a collector outage.

If assigned, choose **Submit portfolio** after adding the redacted record. Keep all earlier sections intact.

Read the Debrief and destroy the Range after review. Reset discards the file.

[Microsoft’s 4624 field guide](https://learn.microsoft.com/en-us/windows/security/threat-protection/auditing/event-4624)
