## Does this Windows guest require SMB signing?

Allow 20 minutes after launch. North Quay expects signing to be required in both directions for its dispatch pair. The duty lead received a note saying “signed.” Before clearing the configuration gate, review the requirement in each direction.

Here you will audit the **dc01** Workstation (Windows hostname KINGSLANDING). It gives you a local configuration example for the Course's SMB decision. Leave directory objects, SMB settings, services, shares and connections alone. The commands read this guest's settings and save your findings in a local CSV. Keep the training login and connection details private.

### Read the local requirements

Open the Range's Workstation using the displayed training login. Open **Windows PowerShell** as administrator inside the guest. Paste each block and compare its output.

```powershell
$env:COMPUTERNAME
$os = Get-CimInstance Win32_OperatingSystem
$os.BuildNumber
$os.LastBootUpTime.ToUniversalTime().ToString('o')
```

```powershell
Get-SmbClientConfiguration | Select-Object RequireSecuritySignature
Get-SmbServerConfiguration | Select-Object RequireSecuritySignature
```

Expect a host name, a numeric Windows build, a UTC boot timestamp and one True or False value per command. The client row is outbound from the guest. The server row is inbound to it. Record the actual values even when both happen to match. An unset requirement on the local side can still coincide with a signed connection when the peer requires signing.

If a command shows an access error, confirm that you are on the Range guest and that Windows PowerShell is elevated. If a cmdlet or value is missing, ask the instructor to check the image and provide a working copy. A failed read leaves that direction unknown.

### Record two configuration findings

If the folder already exists, check that it contains your earlier work before reopening the receipt. Otherwise create it and accept Notepad's prompt to create the file.

```powershell
if ($env:COMPUTERNAME -ne 'KINGSLANDING') { throw 'Use the KINGSLANDING Workstation in this Range.' }
$root = 'C:\QuayProtocolsPractice'
Test-Path -LiteralPath $root
```

```powershell
New-Item -ItemType Directory -Path $root -ErrorAction Stop
```

```powershell
notepad "$root\SmbReview.csv"
```

Save this header and exactly two data rows.

```csv
Computer,Build,BootUtc,Direction,RequireSecuritySignature,ConfigGate
```

Use the same host, build and full UTC boot timestamp in both rows. Use Outbound and Inbound as the direction labels. Use True or False exactly as displayed. For the training requirement, enter Met on a True row and Hold on a False row. A Met row closes that direction's configuration question only. In the real case the owners still need a signed business operation and evidence that the receiver refuses an otherwise eligible request without signing.

Run `Import-Csv -LiteralPath "$root\SmbReview.csv" | Format-Table`. If it fails, check the filename for a .txt suffix. If the guest rebooted or the findings disagree with the live settings, repeat both reads and update the receipt. Submit with the CSV present. Identify which side would own any Hold and which return would show the approved clerk operation still works.

[Microsoft Learn on SMB signing requirements](https://learn.microsoft.com/en-us/windows-server/storage/file-server/smb-signing-overview)

### Clear the receipt after review

Read the Debrief and destroy the dedicated Range. If staff ask to retain it, remove only C:\QuayProtocolsPractice\SmbReview.csv and then delete the empty directory. Cleanup removes the state used by Submit.
