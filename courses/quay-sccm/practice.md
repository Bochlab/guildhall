## Verify a pilot desk before handback

The site snapshot in class showed a pilot update in progress. Dispatch needs two later observations from the pilot desk itself. Capture its current boot identity and reconcile a small manifest through the local workflow. This standalone exercise uses a synthetic manifest and the assigned MINILAB workstation. It has no Configuration Manager client, site or update deployment to verify.

Start the Range here or from **Range** while reading a lesson. When it is ready, open **Workstation** for **WS01** (`ws`) and start **Windows PowerShell** with **Run as administrator**. Run the blocks in order. They create three local files under `C:\` with names beginning `QuayPilot`. Leave services, updates and restart settings alone.

### 1. Capture the running boot

```powershell
$ErrorActionPreference = 'Stop'
if ($env:COMPUTERNAME -ne 'ws') { throw 'Open the assigned WS01 Workstation.' }
$os = Get-CimInstance -ClassName Win32_OperatingSystem
[pscustomobject]@{
    Computer = $env:COMPUTERNAME
    BootUtc  = $os.LastBootUpTime.ToUniversalTime().ToString('o')
    SeenUtc  = [datetime]::UtcNow.ToString('o')
} | Export-Csv -LiteralPath 'C:\QuayPilotBoot.csv' -NoTypeInformation -Encoding UTF8
Import-Csv -LiteralPath 'C:\QuayPilotBoot.csv' | Format-List
```

Expect a boot time at or before the observation time. Record which field you would compare with a separately received client restart-pending timestamp in a real pilot.

### 2. Reconcile the manifest

Run this block once to prepare the fictional counts and display them. For the continuity Check, the desk must read the file and tally only rows marked Boarding. A cancelled route stays in the file but contributes no boarding count.

```powershell
if ($env:COMPUTERNAME -ne 'ws') { throw 'Open the assigned WS01 Workstation.' }
@(
    [pscustomobject]@{ Route = 'East'; Status = 'Boarding'; Vehicles = (Get-Random -Minimum 4 -Maximum 17) }
    [pscustomobject]@{ Route = 'West'; Status = 'Cancelled'; Vehicles = (Get-Random -Minimum 4 -Maximum 17) }
    [pscustomobject]@{ Route = 'South'; Status = 'Boarding'; Vehicles = (Get-Random -Minimum 4 -Maximum 17) }
) | Export-Csv -LiteralPath 'C:\QuayPilotManifest.csv' -NoTypeInformation -Encoding UTF8
Import-Csv -LiteralPath 'C:\QuayPilotManifest.csv' | Format-Table
```

Count the eligible routes and add their vehicle counts. Record both numbers against this same manifest. The file hash identifies the exact bytes you reviewed.

```powershell
$path = 'C:\QuayPilotManifest.csv'
[pscustomobject]@{
    Computer      = $env:COMPUTERNAME
    ManifestHash  = (Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash
    BoardingRows  = Read-Host 'How many Boarding rows did you read'
    Vehicles      = Read-Host 'How many vehicles were on those rows'
} | Export-Csv -LiteralPath 'C:\QuayPilotWorkflow.csv' -NoTypeInformation -Encoding UTF8
Import-Csv -LiteralPath 'C:\QuayPilotWorkflow.csv' | Format-List
```

Select **Submit** within two hours of gathering the evidence. If either artifact is absent, rerun its step. A new boot requires a new capture and workflow run. Recreating the manifest changes the counts or the bytes, so review it again before exporting the new workflow receipt. In your handoff, name the client and site evidence still needed to verify an actual Required update.

After Submit and review of the Debrief, remove only the three exercise files.

```powershell
Remove-Item -LiteralPath 'C:\QuayPilotBoot.csv','C:\QuayPilotManifest.csv','C:\QuayPilotWorkflow.csv'
```
