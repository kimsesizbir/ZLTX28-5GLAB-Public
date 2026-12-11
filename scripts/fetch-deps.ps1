<#
  ZLTX28-5GLAB - Sabitlenmis (pinned) ucuncu parti bagimlilik indirme/dogrulama.
  Bagimlilik politikasi: docs/DEPENDENCIES.md (sifir Go/npm bagimliligi,
  repodaki binary'ler surum+MD5 ile sabitli; runtime'da "latest" cekilmez).

  Kullanim:
    powershell -ExecutionPolicy Bypass -File .\scripts\fetch-deps.ps1            # sadece indir + MD5 kontrol (kurma)
    powershell -ExecutionPolicy Bypass -File .\scripts\fetch-deps.ps1 -Install   # MD5 tutanlari third_party/ altina kopyala
  MD5 uyumsuzlugu bilincli bir bagimlilik guncellemesidir: once asagidaki
  sabitleri ve MANIFEST.md / docs/DEPENDENCIES.md'yi yeni degerlerle guncelleyin.
#>
param([switch]$Install)
$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
$tpDir    = Join-Path $repoRoot "third_party"

$deps = @(
  @{
    Name     = "xray.bin"
    Url      = "https://github.com/XTLS/Xray-core/releases/download/v26.11.9/Xray-linux-arm64-v8a.zip"
    Expected = "9563da4f627e2a569601b3ff21646d5b"
    ZipInner = "xray"
  },
  @{
    Name     = "geoip.dat"
    Url      = "https://github.com/Loyalsoldier/v2ray-rules-dat/releases/download/202611112204/geoip.dat"
    Expected = "c00bf33827b975b3bc3752c7e2466985"
  },
  @{
    Name     = "geosite.dat"
    Url      = "https://github.com/Loyalsoldier/v2ray-rules-dat/releases/download/202611072203/geosite.dat"
    Expected = "d3369d1a2403a1b119ab0f474ae4e7ed"
  },
  @{
    Name     = "hev-socks5-tunnel"
    Url      = "https://github.com/heiher/hev-socks5-tunnel/releases/download/2.14.4/hev-socks5-tunnel-linux-arm64"
    Expected = "d2173a73862860a9ade032806a411ebe"
  }
)

$tmp = Join-Path $env:TEMP ("zltx28-deps-" + [guid]::NewGuid().ToString("N").Substring(0, 8))
New-Item -ItemType Directory -Force -Path $tmp | Out-Null
$mismatch = 0

try {
  foreach ($dep in $deps) {
    Write-Host "[*] $($dep.Name): $($dep.Url)"
    $download = Join-Path $tmp ([IO.Path]::GetFileName($dep.Url))
    & curl.exe -fsSL -o $download $dep.Url
    if ($LASTEXITCODE -ne 0) { throw "indirme basarisiz: $($dep.Name) (curl kod: $LASTEXITCODE)" }

    $candidate = $download
    if ($dep.ZipInner) {
      $extractDir = Join-Path $tmp ($dep.Name + "-zip")
      Expand-Archive -Path $download -DestinationPath $extractDir -Force
      $candidate = Get-ChildItem -Path $extractDir -Recurse -File -Filter $dep.ZipInner | Select-Object -First 1 -ExpandProperty FullName
      if (-not $candidate) { throw "zip icinde '$($dep.ZipInner)' bulunamadi: $($dep.Name)" }
    }

    $actual = (Get-FileHash -Algorithm MD5 $candidate).Hash.ToLowerInvariant()
    $size   = (Get-Item $candidate).Length
    if ($actual -eq $dep.Expected) {
      Write-Host "    OK    md5=$actual ($size B)"
      if ($Install) {
        Copy-Item $candidate (Join-Path $tpDir $dep.Name) -Force
        Write-Host "    KURULDU -> third_party/$($dep.Name)"
      }
    } else {
      $mismatch++
      Write-Host "    UYUMSUZ md5=$actual ($size B) beklenen=$($dep.Expected)"
      Write-Host "    (bilincli guncelleme ise fetch-deps.ps1 + MANIFEST.md + docs/DEPENDENCIES.md sabitlerini yenileyin)"
    }
  }
} finally {
  Remove-Item $tmp -Recurse -Force -ErrorAction SilentlyContinue
}

if ($mismatch -gt 0) {
  throw "$mismatch bagimliliktan MD5 uyumsuz - kurulum yapilmadi (bkz. yukarisi)"
}
Write-Host "[*] Tum bagimliliklar MD5 ile dogrulandi."
if (-not $Install) { Write-Host "[*] Kurmak icin: .\scripts\fetch-deps.ps1 -Install" }


