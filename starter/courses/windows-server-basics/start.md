## The server in the corner

A small company has one Windows server. It holds the shared reports and a small website, and nobody has looked after it for months. From today it is yours.

You can do much of this work with the mouse. In this Course you learn **PowerShell** too, the command line of Windows. A command does the same thing on one server and on a hundred, you can write it down, and a colleague can repeat it. You need no experience with either.

## Start your Range now

It takes five to ten minutes to build, so begin with it and read on meanwhile:

1. Open [Put the server in order](#put-in-order), a later unit of this Course.
2. Press **Launch**.
3. **Read on** brings you back here.

Once it runs, open its desktop and try each command of the lessons as you read. You cannot break anything for good: **Reset** puts the Range back as it was at the start.

## Open PowerShell with full rights

You are signed in as `localuser`, who is an administrator. Windows still starts each program with ordinary rights, until you ask for more:

1. Press the Windows key and type `powershell`.
2. Right-click **Windows PowerShell** and choose **Run as administrator**.
3. Answer the question with **Yes**.

The title of the window now begins with **Administrator**. Without it, many commands in this Course say `Access is denied`.

## How a command is built

Each command is a verb, a dash and a noun. So you can often guess one:

```powershell
Get-Service
Stop-Service
Get-LocalUser
New-LocalUser
```

`Get` only looks and never changes anything. When you do not know a command, search for it, and then ask for examples:

```powershell
Get-Command *firewall*
Get-Help Get-Service -Examples
```

| Key | Does |
| --- | --- |
| Tab | Completes a command, an option or a path |
| Arrow up | Brings back the last command |
| Ctrl+C | Stops what runs |

> [!NOTE]
> The first `Get-Help` may offer to download newer help. You can answer `N`: the short help is enough here.
