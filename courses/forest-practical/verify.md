## Open the approved controller

Ticket scope is DC01, `kingslanding.sevenkingdoms.local`, and the single local trust record for `essos.local`. In Guildhall, use **Open in browser** for the Workstation and use the sign-in shown in the Workstation panel. Open Windows PowerShell on that desktop. The ticket allows two named directory reads and one local evidence file, `C:\TrustReview.csv`. Keep all directory settings unchanged and stop if the desktop is for a different guest.

## Stage 1 - Record the local context

Paste and run the whole block. It checks the computer name, reads the domain from that controller, and saves the domain's unique object reference. The block starts a new evidence row and clears any trust fields from an earlier run.

```powershell
& {
    $ErrorActionPreference = 'Stop'
    $computer = [Environment]::MachineName
    if ($computer -ne 'kingslanding') {
        throw 'Open the kingslanding Workstation for this ticket.'
    }

    $domain = Get-ADDomain -Current LocalComputer -Server $computer
    if ($domain.DNSRoot -ne 'sevenkingdoms.local' -or
        $domain.Forest -ne 'sevenkingdoms.local') {
        throw 'The local directory is outside the ticket scope.'
    }
    $domainId = [guid]$domain.ObjectGUID
    if ($domainId -eq [guid]::Empty) {
        throw 'The local domain object reference is missing.'
    }

    [pscustomobject]@{
        ComputerName     = $computer
        LocalDomain      = $domain.DNSRoot
        LocalForest      = $domain.Forest
        DomainObjectGuid = $domainId
    } | Export-Csv -LiteralPath 'C:\TrustReview.csv' -NoTypeInformation
}
```

At this point **Submit** can confirm local context for 40 points. Move to Stage 2 for the remaining Check.

## Stage 2 - Record and compare the Essos trust

Paste and run the whole block on the same desktop. It reads only the Essos trust object from DC01. It adds the observed partner, direction, forest transitivity and trust object reference to the Stage 1 row. This block can run from a new PowerShell window because it reads that row from disk.

```powershell
& {
    $ErrorActionPreference = 'Stop'
    $computer = [Environment]::MachineName
    if ($computer -ne 'kingslanding') {
        throw 'Open the kingslanding Workstation for this ticket.'
    }

    $path = 'C:\TrustReview.csv'
    $rows = @(Import-Csv -LiteralPath $path)
    if ($rows.Count -ne 1 -or $rows[0].ComputerName -ne $computer) {
        throw 'Run Stage 1 on this controller before recording the trust.'
    }

    $trust = Get-ADTrust -Identity essos.local -Server $computer -Properties ObjectGUID
    $trustId = [guid]$trust.ObjectGUID
    if ($trust.Target -ne 'essos.local' -or $trustId -eq [guid]::Empty) {
        throw 'The named trust did not return the expected partner and an object reference.'
    }

    $context = $rows[0]
    [pscustomobject]@{
        ComputerName     = $context.ComputerName
        LocalDomain      = $context.LocalDomain
        LocalForest      = $context.LocalForest
        DomainObjectGuid = $context.DomainObjectGuid
        TrustPartner     = $trust.Target
        TrustDirection   = $trust.Direction
        ForestTransitive = $trust.ForestTransitive
        TrustObjectGuid  = $trustId
    } | Export-Csv -LiteralPath $path -NoTypeInformation

    $trust | Select-Object Target, Direction, ForestTransitive, ObjectGUID
}
```

Compare the displayed direction and forest transitivity with the approved values, `Bidirectional` and `True`. If they agree, select **Submit**. Both Checks are required. If the read fails, the file cannot be written, or the settings differ, stop and tell the instructor which step failed. Ask the instructor to confirm readiness if the desktop opened before the directory responded.

After you pass, use the Debrief to write a short handoff. State which local record you verified and which questions about the partner and the resource remain open.
