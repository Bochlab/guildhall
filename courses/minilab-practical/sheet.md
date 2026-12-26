## Read local evidence

| Question | Command |
| --- | --- |
| What name and join status does Windows report? | `Get-CimInstance -ClassName Win32_ComputerSystem` |
| Does the member's secure channel work now? | `Test-ComputerSecureChannel` |
| What is the latest operating-system startup record in System? | `Get-WinEvent -FilterHashtable @{LogName='System'; ProviderName='Microsoft-Windows-Kernel-General'; Id=12} -MaxEvents 1` |
| What is in the local reference? | `Import-Csv -LiteralPath C:\KioskReview.csv` |

## Terms

- **Domain membership** is the local configuration that says the computer is joined to a named domain.
- **Secure channel** is the workstation's computer relationship used to communicate with its domain.
- **Record number** identifies one entry within a log on its source computer.
- **UTC** is a common time reference for comparing timestamps across time zones.

## Before you Submit

- [ ] Work on WS01 and confirm that Windows reports `ws` joined to `mini.lab`.
- [ ] Confirm the current channel separately without repairing it.
- [ ] Compare the record number and full UTC time with the local System entry.
- [ ] Keep only selected device and event fields in the CSV.

## Go further

Read Microsoft's [secure-channel test](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.management/test-computersecurechannel?view=powershell-5.1) notes on member computers and [event filtering guide](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.diagnostics/get-winevent?view=powershell-5.1). Why would the same test be misleading on a controller? Use the [worked example](#choose-evidence) to rehearse the three claims without looking at the commands.
