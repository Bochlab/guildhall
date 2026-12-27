North Quay Ferries is reviewing a ticket-desk workstation after overnight maintenance. The shift lead asks whether Windows recorded a completed computer startup policy run and whether the Domain firewall profile is enabled now. What evidence would you put beside each finding?

In **Notebook**, use **Notes** for your evidence. Record the source and time of each redacted observation. Choose **Add to report** to copy all notes into your private **Report**. Your Range work is graded through the Course.

Spend **10 minutes** on this primer, then **5 minutes** on the [Knowledge check](#correlate). Allow **30 minutes on the workstation** for the [Range investigation](#policy-cycle) once it is ready. Finish by opening the [policy evidence reference](#reference).

## Start on the workstation

The GOAD-Mini range uses the optional WS01 lab for this investigation. WS01 is the Windows 10 workstation `casterlyrock`, joined to `sevenkingdoms.local`. The domain controller is `kingslanding`. The local records you need are on `casterlyrock`.

Read the records and settings that already exist. Leave the workstation running as found and use the supplied practice records if WS01 is unavailable.

## Match one startup policy run

Open **Event Viewer**, then **Applications and Services Logs → Microsoft → Windows → GroupPolicy → Operational**. The channel name in the event XML is `Microsoft-Windows-GroupPolicy/Operational`. Use **Filter Current Log** with event IDs `4000,8000` to narrow the display.

1. Find an event with ID **4000** and confirm its message describes the start of computer boot policy processing. In **Details → XML View**, copy the full `Correlation/@ActivityID`, including braces.
2. In the same workstation channel, find an event with ID **8000**. Verify that it has the same full `ActivityID`, that its message reports successful computer boot policy completion, and that its logged time follows the start. Continue looking if the first completion you open belongs to another activity.
3. From both records, copy `EventRecordID` (the record number within that log) and `TimeCreated/@SystemTime` (the logged timestamp). Keep the full UTC timestamp, including fractional seconds when present and the trailing `Z`. Record the source computer and channel once for the pair.

```diagram
alt: A 4000 startup event and a later 8000 completion event on the same workstation belong to one computer startup policy run when their ActivityIDs match.
4000 (Startup begins) -> One startup run: Read ActivityID
One startup run -> 8000 (Startup completes): Match ActivityID
```

A log can contain several kinds of policy processing at once. Use the event ID for the type, the ActivityID for the run, and the record number to locate each entry. If the matching completion is missing, report that successful completion is **unconfirmed in the records you reviewed**. The log may be incomplete.

## Work through an interleaved log

All four rows below are synthetic entries from one example workstation and one Group Policy Operational channel. **A** and **B** stand in for two different full ActivityIDs.

| Record number | Logged at (UTC) | Event ID | ActivityID |
| --- | --- | --- | --- |
| 610 | `2026-09-17T05:14:02.250Z` | 4000 | A |
| 611 | `2026-09-17T05:14:03.100Z` | 4001 | B |
| 612 | `2026-09-17T05:14:04.500Z` | 8001 | B |
| 613 | `2026-09-17T05:14:07.600Z` | 8000 | A |

The computer startup policy run is **A**, from record **610** at `2026-09-17T05:14:02.250Z` to record **613** at `2026-09-17T05:14:07.600Z`. Record 612 belongs to the user logon policy run, B. It appears earlier in the log and answers a different question.

## Give each finding its own evidence

- **Domain join.** In PowerShell, `Get-CimInstance Win32_ComputerSystem | Select-Object Name,Domain,PartOfDomain` shows what Windows reports about the join. A result of `PartOfDomain = True` with the expected domain establishes local membership. The 4000 and 8000 pair supplies the separate evidence that a startup processing run completed. [Microsoft Learn on Win32_ComputerSystem](https://learn.microsoft.com/en-us/windows/win32/cimwin32prov/win32-computersystem)
- **Reported computer policy.** Run `gpresult /scope computer /r` locally. This displays the computer's Resultant Set of Policy (RSoP) summary. Look under **Applied Group Policy Objects** for the named policy you care about. Note when you collected the summary. It can reflect a later processing run and carries no ActivityID tying the report to your startup pair. If Windows denies access, record that the summary was unavailable. [Microsoft Learn on gpresult](https://learn.microsoft.com/en-us/windows-server/administration/windows-commands/gpresult)
- **Effective setting.** For the Domain firewall profile, read `Get-NetFirewallProfile -Name Domain -PolicyStore ActiveStore | Select-Object Name,Enabled` in PowerShell. If it returns `Enabled = True`, the effective configuration for that profile is enabled at collection time. Record the profile, value and collection time separately. This read alone cannot attribute the value to a particular Group Policy Object (GPO) or show which network profile is in use. [Microsoft Learn on Get-NetFirewallProfile](https://learn.microsoft.com/powershell/module/netsecurity/get-netfirewallprofile?view=win10-ps)

## Try an incomplete record set

On another kiosk, startup event **4000**, record **751**, has ActivityID **C**. The extract also shows a later **8000**, record **756**, with ActivityID **D**. The kiosk reports the expected domain join, and its computer RSoP summary lists a ferry policy as applied.

Write one sentence about run C and one about the named policy. Then decide what you would read to verify the Domain firewall profile's effective setting. In the [Knowledge check](#correlate), use the same evidence rules with a fresh set of facts.

## Microsoft references

- Microsoft identifies the boot and logon event pairs in [Is Group Policy Slowing Me Down?](https://techcommunity.microsoft.com/blog/coreinfrastructureandsecurityblog/is-group-policy-slowing-me-down/259701).
- Microsoft documents the per-run identifier in [Applying Group Policy troubleshooting guidance](https://learn.microsoft.com/en-us/troubleshoot/windows-server/group-policy/applying-group-policy-troubleshooting-guidance#determine-the-instance-of-group-policy-processing) and defines the XML fields in [Windows Event Log system properties](https://learn.microsoft.com/en-us/windows/win32/wes/eventschema-systempropertiestype-complextype).
