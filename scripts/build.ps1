<#
  ZLTX28-5GLAB - Derleme betigi (Windows host -> linux/arm64 modem + Windows x28serve).
  Kullanim:
    powershell -ExecutionPolicy Bypass -File .\scripts\build.ps1
#>
$ErrorActionPreference = "Stop"

function Find-Go {
  $cmd = Get-Command go -ErrorAction SilentlyContinue
  if ($cmd) { return $cmd.Source }
  $candidates = @(
    (Join-Path $env:LOCALAPPDATA "GoPortable\go\bin\go.exe"),
    "C:\Go\bin\go.exe",
    "C:\Program Files\Go\bin\go.exe",
    (Join-Path $env:USERPROFILE "go\bin\go.exe")
  )
  foreach ($p in $candidates) {
    if ($p -and (Test-Path $p)) { return $p }
  }
  throw "go.exe bulunamadi. PATH'e ekleyin veya GoPortable kurun."
}

$go = Find-Go
$repoRoot = Split-Path -Parent $PSScriptRoot

$origGOOS = $env:GOOS
$origGOARCH = $env:GOARCH
$origCGO = $env:CGO_ENABLED

Push-Location $repoRoot
try {
  Write-Host "[*] Go: $go"
  & $go version
  if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

  New-Item -ItemType Directory -Force -Path (Join-Path $repoRoot "deploy\bin") | Out-Null
  New-Item -ItemType Directory -Force -Path (Join-Path $repoRoot "dist") | Out-Null

  # 1) Cross-compile x28panel for ZLT X28 (linux/arm64, static)
  Write-Host "[*] Derleniyor: cmd/x28panel (linux/arm64, CGO_ENABLED=0) -> deploy/bin/x28panel"
  $env:GOOS = "linux"
  $env:GOARCH = "arm64"
  $env:CGO_ENABLED = "0"
  & $go build -trimpath -ldflags "-s -w" -o "deploy/bin/x28panel" "./cmd/x28panel"
  if ($LASTEXITCODE -ne 0) { throw "x28panel derlemesi basarisiz (kod: $LASTEXITCODE)" }

  # 2) Build x28serve for host
  Write-Host "[*] Derleniyor: cmd/x28serve (host) -> dist/x28serve.exe"
  Remove-Item Env:GOOS -ErrorAction SilentlyContinue
  Remove-Item Env:GOARCH -ErrorAction SilentlyContinue
  $env:CGO_ENABLED = "0"
  & $go build -trimpath -ldflags "-s -w" -o "dist/x28serve.exe" "./cmd/x28serve"
  if ($LASTEXITCODE -ne 0) { throw "x28serve derlemesi basarisiz (kod: $LASTEXITCODE)" }

  # 3) MD5 checksums
  Write-Host ""
  Write-Host "=== MD5 Checksums ==="
  $targets = @("deploy/bin/x28panel")
  $tpDir = Join-Path $repoRoot "third_party"
  if (Test-Path $tpDir) {
    Get-ChildItem -Path $tpDir -File | Sort-Object Name | ForEach-Object {
      $targets += ("third_party/" + $_.Name)
    }
  }
  if (Test-Path (Join-Path $repoRoot "dist/x28serve.exe")) {
    $targets += "dist/x28serve.exe"
  }

  foreach ($rel in $targets) {
    $full = Join-Path $repoRoot $rel
    if (Test-Path $full) {
      $hash = (Get-FileHash -Algorithm MD5 -Path $full).Hash.ToLowerInvariant()
      $size = (Get-Item $full).Length
      Write-Host ("{0}  {1,10} B  {2}" -f $hash, $size, $rel)
    }
  }
  Write-Host "[*] Derleme tamamlandi."
} finally {
  if ($null -eq $origGOOS) { Remove-Item Env:GOOS -ErrorAction SilentlyContinue } else { $env:GOOS = $origGOOS }
  if ($null -eq $origGOARCH) { Remove-Item Env:GOARCH -ErrorAction SilentlyContinue } else { $env:GOARCH = $origGOARCH }
  if ($null -eq $origCGO) { Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue } else { $env:CGO_ENABLED = $origCGO }
  Pop-Location
}
