## The file nobody granted access to

A colleague says a newly created file will have no permissions until someone edits it. Test the prediction on **castelblack**, the file server in GOAD-Light. Allow 25 minutes after deployment. Read [Predict file access](#permissions) first, or start the Range while you read. This is optional practice.

Launch from **Range** or this Unit and select **Open in browser** for SRV02. Open Windows PowerShell as administrator. Use the same window throughout. Create a folder, an empty file and a report only on your assigned machine. Leave all permissions unchanged.

### Predict before you open the file

```powershell
$env:COMPUTERNAME
Test-Path C:\DispatchSample
```

Continue only with **CASTELBLACK** and **False** on your first attempt. If the folder already exists and you did not create it, stop and contact the instructor.

```powershell
$dir = New-Item C:\DispatchSample -ItemType Directory
$f = New-Item C:\DispatchSample\sample.txt -ItemType File
$sidType = [Security.Principal.SecurityIdentifier]
$parent = (Get-Acl $dir.FullName).GetAccessRules($true,$true,$sidType)
$parent | Where-Object { $_.IdentityReference.Value -eq 'S-1-5-18' } |
    Select-Object AccessControlType, FileSystemRights, InheritanceFlags
```

The identifier **S-1-5-18** names the local SYSTEM account. Look for an Allow entry with **ObjectInherit**. This flag lets a file inherit the rule. **ContainerInherit** alone would pass it to subfolders. Predict what the file will show. If the starting rule differs, have staff review the image.

### Compare the child

```powershell
$child = (Get-Acl $f.FullName).GetAccessRules($true,$true,$sidType)
$child | Select-Object IdentityReference, AccessControlType, FileSystemRights, IsInherited
```

Choose the inherited SYSTEM Allow entry. Replace the placeholder with the identifier you saw in the parent. The timestamp ties the observation to the file you made.

```powershell
$row = $child | Where-Object {
    $_.IdentityReference.Value -eq 'REPLACE-ME' -and
    $_.AccessControlType -eq 'Allow' -and $_.IsInherited
} | Select-Object -First 1
if (!$row) { throw 'Check the identifier and the file.' }
[pscustomobject]@{
    CreatedUtc = $f.CreationTimeUtc.ToString('o')
    Sid = $row.IdentityReference.Value
    Rights = $row.FileSystemRights
    Inherited = $row.IsInherited
} | Export-Csv C:\DispatchSample\rule.csv -NoTypeInformation -NoClobber
```

Read back the report with `Import-Csv C:\DispatchSample\rule.csv` and choose **Submit**. If you closed PowerShell, recover the folder and file variables with `Get-Item` on each path. Keep the original sample and remove only your own report before retrying.

Explain why an inherited grant to SYSTEM leaves Mina’s remote access unresolved. Read the Debrief after both Checks pass. Destroy your disposable Range to clear the samples. See [Get-Acl](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.security/get-acl?view=powershell-5.1) for how Windows represents file permissions.
