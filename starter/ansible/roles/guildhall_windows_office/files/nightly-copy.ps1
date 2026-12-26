# Reports to the Application log that the nightly copy failed. Guildhall writes the support code beside the log's folder.
$code = 'C:\Office\Private\code.txt'
if (Test-Path $code) {
  Write-EventLog -LogName Application -Source 'Office Copy' -EntryType Error -EventId 4100 -Message "The nightly copy of C:\Shares\Reports failed: the backup disk is full. Support code: $((Get-Content $code -Raw).Trim())"
}
