package handlers

import "net/http"

// licenseHTML is a self-contained gate page: while unlicensed it is the
// only reachable UI, so it must not depend on any panel static assets.
const licenseHTML = `<!DOCTYPE html>
<html lang="tr">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>ZLT X28 - Lisans Dogrulama</title>
<style>
  *{box-sizing:border-box}
  body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#0b0e14;color:#e6edf3;font-family:system-ui,-apple-system,Segoe UI,Roboto,sans-serif;padding:16px}
  .card{width:100%;max-width:440px;background:#11161f;border:1px solid #263043;border-radius:14px;padding:28px 24px;box-shadow:0 12px 40px rgba(0,0,0,.45)}
  h1{font-size:19px;margin:0 0 6px}
  p.sub{color:#8ea0b5;font-size:13px;margin:0 0 18px;line-height:1.5}
  label{display:block;font-size:12px;color:#8ea0b5;margin:14px 0 6px}
  input{width:100%;padding:11px 12px;border-radius:9px;border:1px solid #2b3a50;background:#0d131d;color:#e6edf3;font-size:14px;letter-spacing:.04em}
  input:focus{outline:none;border-color:#34d399}
  button{width:100%;margin-top:18px;padding:12px;border:0;border-radius:9px;background:#34d399;color:#04130d;font-size:14px;font-weight:700;cursor:pointer}
  button:disabled{opacity:.55;cursor:wait}
  .meta{font-size:11px;color:#62748c;margin-top:16px;line-height:1.7;word-break:break-all}
  .err{display:none;margin-top:14px;padding:10px 12px;border-radius:9px;background:rgba(255,83,112,.12);border:1px solid rgba(255,83,112,.35);color:#ff8fa3;font-size:13px;line-height:1.45}
  .ok{display:none;margin-top:14px;padding:10px 12px;border-radius:9px;background:rgba(77,184,116,.12);border:1px solid rgba(77,184,116,.35);color:#7dd99a;font-size:13px}
</style>
</head>
<body>
  <div class="card">
    <h1>Lisans Dogrulamasi Gerekli</h1>
    <p class="sub">Bu panel yalnizca online lisans dogrulamasi ile calisir. Devam etmek icin lisans anahtarinizi girin; dogrulama basarili olunca panel acilir.</p>
    <form id="licForm">
      <label for="licKey">Lisans Anahtari</label>
      <input id="licKey" type="text" autocomplete="off" placeholder="XXXX-XXXX-XXXX-XXXX" required>
      <button id="licBtn" type="submit">Aktive Et</button>
    </form>
    <div class="err" id="licErr"></div>
    <div class="ok" id="licOk">Lisans dogrulandi, panel aciliyor...</div>
    <div class="meta" id="licMeta"></div>
  </div>
<script>
(function(){
  var form=document.getElementById('licForm'), keyEl=document.getElementById('licKey'),
      btn=document.getElementById('licBtn'), err=document.getElementById('licErr'),
      ok=document.getElementById('licOk'), meta=document.getElementById('licMeta');
  function showErr(m){ err.textContent=m; err.style.display='block'; ok.style.display='none'; }
  function loadStatus(){
    fetch('/cmd.cgi?a=license_status&_='+Date.now()).then(function(r){return r.json();}).then(function(d){
      if(d.licensed){ location.href='/'; return; }
      meta.textContent='Kurulum: '+(d.install_id||'-')+' | Donanim: '+((d.hwid||'').substring(0,12)+'...')+' | Sunucu: '+(d.server||'-');
      if(d.error) showErr(d.error);
      if(d.has_key){ keyEl.placeholder='Kayitli anahtar var - yenisi icin yazin'; }
    }).catch(function(){});
  }
  form.addEventListener('submit',function(e){
    e.preventDefault();
    var key=keyEl.value.trim();
    if(!key){ showErr('Lisans anahtari girin.'); return; }
    btn.disabled=true; err.style.display='none';
    fetch('/cmd.cgi?a=license_activate',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({key:key})})
      .then(function(r){return r.json();})
      .then(function(d){
        btn.disabled=false;
        if(d.licensed){ ok.style.display='block'; setTimeout(function(){location.href='/';},700); }
        else showErr(d.msg||d.error||'Dogrulama basarisiz. Internet baglantinizi kontrol edin.');
      })
      .catch(function(){ btn.disabled=false; showErr('Programa ulasilamadi. Internet baglantinizi kontrol edin.'); });
  });
  loadStatus();
})();
</script>
</body>
</html>`

// NewLicensePage serves the self-contained license gate page at /license.
func NewLicensePage() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(licenseHTML))
	})
}
