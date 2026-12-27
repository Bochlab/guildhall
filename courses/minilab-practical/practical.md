The ticket desk needs a local verification reference for its assigned kiosk. Use only **WS01**, the browser Workstation. Its Windows hostname is `ws`, and its expected domain is `mini.lab`. The domain controller is `dc`. The secure-channel test runs on `ws` and uses the existing domain relationship.

Open the Workstation and start **Windows PowerShell** with **Run as administrator**. Keep all reads local to this Workstation. Leave Windows settings and logs as they are. The sole file to create or update is `C:\KioskReview.csv`, which holds selected device and event fields.

**If Submit pauses** · Guildhall checks the computer’s connection to its domain first. If it cannot confirm that connection, your work stays on the workstation and no Attempt is recorded. Give Windows time to start, then try again. If the message returns, tell your Instructor. Keep the Range running and leave the domain settings alone.

## 1. Confirm device identity and channel

Read the name, join status and domain. If these agree with the request, the block separately runs a read-only secure-channel test. Run the whole block, then review the four fields it displays. If it stops with an error, check the Workstation and allow the Range to finish starting before retrying. Leave repairs to endpoint support.

```powershell
$ErrorActionPreference = 'Stop'
$path = 'C:\KioskReview.csv'
$computer = Get-CimInstance -ClassName Win32_ComputerSystem
if ($computer.Name -ne 'ws' -or $computer.Domain -ne 'mini.lab' -or
    $computer.PartOfDomain -ne $true) {
    throw 'The local name or domain join differs from the expected kiosk.'
}

$channel = Test-ComputerSecureChannel
if ($channel -ne $true) {
    throw 'The Workstation secure channel could not be confirmed.'
}

[pscustomobject]@{
    Computer      = $computer.Name
    Domain        = $computer.Domain
    PartOfDomain  = $computer.PartOfDomain
    SecureChannel = $channel
} | Export-Csv -LiteralPath $path -NoTypeInformation -Encoding UTF8

Import-Csv -LiteralPath $path | Format-List
```

Select **Submit** to check your first stage. A passing identity and channel Check earns 40 points. The startup Check will fail until you add the event reference.

## 2. Match the latest startup entry

Find the newest `Microsoft-Windows-Kernel-General` event with ID 12 in the local **System** log. The block adds the event's computer, channel, provider, Event ID, record number and full UTC event creation time to the same CSV. It keeps the four fields from stage 1. Run this block after the first stage created the file.

```powershell
$ErrorActionPreference = 'Stop'
$path = 'C:\KioskReview.csv'
if ($env:COMPUTERNAME -ne 'ws') {
    throw 'Open the assigned WS01 Workstation.'
}

$rows = @(Import-Csv -LiteralPath $path)
if ($rows.Count -ne 1 -or $rows[0].Computer -ne 'ws') {
    throw 'Run stage 1 on WS01 to recreate the device reference.'
}
$identity = $rows[0]

$startup = Get-WinEvent -FilterHashtable @{
    LogName      = 'System'
    ProviderName = 'Microsoft-Windows-Kernel-General'
    Id           = 12
} -MaxEvents 1
if ($null -eq $startup -or $null -eq $startup.TimeCreated) {
    throw 'A startup event with a timestamp is unavailable.'
}

[pscustomobject]@{
    Computer      = $identity.Computer
    Domain        = $identity.Domain
    PartOfDomain  = $identity.PartOfDomain
    SecureChannel = $identity.SecureChannel
    EventComputer = $startup.MachineName
    LogName       = $startup.LogName
    ProviderName  = $startup.ProviderName
    EventId       = $startup.Id
    RecordId      = $startup.RecordId
    EventUtc      = $startup.TimeCreated.ToUniversalTime().ToString('o')
} | Export-Csv -LiteralPath $path -NoTypeInformation -Encoding UTF8

Import-Csv -LiteralPath $path | Format-List
```

Review the displayed record number and UTC time, then select **Submit** again. Both Checks must pass. Read the **Debrief** while the Workstation is still open.
