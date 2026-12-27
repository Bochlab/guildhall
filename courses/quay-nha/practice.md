## Verify the current boarding batch

Allow 25 minutes after launch. The release manager needs two pieces of evidence. The publisher must update the existing boarding copy, then Archive Services must read the resulting file and compare it to the approved batch.

This single Windows guest models the file operations with local CSVs. You will take the publisher and reviewer turns using the same training login. The real case has separate principals and an SMB share, two forests, a portal and a database. Leave the directory, installed services, networking and existing permissions alone.

### Prepare and compare the inputs

Open the **dc01** Workstation (Windows hostname KINGSLANDING) using the displayed training login. Open local **Windows PowerShell** as administrator. The setup creates an approved source with a fresh batch and a boarding copy left over from a previous release. Run it once.

```powershell
if ($env:COMPUTERNAME -ne 'KINGSLANDING') { throw 'Use the KINGSLANDING Workstation in this Range.' }
$root = 'C:\QuayNhaPractice'
if (Test-Path -LiteralPath $root) { throw 'Practice folder already exists. Confirm whether it is yours before continuing.' }
New-Item -ItemType Directory -Path $root -ErrorAction Stop
$source = Join-Path $root 'ApprovedRoster.csv'
$copy = Join-Path $root 'BoardingCopy.csv'
$batch = 'BR-' + [guid]::NewGuid().ToString('N').Substring(0, 8)
@('Batch,Station,Ready', "$batch,Bow,Yes", "$batch,Stern,Yes") |
  Set-Content -LiteralPath $source -Encoding ASCII
@('Batch,Station,Ready', 'Previous,Bow,Yes', 'Previous,Stern,No') |
  Set-Content -LiteralPath $copy -Encoding ASCII
```

Open both with `Import-Csv -LiteralPath $source` and `Import-Csv -LiteralPath $copy`. Expect two data rows in each and different batch values. Decide whether the original copy can count as today's receipt.

### Replay the publisher's operation

This operation reads the approved bytes and opens only the pre-existing copy for writing. The Truncate mode clears the old contents of an existing file before the write and fails if that file is missing. The paths below point only to the two practice files. Leave the source in place.

```powershell
$ErrorActionPreference = 'Stop'
if ($env:COMPUTERNAME -ne 'KINGSLANDING') { throw 'Use the KINGSLANDING Workstation in this Range.' }
$root = 'C:\QuayNhaPractice'
$source = Join-Path $root 'ApprovedRoster.csv'
$copy = Join-Path $root 'BoardingCopy.csv'
$bytes = [System.IO.File]::ReadAllBytes($source)
$stream = [System.IO.File]::Open($copy, [System.IO.FileMode]::Truncate, [System.IO.FileAccess]::Write)
try {
  $stream.Write($bytes, 0, $bytes.Length)
} finally {
  $stream.Dispose()
}
```

Keep the update within this disposable sample. An interrupted write can leave an incomplete copy. Keep the batch on hold until you can repeat the replay from the retained source and verify the result. If a file is missing or locked, confirm the practice path and close your editor before retrying. Ask staff about missing or unexpected inputs.

### Make the receiving receipt

Read back the destination. A SHA-256 digest is a fingerprint of the exact bytes. Compare the two displayed digests and verify the batch and row count from the saved copy.

```powershell
$received = @(Import-Csv -LiteralPath $copy)
$received | Format-Table
$received.Count
Get-FileHash -LiteralPath $source, $copy -Algorithm SHA256 | Format-List Hash, Path
notepad "$root\ArchiveReceipt.csv"
```

Expect two rows with today's batch and equal digests. Save one receipt row below the header `Batch,RowCount,Sha256`. Use the values from the destination readback. Check your saved receipt with `Import-Csv -LiteralPath "$root\ArchiveReceipt.csv"`. Check the filename for an unwanted .txt suffix if the import fails. If you reopened PowerShell, set $root, $copy and $source again before repeating the review.

Submit while all three files are present. Explain who would perform each operation in the case and what the manager should do with a stale receipt.

### Clear the copy after review

Read the Debrief and destroy the dedicated Range. If staff need the Range left running, delete just ApprovedRoster.csv, BoardingCopy.csv and ArchiveReceipt.csv in C:\QuayNhaPractice and remove the empty directory. Cleanup removes the evidence used by Submit.
