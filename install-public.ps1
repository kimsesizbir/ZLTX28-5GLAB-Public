<#
  ZLTX28-5GLAB (PUBLIC) - Tek Tik Kurulum (Windows PowerShell, PC'den modeme).

  Public GitHub Release paketini indirir -> PC'den LAN uzerinden modeme
  aktarir (HTTP :8099) -> modemde install.sh calistirir.
  GitHub girisi (gh) gerekmez; modem HTTPS yapamadigi icin transfer LAN HTTP'dir.

  Tek satir (PowerShell):
    irm https://raw.githubusercontent.com/kimsesizbir/ZLTX28-5GLAB-Public/main/install-public.ps1 | iex

  Parametreli:
    .\install-public.ps1                      # 192.168.70.1'e tam kurulum
    .\install-public.ps1 -ModemIP 192.168.1.1 # farkli modem IP'si
    .\install-public.ps1 -NoInstall           # sadece aktar, install.sh CALISTIRMA

  Kurulumdan sonra: http://<modemIP>:5000 lisans sayfasi acilir.
  Lisans anahtarinizi https://license.ddgn.shop uzerinden alip girin -
  anahtar dogrulanmadan panel/Xray calismaz (sadece online dogrulama).
#>
param(
  [string]$ModemIP = "192.168.70.1",
  [string]$Repo    = "kimsesizbir/ZLTX28-5GLAB-Public",
  [string]$Tag     = "",           # bos = latest release
  [int]$Port       = 8099,
  [switch]$NoInstall
)
$ErrorActionPreference = "Stop"

# 1) PC'nin modeme giden LAN IP'si
$pcip = (Find-NetRoute -RemoteIPAddress $ModemIP -ErrorAction SilentlyContinue | Select-Object -First 1).IPAddress
if (-not $pcip) { throw "Modeme ($ModemIP) giden yerel IP bulunamadi - ag baglantisini kontrol edin" }
Write-Host "[*] PC IP: $pcip  ->  Modem: $ModemIP"

$tmp = Join-Path $env:TEMP ("zltx28pub_" + [guid]::NewGuid().ToString("N").Substring(0, 8))
New-Item -ItemType Directory -Force -Path $tmp | Out-Null
$srv = $null

try {
  # 2) Public release paketini indir (gh/giris gerekmez)
  $tar = Join-Path $tmp "pkg.tgz"
  if ($Tag) {
    $url = "https://github.com/$Repo/releases/download/$Tag/zltx28-5glab.tar.gz"
  } else {
    $url = "https://github.com/$Repo/releases/latest/download/zltx28-5glab.tar.gz"
  }
  Write-Host "[*] Paket indiriliyor: $url"
  & curl.exe -fsSL -o $tar $url
  if ($LASTEXITCODE -ne 0 -or -not (Test-Path $tar) -or (Get-Item $tar).Length -eq 0) {
    throw "Release paketi indirilemedi (curl kod: $LASTEXITCODE). Once https://github.com/$Repo/releases adresinde release var mi kontrol edin."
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

  $runline = if ($NoInstall) {
    'echo "[NoInstall] install.sh CALISTIRILMADI - /tmp/zltx28 hazir"'
  } else {
    "sh install.sh"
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
  Tn $script 180000 | ForEach-Object { Write-Host $_ }
} finally {
  if ($srv) {
    Stop-Job $srv -ErrorAction SilentlyContinue
    Remove-Job $srv -Force -ErrorAction SilentlyContinue
  }
  Remove-Item $tmp -Recurse -Force -ErrorAction SilentlyContinue
}

Write-Host "[*] Bitti. Lisans: http://$ModemIP`:5000  (panel lisans sayfasini acar, anahtari girin)"
