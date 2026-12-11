param([string]$Cmd, [int]$Wait = 2500)
$c = New-Object System.Net.Sockets.TcpClient
$c.Connect("192.168.70.1", 23)
$s = $c.GetStream()
$buf = New-Object byte[] 65536
$ms = New-Object System.IO.MemoryStream
function Drain([int]$ms_wait) {
  $deadline = [DateTime]::Now.AddMilliseconds($ms_wait)
  while ([DateTime]::Now -lt $deadline) {
    if ($s.DataAvailable) {
      $n = $s.Read($buf, 0, $buf.Length)
      $i = 0
      while ($i -lt $n) { if ($buf[$i] -eq 255) { $i += 3 } else { $ms.WriteByte($buf[$i]); $i++ } }
      if ([Text.Encoding]::ASCII.GetString($ms.ToArray()) -match "(?m)^__END__") { return }
    } else { Start-Sleep -Milliseconds 100 }
  }
}
Drain 1200
$ms.SetLength(0)
$b = [Text.Encoding]::ASCII.GetBytes("$Cmd; echo __END__`r`n")
$s.Write($b, 0, $b.Length)
Drain $Wait
$c.Close()
$out = [Text.Encoding]::UTF8.GetString($ms.ToArray())
$out
