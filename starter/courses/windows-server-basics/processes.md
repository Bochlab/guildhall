## Something keeps the processor busy

A program that runs is a **process**. Three things on a server start processes without anybody at the keyboard:

- A **service** starts with Windows and works in the background.
- A **scheduled task** starts at a time, or when something happens, such as the start of Windows.
- A person signed in and started it.

If you only end the process, whatever started it may start it again. So find out which of the three it was.

## Find the process

Task Manager (Ctrl+Shift+Esc) shows it, and so does PowerShell:

```powershell
Get-Process | Sort-Object CPU -Descending | Select-Object Id, ProcessName, CPU -First 5
```

`CPU` counts the seconds of processor time since the process started. Often the name does not say enough: ten different scripts all show as `powershell`. Ask for the whole command line then:

```powershell
Get-CimInstance Win32_Process -Filter "Name = 'powershell.exe'" | Format-List ProcessId, CommandLine
```

```text
ProcessId   : 3316
CommandLine : powershell.exe -NoProfile -File C:\Tools\thumbnails.ps1
```

## Scheduled tasks

```powershell
Get-ScheduledTask -TaskPath "\Tools\" | Select-Object TaskName, State
(Get-ScheduledTask -TaskName "Thumbnails").Actions
Stop-ScheduledTask -TaskPath "\Tools\" -TaskName "Thumbnails"
Disable-ScheduledTask -TaskPath "\Tools\" -TaskName "Thumbnails"
```

`Actions` shows what a task runs, which leads you from a process to its task. `Stop` ends it now. `Disable` keeps it from starting again. You usually want both. Tasks lie in folders, which `-TaskPath` names. With the mouse, use **Task Scheduler**.

For a process that no task and no service owns, `Stop-Process -Id 3316` ends it.

## Services

```powershell
Get-Service W32Time | Select-Object Name, DisplayName, Status, StartType
```

| Start type | Means |
| --- | --- |
| Automatic | Starts with Windows |
| Manual | Starts when something asks for it |
| Disabled | Cannot start at all, not even by hand |

A disabled service needs two steps: allow it, then start it.

```powershell
Set-Service W32Time -StartupType Automatic
Start-Service W32Time
```

With the mouse, use **Services**, or `services.msc`.
