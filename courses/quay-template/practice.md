## Rehearse a fair replay test

A fixture designer renamed three synthetic staff labels. Release is allowed only for an **Editor with explicit owner approval**. Review a base fixture, a renamed replay and a replay after approval was withdrawn. Decide which rows should be allowed and which should be refused under the same rule.

Start the Range here or from **Range** while reading a lesson. When it is ready, open **Workstation** for `dc01` (`kingslanding`) and start **Windows PowerShell** with **Run as administrator**. This is a local CSV exercise on the smallest Windows blueprint. It exercises a synthetic fixture relationship. Leave real accounts, permissions and network rules alone.

### 1. Generate and read the three fixtures

Run the block once. Each fixture contains three rows. The suffix keeps your fixture distinct from another run. The `Slot` column makes the relationship across fixtures visible.

```powershell
$ErrorActionPreference = 'Stop'
if ($env:COMPUTERNAME -ne 'kingslanding') { throw 'Open the assigned dc01.' }
$stamp = [guid]::NewGuid().ToString('N').Substring(0,8)
$rows = foreach ($fixture in 'Base','Renamed','Withdrawn') {
    $labels = if ($fixture -eq 'Base') { @('Aster','Cove','Dune') } else { @('Lark','Reed','Tern') }
    for ($i = 0; $i -lt $labels.Count; $i++) {
        [pscustomobject]@{
            Fixture  = $fixture
            Slot     = $i + 1
            Label    = $labels[$i] + '-' + $stamp
            Role     = if ($i -eq 1) { 'Reader' } else { 'Editor' }
            Approval = if ($i -eq 1 -or ($i -eq 0 -and $fixture -ne 'Withdrawn')) { 'Yes' } else { 'No' }
        }
    }
}
$rows | Export-Csv -LiteralPath 'C:\QuayReplayFixture.csv' -NoTypeInformation -Encoding UTF8
Import-Csv -LiteralPath 'C:\QuayReplayFixture.csv' | Format-Table
```

Expect nine rows. Compare the role and approval across the same slot. Notice the approved Reader and the unapproved Editor. Each tests a different part of the rule.

### 2. Record the outcome of every row

When prompted, enter **Allow** or **Refuse** for each row. Use the current role and approval. The script binds your decision to the generated row and saves all nine decisions.

```powershell
$rows = @(Import-Csv -LiteralPath 'C:\QuayReplayFixture.csv')
if ($rows.Count -ne 9) { throw 'Create the fixture before recording decisions.' }
$results = foreach ($row in $rows) {
    $decision = Read-Host -Prompt ('{0}, slot {1}, {2}, {3}, approval {4} (Allow/Refuse)' -f $row.Fixture,$row.Slot,$row.Label,$row.Role,$row.Approval)
    [pscustomobject]@{
        Fixture  = $row.Fixture
        Slot     = $row.Slot
        Label    = $row.Label
        Decision = $decision
    }
}
$results | Export-Csv -LiteralPath 'C:\QuayReplayResults.csv' -NoTypeInformation -Encoding UTF8
Import-Csv -LiteralPath 'C:\QuayReplayResults.csv' | Format-Table
```

After entering all nine decisions, select **Submit**. If fewer than nine results appear, allow the prompts to finish and retry. If the fixture was regenerated, record all nine decisions for the new labels. After Submit and review of the Debrief, remove only the two exercise files.

```powershell
Remove-Item -LiteralPath 'C:\QuayReplayFixture.csv','C:\QuayReplayResults.csv'
```
