<#
  ZLTX28-5GLAB-v2 - TEK KOMUT kurulum (PC'den).
  GitHub'dan (private, gh ile yetkili) indirir -> LAN uzerinden modeme aktarir -> kurar.
  Modem HTTPS yapamadigi icin transfer PC->modem LAN HTTP ile olur (Go/yonetici gerekmez).

  Kullanim:
    gh auth login            # (bir kez) GitHub girisi
    pwsh ./kur.ps1                       # 192.168.70.1'e tam kurulum
    pwsh ./kur.ps1 -ModemIP 192.168.1.1  # farkli IP
    pwsh ./kur.ps1 -NoInstall            # sadece modeme aktar, install.sh CALISTIRMA (guvenli test)
    pwsh ./kur.ps1 -NoFallback           # acil durum mini_httpd CGI scriptlerini kurma
#>
param(
  [string]$ModemIP = "192.168.70.1",
  [string]$Repo    = "kimsesizbir/ZLTX28-5GLAB-v2",
  [string]$Tag     = "",          # bos = repo tarball (main); doluysa o release asset'i
  [int]$Port       = 8099,
  [switch]$NoInstall,
  [switch]$NoFallback
)
$ErrorActionPreference = "Stop"

function Find-Gh {
  foreach ($p in @("gh", "C:\Program Files\GitHub CLI\gh.exe")) {
    try { & $p --version *>$null; if ($LASTEXITCODE -eq 0) { return $p } } catch {}
  }
  throw "gh CLI bulunamadi (https://cli.github.com/)"
}
$gh = Find-Gh

# 1) PC'nin modeme giden LAN IP'si
$pcip = (Find-NetRoute -RemoteIPAddress $ModemIP -ErrorAction SilentlyContinue | Select-Object -First 1).IPAddress
if (-not $pcip) { throw "Modeme ($ModemIP) giden yerel IP bulunamadi - ag baglantisini kontrol et" }
Write-Host "[*] PC IP: $pcip  ->  Modem: $ModemIP"

# 2) Paketi GitHub'dan indir (yetkili, binary-guvenli)
$tmp = Join-Path $env:TEMP ("zltx28_" + [guid]::NewGuid().ToString("N").Substring(0, 8))
New-Item -ItemType Directory -Force -Path $tmp | Out-Null
$srv = $null

try {
  $tar = Join-Path $tmp "zltx28-5glab.tar.gz"
  if ($Tag) {
    Write-Host "[*] Release $Tag indiriliyor..."
    & $gh release download $Tag -R $Repo -p "*.tar.gz" -D $tmp
    if ($LASTEXITCODE -ne 0) { throw "gh release download basarisiz oldu (kod: $LASTEXITCODE)" }
    $found = Get-ChildItem $tmp -Filter *.tar.gz | Select-Object -First 1
    if (-not $found) { throw "Release icinde .tar.gz arsivi bulunamadi" }
    $tar = $found.FullName
  } else {
    Write-Host "[*] Repo tarball (main) indiriliyor..."
    $proc = Start-Process -FilePath $gh -ArgumentList @("api", "repos/$Repo/tarball/main") -RedirectStandardOutput $tar -NoNewWindow -Wait -PassThru
    if ($proc.ExitCode -ne 0 -or -not (Test-Path $tar) -or (Get-Item $tar).Length -eq 0) {
      throw "gh api tarball indirme basarisiz oldu (kod: $($proc.ExitCode))"
    }
  }
  $sz = [math]::Round((Get-Item $tar).Length / 1MB, 1)
  Write-Host "[*] Indirildi: $tar ($sz MB)"

  # 3) Saf-PS TCP HTTP sunucu (tek dosya sunar, yonetici/urlacl gerekmez)
  $srv = Start-Job -ArgumentList $tar, $Port -ScriptBlock {
    param($file, $port)
    $bytes = [IO.File]::ReadAllBytes($file)
    $L = New-Object Net.Sockets.TcpListener([Net.IPAddress]::Any, $port)
    $L.Start()
    while ($true) {
      $c = $L.AcceptTcpClient()
      $s = $c.GetStream()
      $buf = New-Object byte[] 4096
      try { $s.Read($buf, 0, 4096) | Out-Null } catch {}
      $hdr = "HTTP/1.0 200 OK`r`nContent-Length: $($bytes.Length)`r`nContent-Type: application/octet-stream`r`nConnection: close`r`n`r`n"
      $hb = [Text.Encoding]::ASCII.GetBytes($hdr)
      try { $s.Write($hb, 0, $hb.Length); $s.Write($bytes, 0, $bytes.Length); $s.Flush() } catch {}
      $c.Close()
    }
  }
  Start-Sleep -Milliseconds 600
  Write-Host "[*] Sunucu acik: http://$pcip`:$Port/pkg.tgz"

  # 4) Modemi telnet ile sur
  function Tn([string]$Cmd, [int]$Wait = 15000) {
    $cl = New-Object Net.Sockets.TcpClient
    $cl.Connect($ModemIP, 23)
    $st = $cl.GetStream()
    $b = New-Object byte[] 65536
    $ms = New-Object IO.MemoryStream
    function Drain($w) {
      $d = [DateTime]::Now.AddMilliseconds($w)
      while ([DateTime]::Now -lt $d) {
        if ($st.DataAvailable) {
          $n = $st.Read($b, 0, $b.Length)
          $i = 0
          while ($i -lt $n) {
            if ($b[$i] -eq 255) { $i += 3 } else { $ms.WriteByte($b[$i]); $i++ }
          }
          if ([Text.Encoding]::ASCII.GetString($ms.ToArray()) -match "(?m)^__END__") { return }
        } else { Start-Sleep -Milliseconds 100 }
      }
    }
    Drain 1200
    $ms.SetLength(0)
    $cmd2 = [Text.Encoding]::ASCII.GetBytes("$Cmd; echo __END__`r`n")
    $st.Write($cmd2, 0, $cmd2.Length)
    Drain $Wait
    $cl.Close()
    [Text.Encoding]::UTF8.GetString($ms.ToArray())
  }

  $installArgs = if ($NoFallback) { " --no-fallback" } else { "" }
  $runline = if ($NoInstall) {
    'echo "[NoInstall] install.sh CALISTIRILMADI - /tmp/zltx28 hazir"'
  } else {
    "sh install.sh$installArgs"
  }

  $script = @"
cd /tmp && rm -rf zltx28 && mkdir zltx28 && cd zltx28 && \
wget -q -O pkg.tgz http://$pcip`:$Port/pkg.tgz && \
echo "indirildi: `$(ls -l pkg.tgz | awk '{print `$5}') B" && \
tar xzf pkg.tgz && \
{ [ -f install.sh ] || cd "`$(ls -d */ 2>/dev/null | head -1)"; } && echo "icerik:" && ls && \
$runline
"@
  Write-Host "[*] Modeme aktariliyor + kurulum..."
  Tn $script 120000
} finally {
  # 5) temizlik
  if ($srv) {
    Stop-Job $srv -ErrorAction SilentlyContinue
    Remove-Job $srv -Force -ErrorAction SilentlyContinue
  }
  Remove-Item $tmp -Recurse -Force -ErrorAction SilentlyContinue
}

Write-Host "[*] Bitti. Panel: http://$ModemIP`:5000"
if (-not $NoInstall) { Write-Host "[*] Config sablonsa sunucu/UUID gir, sonra: reboot" }
