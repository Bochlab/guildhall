# The Reports site: answers every visitor with the same page.
$listener = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Any, 8620)
$listener.Start()
$page = "<h1>Reports</h1><p>July: 214 orders, 9 returned.</p>"
$answer = [Text.Encoding]::ASCII.GetBytes("HTTP/1.1 200 OK`r`nContent-Type: text/html`r`nContent-Length: $($page.Length)`r`nConnection: close`r`n`r`n$page")
while ($true) {
  $visitor = $listener.AcceptTcpClient()
  try {
    $visitor.ReceiveTimeout = 2000
    $stream = $visitor.GetStream()
    [void]$stream.Read([byte[]]::new(4096), 0, 4096)
    $stream.Write($answer, 0, $answer.Length)
  } catch {} finally { $visitor.Close() }
}
