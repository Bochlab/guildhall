## Compare kiosk intent with the local setting

The kiosk owner approved zero cached interactive domain logons. Gather the local implementation value from this assigned kiosk and compare it with that requirement. The staffed counter remains the fallback while the sign-in and ticket service checks are open.

Start the Range here or from **Range** while reading a lesson. When it is ready, open **Workstation** for **WS01** (Windows name `ws`, domain `mini.lab`). Start **Windows PowerShell** with **Run as administrator**. Keep the network and Group Policy as they are. Leave the registry value and local sign-in information alone. The only file to create or update is `C:\QuayCacheReview.csv`.

### 1. Record the observed value

Run this block to read the computer identity and the named setting. It shows the limit configured locally. A positive number limits how many domain accounts Windows can cache for interactive sign-in. The number does not identify any account.

```powershell
$ErrorActionPreference = 'Stop'
$computer = Get-CimInstance -ClassName Win32_ComputerSystem
if ($computer.Name -ne 'ws' -or $computer.Domain -ne 'mini.lab' -or !$computer.PartOfDomain) {
    throw 'Open WS01 in the assigned MINILAB Range.'
}
$key = 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon'
$limit = (Get-ItemProperty -LiteralPath $key -Name CachedLogonsCount).CachedLogonsCount
if ([string]$limit -notmatch '^(0|[1-9][0-9]*)$') {
    throw 'The cache limit could not be read as a nonnegative integer.'
}
$receipt = [pscustomobject]@{
    Computer     = $computer.Name
    Domain       = $computer.Domain
    CacheLimit   = $limit
    ObservedUtc  = [datetime]::UtcNow.ToString('o')
    PolicyResult = ''
}
$receipt | Export-Csv -LiteralPath 'C:\QuayCacheReview.csv' -NoTypeInformation -Encoding UTF8
$receipt | Format-List
```

Expect a single number. An absent or unreadable value is an evidence gap. Ask the Instructor if retrying on WS01 produces the same error. Leave any repair to workstation support.

### 2. Record the comparison

Enter **Matches** if the value meets the approved zero requirement. Enter **Differs** for any positive limit.

```powershell
$path = 'C:\QuayCacheReview.csv'
$receipt = Import-Csv -LiteralPath $path
$receipt.PolicyResult = Read-Host 'Enter Matches or Differs'
$receipt | Export-Csv -LiteralPath $path -NoTypeInformation -Encoding UTF8
Import-Csv -LiteralPath $path | Format-List
```

Select **Submit** within two hours of gathering the evidence. If the value changed between capture and Submit, repeat both steps. For your help desk handoff, name who should obtain current computer-scope policy results and who should witness connected ticket access and the approved offline test in a separate exercise. After Submit and review of the Debrief, remove only your receipt with `Remove-Item -LiteralPath 'C:\QuayCacheReview.csv'`.
