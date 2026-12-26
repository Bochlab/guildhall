## Files and text

| To do this | Type |
| --- | --- |
| List a folder | `Get-ChildItem C:\Folder` |
| Last lines of a file | `Get-Content FILE -Tail 20` |
| Lines with a word | `Get-Content FILE \| Where-Object { $_ -cmatch 'WORD' }` |
| Keep the result | `... \| Set-Content NEWFILE` |

## Accounts and rights

| To do this | Type |
| --- | --- |
| New local account | `New-LocalUser NAME -Password (Read-Host -AsSecureString)` |
| Add it to a group | `Add-LocalGroupMember GROUP NAME` |
| Show the rights | `icacls C:\Folder` |
| Let a group change files | `icacls C:\Folder /grant "GROUP:(OI)(CI)M"` |

## Processes, services, tasks

| To do this | Type |
| --- | --- |
| Busiest processes | `Get-Process \| Sort-Object CPU -Descending \| Select-Object -First 5` |
| The command behind a process | `Get-CimInstance Win32_Process -Filter "ProcessId = 123" \| Format-List Name, CommandLine` |
| Let a service start with Windows | `Set-Service NAME -StartupType Automatic` |
| Start it now | `Start-Service NAME` |
| Stop a task now | `Stop-ScheduledTask -TaskPath "\Folder\" -TaskName "NAME"` |
| Keep it from coming back | `Disable-ScheduledTask -TaskPath "\Folder\" -TaskName "NAME"` |

## Logs and network

| To do this | Type |
| --- | --- |
| Last errors of a log | `Get-WinEvent -FilterHashtable @{ LogName='System'; Level=2 } -MaxEvents 10` |
| Read a message in full | `... \| Format-List TimeCreated, Id, Message` |
| Own address | `ipconfig /all` |
| Who listens? | `Get-NetTCPConnection -State Listen` |
| The same, shorter | `netstat -ano` |
| Try a port from elsewhere | `Test-NetConnection NAME -Port 443` |
| Let a port in | `New-NetFirewallRule -DisplayName "TEXT" -Direction Inbound -Protocol TCP -LocalPort 443 -Action Allow` |

## Programs with a window

| Name | Start with |
| --- | --- |
| Services | `services.msc` |
| Event Viewer | `eventvwr.msc` |
| Task Scheduler | `taskschd.msc` |
| Local users and groups | `lusrmgr.msc` |
| Firewall | `wf.msc` |
