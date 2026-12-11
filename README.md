# ZLT X28 5G LAB — Dağıtım Sayfası

**ZLT X28 (OpenWrt 19.07, linux/arm64) için Go yönetim paneli, Xray/TProxy/TUN yığını
ve gömülü web arayüzü.**

> Bu repo **açık kaynak değildir** ve kaynak kod içermez. Amacı yalnızca
> derlenmiş sürümlerin dağıtımı ve ürün tanıtımıdır. Tüm hakları saklıdır.

## Öne çıkanlar

- Tek statik binary panel (`:5000`): istatistik/sinyal, bant+TTL kontrolü,
  profil yönetimi, loglar ve modem hakkında — hepsi gömülü arayüzle, ekstra
  kurulum gerekmez.
- Xray (VLESS/VMess/Trojan, WS/gRPC/Reality) + **TProxy (TCP)** ve **TUN (UDP)**
  üzerinden tüm LAN trafiği; konfigürasyon şablonları ve açılış entegrasyonu hazır.
- Bekçi/watchdog: açılışta otomatik başlatma, çökme gözcüsü ve acil yedek modu.
- **Sadece online lisans doğrulama** (bkz. aşağıda) ve opsiyonel panel Basic Auth.

## İndirme

Hazır sürümler [Releases](https://github.com/kimsesizbir/ZLTX28-5GLAB-Public/releases)
sayfasındadır:

- `zltx28-5glab.tar.gz` — tam kurulum paketi (panel + Xray + TUN + web)
- `x28panel-linux-arm64` — yalnızca panel binary'si
- `SHA256SUMS` — bütünlük özetleri

## Tek tık kurulum (Windows PowerShell)

GitHub girişi **gerekmez**. Tek satır, release paketini indirir ve LAN üzerinden
modeme kurar:

```powershell
irm https://raw.githubusercontent.com/kimsesizbir/ZLTX28-5GLAB-Public/main/install-public.ps1 | iex
```

Farklı modem IP'si için dosyayı indirip çalıştırın:
`.\install-public.ps1 -ModemIP 192.168.1.1`

Güvenli test (kurma, sadece modeme aktar): `.\install-public.ps1 -NoInstall`

> Modemin HTTPS yapamadığı için ilk transfer PC→modem LAN HTTP ile olur;
> kurulum sonrası modem kendi kendine yeten hâle gelir.

## Lisans (online zorunlu)

Kurulumdan sonra panel `http://<modemIP>:5000` adresinde **lisans giriş sayfasını**
açar. Lisans anahtarı girilip [license.ddgn.shop](https://license.ddgn.shop)
üzerinden **online** doğrulanmadan panel/Xray çalışmaz (çevrimdışı kullanım yoktur).

- Anahtar edinme: https://license.ddgn.shop
- CLI alternatifi: `x28panel license set <key>`

## Gereksinimler

- ZLT X28 modem (OpenWrt 19.07, mt6890, aarch64) ve root telnet/SSH erişimi
- PC tarafında: Windows + PowerShell (tek tık kurulum için)
- Aktif internet bağlantısı (lisans doğrulaması için modemde WAN/5G)
