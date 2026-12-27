## Make the cutoff reproducible

Allow 25 minutes after launch. A relief badge request appears in two fictional issuer exports. Decide which disposition the duty lead could cite at 14:00 UTC. This Range uses a Windows domain controller and simulated local exhibits. The controller supplies a desktop for the replay. This exercise uses no AD CS, directory operations or certificates.

Open the **dc01** Workstation (Windows hostname KINGSLANDING) with the Range's training login. Start **Windows PowerShell** as administrator inside the guest to create the practice directory. Work only with these three practice files. Leave the directory and its services alone. Keep the training login and connection details private.

### Make a fresh evidence packet

Run the setup once. It makes a new five-digit request number and writes two small CSVs. Exhibit times are fixed UTC times in the fictional record.

```powershell
if ($env:COMPUTERNAME -ne 'KINGSLANDING') { throw 'Use the KINGSLANDING Workstation in this Range.' }
$root = 'C:\QuayPkiPractice'
if (Test-Path -LiteralPath $root) { throw 'Practice folder already exists. Confirm whether it contains your earlier work.' }
New-Item -ItemType Directory -Path $root -ErrorAction Stop
$request = Get-Random -Minimum 10000 -Maximum 100000
@"
Issuer,RequestId,CutoffUtc
Harbor Desk A,$request,2026-12-01T14:00:00Z
"@ | Set-Content -LiteralPath "$root\Approval.csv" -Encoding ASCII
@"
Issuer,RequestId,ObservedUtc,Disposition
Harbor Desk B,$request,2026-12-01T13:50:00Z,Issued
Harbor Desk A,$request,2026-12-01T14:08:00Z,Issued
Harbor Desk A,$request,2026-12-01T13:40:00Z,Pending
"@ | Set-Content -LiteralPath "$root\IssuerHistory.csv" -Encoding ASCII
```

Leave both inputs in place. If returning to your work, set $root again and continue below. If the folder is unexpected or an input is missing, ask staff to check the copy before replacing anything.

### Join the records and write the decision

Read the ticket and the three observations. The table displays file order. Compare the issuer and request number first, then retain the latest matching observation at or before the cutoff.

```powershell
Import-Csv -LiteralPath "$root\Approval.csv" | Format-Table
Import-Csv -LiteralPath "$root\IssuerHistory.csv" | Format-Table
notepad "$root\Reconciliation.csv"
```

Accept the prompt to create the file. Save a header and one row. Use this header exactly.

```csv
Issuer,RequestId,ObservedUtc,Disposition,CutoffUtc,Decision
```

Copy the first four fields from the selected history row and CutoffUtc from the ticket. Enter Hold if issuance is still pending at the cutoff. An issued result goes to further review for binding, status and application access rather than clearing the badge on its own.

Inspect the file with `Import-Csv -LiteralPath "$root\Reconciliation.csv" | Format-List`. If the file cannot be found, check that Notepad saved Reconciliation.csv with no .txt suffix and that you are on KINGSLANDING. If the fields look shifted, check for a missing comma or an extra line. Use the request number from the current ticket.

Submit with all three files in place. Explain why the desk with the earlier issuance timestamp cannot clear this ticket. Then state what you would revisit at 14:10 UTC and which owner would supply the next evidence.

### Clear the packet after review

Read the Debrief and destroy the Range when finished. If staff ask to retain the Range, delete only Approval.csv, IssuerHistory.csv and Reconciliation.csv from C:\QuayPkiPractice, then remove the empty directory. Cleanup removes the state used by Submit.
