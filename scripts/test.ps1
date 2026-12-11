<#
  ZLTX28-5GLAB - Test ve statik analiz betigi (go vet + go test).
  Kullanim:
    powershell -ExecutionPolicy Bypass -File .\scripts\test.ps1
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

Push-Location $repoRoot
try {
  Write-Host "[*] Go: $go"
  & $go version
  if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

  Write-Host "[*] Running: go vet ./..."
  & $go vet ./...
  if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

  Write-Host "[*] Running: go test -v ./..."
  & $go test -v ./...
  if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

  Write-Host "[*] Tum testler basarili."
} finally {
  Pop-Location
}
