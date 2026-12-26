## Measure when a test record became visible

An engineer needs to explain why a desk search could miss a record that already existed at the source. Use a local file as the source and a second local file as the desk's received copy. This is a timing analogue. It uses no ledger, collector, forwarding service or index.

Start the Range here or from **Range** while reading a lesson. When it is ready, open **Workstation** for `dc01` (`kingslanding`) and start **Windows PowerShell** with **Run as administrator**. Run the blocks on this guest only. Use the supplied exercise paths and sample content. Leave Windows logs, clock and directory settings alone.

### 1. Make the source and receipt

Run the whole block. Its artificial pause makes the **three-second exercise deadline** observable. The source write represents creation. The second write represents visibility at the desk.

```powershell
$ErrorActionPreference = 'Stop'
if ($env:COMPUTERNAME -ne 'kingslanding') { throw 'Open the assigned dc01.' }
$source = 'C:\QuayNoticeSource.txt'
$desk = 'C:\QuayNoticeDesk.txt'
Set-Content -LiteralPath $source -Value ('Ramp inspection sample ' + [guid]::NewGuid()) -Encoding UTF8
Start-Sleep -Seconds 5
[System.IO.File]::WriteAllBytes($desk, [System.IO.File]::ReadAllBytes($source))
$s = (Get-Item -LiteralPath $source).LastWriteTimeUtc
$d = (Get-Item -LiteralPath $desk).LastWriteTimeUtc
[pscustomobject]@{
    SourceUtc   = $s.ToString('o')
    DeskUtc     = $d.ToString('o')
    ObservedLag = ($d - $s).TotalSeconds
} | Format-List
```

Expect a lag near five seconds. A copy can preserve the source write timestamp. The block writes the bytes as a separate file operation to obtain its own timestamp.

### 2. Write the timing finding

Use **OnTime** for a copy visible within three seconds inclusive and **Late** for a copy that became visible later. Compare the timestamp order before reporting. If the desk time precedes the source, repeat step 1. Ask your Instructor if the ordering still fails. If the desk copy is missing, you have a visibility gap and cannot write a timing result yet.

```powershell
$source = 'C:\QuayNoticeSource.txt'
$desk = 'C:\QuayNoticeDesk.txt'
[pscustomobject]@{
    Computer   = $env:COMPUTERNAME
    NoticeHash = (Get-FileHash -LiteralPath $source -Algorithm SHA256).Hash
    SourceUtc  = (Get-Item -LiteralPath $source).LastWriteTimeUtc.ToString('o')
    DeskUtc    = (Get-Item -LiteralPath $desk).LastWriteTimeUtc.ToString('o')
    Result     = Read-Host 'Enter OnTime or Late'
} | Export-Csv -LiteralPath 'C:\QuayNoticeTiming.csv' -NoTypeInformation -Encoding UTF8
Import-Csv -LiteralPath 'C:\QuayNoticeTiming.csv' | Format-List
```

Select **Submit** within two hours of gathering the evidence. If either file was overwritten, run step 1 again and write a fresh receipt. Describe what a desk search at the deadline could have shown. After Submit and review of the Debrief, remove only the exercise files.

```powershell
Remove-Item -LiteralPath 'C:\QuayNoticeSource.txt','C:\QuayNoticeDesk.txt','C:\QuayNoticeTiming.csv'
```
