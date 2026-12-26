## Review a no-print controller

The change lead's signed canary rule says that a directory controller with no print duty must have the Print Spooler **stopped and disabled**. Review the assigned controller, then hand back a local service receipt and a decision for this gate.

Start the Range here or from **Range** while reading a lesson. When it is ready, open **Workstation** for `dc01` (`kingslanding`) and start **Windows PowerShell** with **Run as administrator**. This exercise reads the one named service on the assigned Range. Leave the service, printers and directory settings alone. The only write is `C:\QuaySpoolerReview.csv`.

### 1. Capture the current state

Run the whole block. `State` describes the service now. `StartMode` describes how it is configured to start. A stopped service can still be configured to start again.

```powershell
$ErrorActionPreference = 'Stop'
if ($env:COMPUTERNAME -ne 'kingslanding') { throw 'Open the assigned dc01.' }

$service = Get-CimInstance -ClassName Win32_Service -Filter "Name='Spooler'"
if ($null -eq $service) { throw 'The Spooler service record is unavailable.' }

$receipt = [pscustomobject]@{
    Computer    = $env:COMPUTERNAME
    Service     = $service.Name
    State       = $service.State
    StartMode   = $service.StartMode
    ObservedUtc = [datetime]::UtcNow.ToString('o')
    Gate        = ''
}
$receipt | Export-Csv -LiteralPath 'C:\QuaySpoolerReview.csv' -NoTypeInformation -Encoding UTF8
$receipt | Format-List
```

Expect one record named `Spooler`. The state can differ between copies. If it is changing, or the query errors or returns no record, wait briefly, retry, then ask your Instructor if the problem persists. A missing record leaves this exercise's gate unverified.

### 2. Record the gate decision

Use **Meets** only if both the stopped and disabled conditions were observed. Use **Hold** if either condition differs. Type your decision at the prompt. Grade this individual gate before deciding what a wider rollout would need.

```powershell
$path = 'C:\QuaySpoolerReview.csv'
$receipt = Import-Csv -LiteralPath $path
$receipt.Gate = Read-Host 'Enter Meets or Hold'
$receipt | Export-Csv -LiteralPath $path -NoTypeInformation -Encoding UTF8
Import-Csv -LiteralPath $path | Format-List
```

Select **Submit** within two hours of gathering the evidence. Both Checks can pass when you correctly record a hold. If the service changed, repeat both steps. In the handoff, name the controller owner and one independent verification you would require after an approved change. After Submit and review of the Debrief, remove only your receipt with `Remove-Item -LiteralPath 'C:\QuaySpoolerReview.csv'`.
