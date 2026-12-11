# MANIFEST — ZLTX28-5GLAB-v2 binary sürümleri ve bütünlük (birebir doğrulama)

Üçüncü parti binary'ler (`third_party/`) ZLT X28 modeminden byte-byte alınmıştır; `deploy/bin/x28panel` sıfır dış bağımlılıklı Go monoreposundan (`./cmd/x28panel`) çapraz derlenmiştir. Tüm dosyalar MD5 ile doğrulandı.

## Sistem

| | |
|---|---|
| Cihaz | ZLT X28 (5G CPE), Quectel RG500L-EU (MediaTek) |
| Firmware | OpenWrt 19.07-SNAPSHOT r0-62481724 |
| Hedef | mt6890 / evb6890v1_64_cpe_nand |
| Mimari | aarch64_cortex-a55_neon-vfpv4 |
| Kernel | Linux 4.19.205 SMP aarch64 |
| CPU | ARMv8 Cortex-A55 ×4 |
| /data | ubi1_2, 287 MB (bu paket ~66 MB) |

## Binary MD5 (md5sum ile doğrula)

| Dosya | Boyut (B) | MD5 | Kaynak/Sürüm |
|---|---|---|---|
| `third_party/xray.bin` | 32964732 | `9563da4f627e2a569601b3ff21646d5b` | Xray-core 26.11.9 (go1.27.3, linux/arm64) |
| `third_party/geoip.dat` | 16475153 | `c00bf33827b975b3bc3752c7e2466985` | xray geoip verisi |
| `third_party/geosite.dat` | 11432220 | `d3369d1a2403a1b119ab0f474ae4e7ed` | xray geosite verisi |
| `third_party/hev-socks5-tunnel` | 395344 | `d2173a73862860a9ade032806a411ebe` | hev-socks5-tunnel (arm64) |
| `deploy/bin/x28panel` | 7733408 | `a8e8ba7023971c5df4e98acfd3b5a553` | `cmd/x28panel` (go1.27.4, stdlib-only + `//go:embed web.FS`, linux/arm64) |

Doğrulama (PC'de veya modem kurulum klasöründe):
```sh
md5sum third_party/xray.bin third_party/geoip.dat \
       third_party/geosite.dat third_party/hev-socks5-tunnel \
       deploy/bin/x28panel
```

## x28panel ve x28serve yeniden derleme

Otomatik derleme + MD5 çıktısı (`GoPortable` dahil otomatik Go tespiti):
```powershell
.\scripts\build.ps1
```

Elle çapraz derleme (`go1.27.4`, sıfır dış bağımlılık):
```powershell
$env:GOOS="linux"; $env:GOARCH="arm64"; $env:CGO_ENABLED="0"
go build -trimpath -ldflags "-s -w" -o deploy/bin/x28panel ./cmd/x28panel
```

Testler:
```powershell
.\scripts\test.ps1
```
