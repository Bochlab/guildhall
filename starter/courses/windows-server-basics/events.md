## It failed last night, and nobody was there

Windows writes down what happens in its **event logs**. Three of them matter most:

| Log | Holds |
| --- | --- |
| System | Windows itself: services, drivers, starts and stops |
| Application | What programs report |
| Security | Sign-ins and changes to accounts |

Each entry has a time, a level, a **source** (who wrote it) and an **event ID** (what kind it is).

```powershell
Get-WinEvent -LogName System -MaxEvents 20
Get-WinEvent -FilterHashtable @{ LogName = 'System'; Level = 2 } -MaxEvents 10
```

Level 2 is an error, 3 a warning and 4 information. The list cuts long messages off. To read one in full:

```powershell
Get-WinEvent -FilterHashtable @{ LogName = 'System'; Level = 2 } -MaxEvents 1 | Format-List TimeCreated, ProviderName, Id, Message
```

With the mouse, open **Event Viewer** and use **Filter Current Log**.

> [!TIP]
> A healthy server has errors in its log too. Look for one that comes from the program you are asked about, or that began when the trouble did.

## Who listens on the network?

A program that waits for visitors listens on a **port**, a number from 1 to 65535. The old command is `netstat -ano`. In PowerShell:

```powershell
Get-NetTCPConnection -State Listen | Sort-Object LocalPort | Select-Object LocalAddress, LocalPort, OwningProcess
```

`OwningProcess` is the number of the process. With the command from the last lesson, you find out which program that is:

```powershell
Get-CimInstance Win32_Process -Filter "ProcessId = 3316" | Format-List Name, CommandLine
```

A server also listens on ports of Windows itself, such as 135, 445 and 3389, and on some above 49152. Those are normal.

## Let visitors through the firewall

Windows has a firewall of its own. A new program needs a rule that lets visitors **in**:

```powershell
New-NetFirewallRule -DisplayName "News site" -Direction Inbound -Protocol TCP -LocalPort 8090 -Action Allow
Get-NetFirewallRule -DisplayName "News site"
```

Open the one port that is needed. Then test it from another machine:

```powershell
Test-NetConnection server01 -Port 8090
```

`TcpTestSucceeded : True` means that somebody answered.
