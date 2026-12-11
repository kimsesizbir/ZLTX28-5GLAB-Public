/* TTL pinning (XFUSE_TTL_PATCH + XFUSE_TTL_PATCH2: WAN mangle via ttl.cgi, legacy config cleanup) */

function onTTL(v){
  var n = parseInt(v);
  var d = document.getElementById('ttlDisp');
  if(!isNaN(n) && n >= 1 && n <= 255){
    ttlVal = n;
    if(d) d.textContent = n;
  } else {
    ttlVal = null;
    if(d) d.textContent = '-';
  }
}

function loadTTL(){
  fetch('/ttl.cgi?a=status')
    .then(function(r){ return r.json(); })
    .then(function(d){
      var ti = document.getElementById('ttlInp');
      var td = document.getElementById('ttlDisp');
      var dotEl = document.getElementById('ttlDot');
      /* Sadece nftables gercekten aktifse goster; kapaliysa bos birak */
      if(d.active && d.ttl && d.ttl !== 'off'){
        ttlVal = parseInt(d.ttl);
        if(ti) ti.value = d.ttl;
        if(td) td.textContent = d.ttl;
        if(dotEl) dotEl.classList.add('on');
      } else {
        ttlVal = null;
        if(ti) ti.value = '';
        if(td) td.textContent = '\u2014';
        if(dotEl) dotEl.classList.remove('on');
      }
    })
    .catch(function(){});
}
window.loadTTL = loadTTL;

function applyTTL(){
  var el = document.getElementById('ttlInp');
  var v = el ? parseInt(el.value) : ttlVal;
  if(isNaN(v)) v = ttlVal;
  if(!v || v < 1 || v > 255){ return; }
  ttlVal = v;
  /* Sadece nftables (WAN mangle) - config.json'a KESINLIKLE yazilmaz */
  fetch('/ttl.cgi?a=set&v=' + v)
    .then(function(r){ return r.json(); })
    .then(function(d){
      if(d.ok){
        var td = document.getElementById('ttlDisp'); if(td) td.textContent = v;
        var dotEl = document.getElementById('ttlDot'); if(dotEl) dotEl.classList.add('on');
        try{ localStorage.setItem('xfuse_ttl', String(v)); }catch(e){}
      }
    })
    .catch(function(){});
}
window.applyTTL = applyTTL;

function offTTL(){
  /* 1. nftables kurali + kayitli deger dosyasini sil */
  fetch('/ttl.cgi?a=off').then(function(r){ return r.json(); }).catch(function(){});
  /* 2. ekrani temizle */
  var td = document.getElementById('ttlDisp'); if(td) td.textContent = '\u2014';
  var ti = document.getElementById('ttlInp'); if(ti) ti.value = '';
  var dotEl = document.getElementById('ttlDot'); if(dotEl) dotEl.classList.remove('on');
  ttlVal = null;
  try{ localStorage.removeItem('xfuse_ttl'); }catch(e){}
  /* 3. eski config.json'da policy.system.ttl kalmissa temizle */
  fetch('/config.json?t=' + Date.now())
    .then(function(r){ return r.json(); })
    .then(function(cfg){
      if(cfg && cfg.policy && cfg.policy.system && cfg.policy.system.ttl !== undefined){
        delete cfg.policy.system.ttl;
        if(cfg.policy.system && Object.keys(cfg.policy.system).length === 0) delete cfg.policy.system;
        if(cfg.policy && Object.keys(cfg.policy).length === 0) delete cfg.policy;
        fetch('/cmd.cgi?a=save_config', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(cfg, null, 2)
        });
      }
    })
    .catch(function(){});
}
window.offTTL = offTTL;
