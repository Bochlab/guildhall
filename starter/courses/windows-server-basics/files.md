## A log with 600 lines. Which ones matter?

## Move around

```powershell
Get-Location
Set-Location C:\Office
Get-ChildItem
Get-Content C:\Office\Logs\orders.log -Tail 20
```

`Get-ChildItem` lists a folder, and `Get-Content` shows a file. With `-Tail 20`, it shows the last 20 lines, where a log has its newest entries. The short forms `cd`, `dir`, `ls` and `cat` work too.

## The pipe carries things, not text

In PowerShell, a command hands over **objects**, with named properties. The sign `|` sends them to the next command:

```powershell
Get-ChildItem C:\Windows -File | Sort-Object Length -Descending | Select-Object Name, Length -First 5
```

Read it from the left: list the files, sort them by size with the biggest first, and show the name and size of five.

| Command | Does |
| --- | --- |
| `Where-Object` | Keeps what fits a condition |
| `Sort-Object` | Sorts by a property |
| `Select-Object` | Keeps some properties, or the first few |
| `Measure-Object` | Counts |
| `Get-Member` | Shows which properties there are |

## Pick out lines of a file

`Where-Object` looks at each line, which it calls `$_`:

```powershell
Get-Content C:\Office\Logs\mail.log | Where-Object { $_ -cmatch 'WARN' }
```

`-match` keeps lines that hold the word, and ignores capital letters. `-cmatch` respects them. That matters: a search for `error` also finds `INFO finished, 0 errors`, which says that all is well.

To keep the result, send it on to `Set-Content`:

```powershell
Get-Content C:\Office\Logs\mail.log | Where-Object { $_ -cmatch 'WARN' } | Set-Content C:\Office\warnings.txt
```

> [!WARNING]
> `Set-Content` replaces a file that exists. `Add-Content` adds to its end.
