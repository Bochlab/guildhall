# Keeps a processor busy and does nothing useful.
while ($true) { $n = 0; while ($n -lt 1000000) { $n++ }; Start-Sleep -Milliseconds 200 }
