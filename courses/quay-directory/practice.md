## Which copy answered?

The help desk saved two reports with the same domain name, one before the exercise was rebuilt and one after. Before you rely on either report, identify the current copy. Allow 15 minutes after deployment. The [forest map](#chart) will help you interpret the names. This activity is optional.

Choose **Range** from the outline or any lesson to start GOAD-Mini. Here you can also launch directly. Choose **Open in browser** once it is ready. Use only your assigned desktop. Open Windows PowerShell as administrator and keep the same window for both steps. Read the local domain and create one new report. Leave the directory unchanged.

### Separate computer, domain and forest

Predict which name will be shortest. Then ask the computer for its name and ask that controller for the domain of this computer.

```powershell
$here = $env:COMPUTERNAME
$here
$d = Get-ADDomain -Current LocalComputer -Server $here
$d | Select-Object DNSRoot, Forest, ObjectGUID
```

Expect **KINGSLANDING** and **sevenkingdoms.local**. Stop if the assignment differs. If the domain is unavailable immediately after startup, wait for directory services and repeat this read. Report a persistent error to the instructor. Do not change network settings.

In this copy the domain and forest names match. Think of a child domain named **north.sevenkingdoms.local** in the same forest. Which field would still read **sevenkingdoms.local**? A name can be reused after a rebuild. The globally unique identifier (GUID) belongs to the particular domain object you just read.

### File the observation

Fill in the two missing expressions below using the properties you inspected. For example, `$d.DNSRoot` reads the domain name. Replace each whole bracketed placeholder before running the block.

```powershell
[pscustomobject]@{
    Controller = $here
    Domain = $d.DNSRoot
    Forest = <forest name from the domain>
    DomainId = <identifier of the domain object>
} | Export-Csv C:\DomainRecord.csv -NoTypeInformation -NoClobber
Import-Csv C:\DomainRecord.csv | Format-List
```

Check for a single row with four values. Choose **Submit** here. If the file already exists, inspect it first. Delete only your own report before a retry. Use the Hints if you are unsure which object you recorded.

Tell a colleague what the reply proves about contact. What would you need to claim that two controllers agree? This small copy contains just one. Read the Debrief, then destroy the disposable Range when finished. A fresh launch needs a fresh observation.

[Microsoft’s Get-ADDomain reference](https://learn.microsoft.com/en-us/powershell/module/activedirectory/get-addomain?view=windowsserver2025-ps) explains the difference between the computer’s domain and the signed-in user’s domain.
