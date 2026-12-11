/* Profiles: CRUD, config.json sync, card rendering, edit modal, and TCP ping (URI logic in profiles-uri.js) */

/* No shipped sample profiles: the modem-side profiles.json is the only
   authority (no fake relay hosts baked into the UI bundle). */
var profiles = [];

var _PROF_PROTO_COLORS = { vless: '#4db874', vmess: '#5b8fe6', trojan: '#ff9c3c' };
var _PROF_NET_COLORS = { ws: '#7c6fe6', grpc: '#2aa8ff', tcp: '#9ca3af', h2: '#e67c6f', kcp: '#ff9c3c', quic: '#4db874' };

function saveProfiles(){
  var json = JSON.stringify(profiles);
  fetch('/cmd.cgi?a=save_profiles', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: json
  }).catch(function(){});
}

function loadProfiles(){
  /* Otoriter kaynak: modem dosyasi (localStorage'da profil kopyasi tutulmaz) */
  fetch('/profiles.json?_=' + Date.now())
    .then(function(r){ return r.json(); })
    .then(function(p){
      if(Array.isArray(p) && p.length){
        profiles = p;
        updateHero();
        renderProfs();
      }
    })
    .catch(function(){});
}

function updateHero(){
  var p = profiles.filter(function(x){ return x.active; })[0] || profiles[0];
  if(!p) return;
  var n = document.getElementById('heroName');
  var a = document.getElementById('heroAddr');
  var pr = document.getElementById('heroProto');
  if(n) n.textContent = p.name || '-';
  if(a) a.textContent = p.addr || p.meta || '-';
  if(pr) pr.textContent = (p.type || p.proto || 'VLESS').toUpperCase();
}

function applyProfileToConfig(i, cb){
  var p = profiles[i];
  if(!p || !p.link){ if(cb) cb(false); return; }
  var f = xfParse(p.link);
  if(!f){ toast('Link cozulemedi', 'err'); if(cb) cb(false); return; }
  fetch('/config.json?t=' + Date.now())
    .then(function(r){ return r.json(); })
    .then(function(cfg){
      if(!cfg.outbounds) cfg.outbounds = [];
      var ob = xfBuildOutbound(f);
      var found = false;
      for(var k = 0; k < cfg.outbounds.length; k++){
        if(cfg.outbounds[k].tag === 'proxy'){ cfg.outbounds[k] = ob; found = true; break; }
      }
      if(!found) cfg.outbounds.unshift(ob);
      var body = JSON.stringify(cfg, null, 2);
      var ced = document.getElementById('cfgEd');
      if(ced) ced.value = body;
      fetch('/cmd.cgi?a=save_config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: body
      })
        .then(function(r){ return r.json(); })
        .then(function(d){
          if(d.ok){
            pushLog('OK', 'config guncellendi (' + f.proto + ' ' + f.net + ' ' + f.security + ')');
            if(cb) cb(true);
          } else {
            toast('Config kaydedilemedi', 'err');
            if(cb) cb(false);
          }
        })
        .catch(function(){ toast('Kayit hatasi', 'err'); if(cb) cb(false); });
    })
    .catch(function(){ toast('config.json okunamadi', 'err'); if(cb) cb(false); });
}
window.applyProfileToConfig = applyProfileToConfig;

function reconnectProf(i){
  toast('Yeniden baglaniliyor...', 'warn');
  pushLog('INFO', 'Profil yeniden uygulan\u0131yor: ' + profiles[i].name);
  applyProfileToConfig(i, function(ok){
    if(ok){
      callCmd('restart', function(d){
        if(d && d.ok){
          setTimeout(function(){ running = true; }, 2000);
          toast('Baglandi: ' + profiles[i].name, 'ok');
          pushLog('OK', 'Xray yeniden baslatildi');
        } else {
          toast('Restart hatasi', 'err');
          pushLog('ERR', 'Restart basarisiz');
        }
      });
    } else {
      pushLog('ERR', 'Config uygulanamadi');
    }
  });
}
window.reconnectProf = reconnectProf;

/* Final actProf (XFUSE_FINAL) */
function actProf(i){
  try{
    profiles.forEach(function(p, j){ p.active = (j === i); });
    if(typeof updateHero === 'function') updateHero();
    if(typeof renderProfs === 'function') renderProfs();
    if(typeof saveProfiles === 'function') saveProfiles();
  }catch(e){}
  if(typeof toast === 'function') toast('Baglaniliyor...', 'warn');
  var p = profiles[i];
  if(!p){ if(typeof toast === 'function') toast('Profil bulunamadi', 'err'); return; }
  var f = xfParse(p.link);
  if(!f){ if(typeof toast === 'function') toast('Link cozulemedi', 'err'); return; }
  if(typeof pushLog === 'function') pushLog('INFO', 'Baglaniliyor: ' + f.proto + ' ' + f.net + ' ' + f.security + ' pbk=' + f.pbk.substring(0, 8) + '...');
  fetch('/config.json?t=' + Date.now())
    .then(function(r){ return r.json(); })
    .then(function(cfg){
      if(!cfg.outbounds) cfg.outbounds = [];
      var ob = xfBuildOutbound(f);
      var found = false;
      for(var k = 0; k < cfg.outbounds.length; k++){
        if(cfg.outbounds[k].tag === 'proxy'){ cfg.outbounds[k] = ob; found = true; break; }
      }
      if(!found) cfg.outbounds.unshift(ob);
      var body = JSON.stringify(cfg, null, 2);
      var ed = document.getElementById('cfgEd');
      if(ed) ed.value = body;
      fetch('/cmd.cgi?a=save_config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: body
      })
        .then(function(r){ return r.json(); })
        .then(function(d){
          if(d.ok){
            if(typeof pushLog === 'function') pushLog('OK', 'config guncellendi (' + f.proto + ' ' + f.net + ' ' + f.security + ')');
            if(typeof callCmd === 'function') callCmd('restart', function(rd){
              if(rd && rd.ok){
                setTimeout(function(){ if(typeof running !== 'undefined') running = true; }, 2000);
                if(typeof toast === 'function') toast('Baglandi: ' + p.name, 'ok');
              } else {
                if(typeof toast === 'function') toast('Restart hatasi', 'err');
              }
            });
          } else {
            if(typeof toast === 'function') toast('Config kaydedilemedi', 'err');
          }
        })
        .catch(function(){ if(typeof toast === 'function') toast('Kayit hatasi', 'err'); });
    })
    .catch(function(){ if(typeof toast === 'function') toast('config.json okunamadi', 'err'); });
}
window.actProf = actProf;

/* Final addProf (XFUSE_PARSE_GLOBAL) */
function addProf(){
  var lv = document.getElementById('profLink');
  if(!lv) return;
  var link = lv.value.trim();
  if(!link){ if(typeof toast === 'function') toast('Link girin', 'err'); return; }
  var hi = link.lastIndexOf('#');
  var name = hi > -1 && hi < link.length - 1 ? decodeURIComponent(link.substring(hi + 1)) : '';
  var f = xfParse(link);
  if(!name) name = f ? (f.addr + ':' + f.port) : 'Profil_' + (profiles.length + 1);
  var pm = _mkMeta(f);
  profiles.push({
    name: name, link: link,
    meta: pm ? pm.meta : link.substring(0, 40),
    ping: '-', active: false,
    addr: pm ? pm.addr : 'custom'
  });
  if(typeof pushLog === 'function') pushLog('INFO', 'Eklendi: ' + name + (f ? ' pbk=' + f.pbk.substring(0, 6) : ''));
  if(typeof toast === 'function') toast(name + ' eklendi', 'ok');
  if(typeof renderProfs === 'function') renderProfs();
  lv.value = '';
  if(typeof saveProfiles === 'function') saveProfiles();
}
window.addProf = addProf;

function delProf(i){
  if(profiles.length <= 1){ toast('En az bir profil olmali', 'err'); return; }
  var was = profiles[i].active;
  profiles.splice(i, 1);
  if(was && profiles.length > 0) profiles[0].active = true;
  renderProfs();
  saveProfiles();
  if(was && profiles.length > 0) window.actProf(0);
}

function xfPaste(){
  var inp = document.getElementById('profLink');
  if(!inp) return;
  if(navigator.clipboard && navigator.clipboard.readText){
    navigator.clipboard.readText().then(function(t){ inp.value = t.trim(); }).catch(function(){ toast('Pano izni gerekli', 'err'); });
  } else {
    toast('Tarayici panodan okuyamiyor', 'err');
  }
}
window.xfPaste = xfPaste;

/* Profile card renderer (XFUSE_PROF_REDESIGN + XFUSE_FIXES type=button) */
function _profChip(label, color){
  var s = document.createElement('span');
  s.style.cssText = 'font-size:10px;font-weight:700;padding:3px 9px;border-radius:20px;background:' + color + '22;border:1px solid ' + color + '55;color:' + color + ';letter-spacing:.3px';
  s.textContent = label;
  return s;
}

function _profBtn(label, bg, bc, fc, fn){
  var b = document.createElement('button');
  b.type = 'button';
  b.style.cssText = 'flex:1;padding:9px 0;background:' + bg + ';border:1px solid ' + bc + ';border-radius:9px;color:' + fc + ';font-size:12px;font-weight:600;cursor:pointer;transition:opacity .15s';
  b.textContent = label;
  b.onclick = fn;
  return b;
}

function renderProfs(){
  var c = document.getElementById('profList');
  if(!c) return;
  if(profiles.length === 0){
    c.innerHTML = '<div style="text-align:center;padding:36px 16px;color:var(--tx3);font-size:13px">Henuz profil yok.<br>Yukaridan link yapistirip Ekle ye basin.</div>';
    return;
  }
  c.innerHTML = '';
  profiles.forEach(function(p, i){
    var f = xfParse(p.link || '');
    var proto = (f ? f.proto : 'vless').toLowerCase();
    var net = (f ? f.net : 'ws') || 'tcp';
    var sec = f ? f.security : 'none';
    var pc = _PROF_PROTO_COLORS[proto] || '#9ca3af';
    var nc = _PROF_NET_COLORS[net] || '#9ca3af';

    var card = document.createElement('div');
    card.style.cssText = 'position:relative;background:' + (p.active ? 'rgba(77,184,116,0.05)' : 'rgba(255,255,255,0.02)') + ';border:1px solid ' + (p.active ? 'rgba(77,184,116,0.38)' : 'rgba(255,255,255,0.07)') + ';border-radius:14px;padding:14px 15px 13px 20px;margin-bottom:10px;overflow:hidden';

    var bar = document.createElement('div');
    bar.style.cssText = 'position:absolute;left:0;top:12px;bottom:12px;width:3px;background:' + pc + ';border-radius:0 3px 3px 0';
    card.appendChild(bar);

    var wrap = document.createElement('div');
    var tr = document.createElement('div');
    tr.style.cssText = 'display:flex;align-items:center;justify-content:space-between;margin-bottom:5px';
    var nm = document.createElement('div');
    nm.style.cssText = 'font-size:14px;font-weight:600;color:var(--tx);max-width:220px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap';
    nm.textContent = p.name;
    tr.appendChild(nm);
    if(p.active){
      var ab = document.createElement('span');
      ab.style.cssText = 'background:rgba(77,184,116,0.12);border:1px solid rgba(77,184,116,0.38);color:#4db874;font-size:10px;font-weight:700;padding:3px 9px;border-radius:20px;letter-spacing:.4px';
      ab.textContent = 'AKTIF';
      tr.appendChild(ab);
    }
    wrap.appendChild(tr);

    var addr = document.createElement('div');
    addr.style.cssText = 'font-size:11px;color:var(--tx3);margin-bottom:9px;font-family:var(--mono)';
    addr.textContent = (f ? f.addr : (p.addr || '?')) + ':' + (f ? f.port : '?');
    wrap.appendChild(addr);

    var ch = document.createElement('div');
    ch.style.cssText = 'display:flex;gap:5px;flex-wrap:wrap;margin-bottom:12px';
    ch.appendChild(_profChip(proto.toUpperCase(), pc));
    ch.appendChild(_profChip(net.toUpperCase(), nc));
    if(sec && sec !== 'none') ch.appendChild(_profChip(sec.toUpperCase(), sec === 'reality' ? '#f59e0b' : '#5b8fe6'));
    var ps = document.createElement('span');
    ps.id = 'pp' + i;
    ps.style.cssText = 'font-size:10px;font-weight:600;padding:3px 9px;border-radius:20px;background:rgba(255,255,255,0.04);border:1px solid rgba(255,255,255,0.08);color:' + (p.ping === '-' ? 'var(--tx3)' : '#4db874');
    ps.textContent = p.ping;
    ch.appendChild(ps);
    wrap.appendChild(ch);

    var br = document.createElement('div');
    br.style.cssText = 'display:flex;gap:6px';
    if(p.active){
      var cb = document.createElement('button');
      cb.type = 'button';
      cb.style.cssText = 'flex:1;padding:9px 0;background:rgba(77,184,116,0.1);border:1px solid rgba(77,184,116,0.3);border-radius:9px;color:#4db874;font-size:12px;font-weight:700;cursor:pointer';
      cb.textContent = 'Bagli \u21ba';
      cb.title = 'Yeniden uygula';
      cb.onclick = (function(x){ return function(){ window.actProf(x); }; })(i);
      br.appendChild(cb);
    } else {
      br.appendChild(_profBtn('Baglan', 'rgba(77,184,116,0.08)', 'rgba(77,184,116,0.32)', '#4db874', (function(x){ return function(){ window.actProf(x); }; })(i)));
    }
    br.appendChild(_profBtn('Duzenle', 'rgba(91,143,230,0.07)', 'rgba(91,143,230,0.28)', '#5b8fe6', (function(x){ return function(){ editProf(x); }; })(i)));
    br.appendChild(_profBtn('Sil', 'rgba(255,83,112,0.07)', 'rgba(255,83,112,0.25)', '#ff5370', (function(x){ return function(){ delProf(x); }; })(i)));
    wrap.appendChild(br);

    card.appendChild(wrap);
    c.appendChild(card);
  });
}
window.renderProfs = renderProfs;

/* Edit modal (XFUSE_FIX_INJECT2) */
function _updateEditFieldVis(){
  var s = document.getElementById('editSec');
  var n = document.getElementById('editNet');
  var rb = document.getElementById('xfRB');
  var gb = document.getElementById('xfGB');
  if(rb) rb.style.display = (s && s.value === 'reality') ? '' : 'none';
  if(gb) gb.style.display = (n && n.value === 'grpc') ? '' : 'none';
}

(function(){
  var se = document.getElementById('editSec');
  var ne = document.getElementById('editNet');
  if(se) se.addEventListener('change', _updateEditFieldVis);
  if(ne) ne.addEventListener('change', _updateEditFieldVis);
  _updateEditFieldVis();
  var em = document.getElementById('editModal');
  if(em) em.addEventListener('click', function(e){ if(e.target === this) closeEditModal(); });
})();

function editProf(i){
  editIdx = i;
  var p = profiles[i] || {};
  var f = xfParse(p.link || '');
  _setEl('editName', p.name);
  _setEl('editUuid', f ? f.id : '');
  _setEl('editAddr', f ? f.addr : (p.addr || ''));
  _setEl('editPort', f ? f.port : '443');
  _setEl('editPath', f ? f.path : '/');
  _setEl('editSni', f ? f.sni : '');
  _setEl('editPbk', f ? f.pbk : '');
  _setEl('editSid', f ? f.sid : '');
  _setEl('editFp', f ? f.fp : '');
  _setEl('editSpx', f ? f.spx : '');
  _setEl('editSvcName', f ? f.serviceName : '');
  _setEl('editFlow', f ? f.flow : '');
  _setEl('editEnc', f ? (f.encryption || 'none') : 'none');
  var net = document.getElementById('editNet');
  var sec = document.getElementById('editSec');
  if(net) net.value = f ? (f.net || 'ws') : 'ws';
  if(sec) sec.value = f ? (f.security || 'tls') : 'tls';
  var t = document.getElementById('editModalTitle');
  if(t) t.textContent = 'Profil Duzenle';
  document.getElementById('editModal').style.display = 'flex';
  _updateEditFieldVis();
}
window.editProf = editProf;

function manualAdd(){
  editIdx = -2;
  ['editName','editUuid','editAddr','editSni','editPbk','editSid','editFp','editSpx','editSvcName','editFlow'].forEach(function(id){ _setEl(id, ''); });
  _setEl('editPath', '/');
  _setEl('editPort', '443');
  _setEl('editEnc', 'none');
  var net = document.getElementById('editNet');
  var sec = document.getElementById('editSec');
  if(net) net.value = 'ws';
  if(sec) sec.value = 'tls';
  var t = document.getElementById('editModalTitle');
  if(t) t.textContent = 'Yeni Profil Ekle';
  document.getElementById('editModal').style.display = 'flex';
  _updateEditFieldVis();
}
window.manualAdd = manualAdd;

function closeEditModal(){
  document.getElementById('editModal').style.display = 'none';
  editIdx = -1;
}

function saveEdit(){
  if(editIdx < -1){
    var name = _getEl('editName');
    if(!name){ toast('Ad bos olamaz', 'err'); return; }
    var fnew = {
      proto: 'vless', id: _getEl('editUuid'), addr: _getEl('editAddr'),
      port: _getEl('editPort') || '443', net: _getEl('editNet') || 'ws',
      security: _getEl('editSec') || 'tls', path: _getEl('editPath') || '/',
      sni: _getEl('editSni')
    };
    var link = buildLink(fnew, name);
    var parsed = parseLink(link);
    profiles.push({ name: name, link: link, meta: parsed.meta, addr: parsed.addr, ping: '-', active: false });
    pushLog('INFO', 'Yeni profil eklendi: ' + name);
    toast(name + ' eklendi', 'ok');
    closeEditModal();
    renderProfs();
    saveProfiles();
    return;
  }
  if(editIdx < 0) return;
  var ename = _getEl('editName');
  if(!ename){ toast('Ad bos olamaz', 'err'); return; }
  var f = {
    proto: ((xfParse(profiles[editIdx].link || '') || {}).proto) || 'vless',
    id: _getEl('editUuid'),
    addr: _getEl('editAddr'),
    port: _getEl('editPort') || '443',
    net: _getEl('editNet') || 'ws',
    security: _getEl('editSec') || 'tls',
    path: _getEl('editPath') || '/',
    sni: _getEl('editSni')
  };
  var elink = buildLink(f, ename);
  var eparsed = parseLink(elink);
  profiles[editIdx].name = ename;
  profiles[editIdx].link = elink;
  profiles[editIdx].meta = eparsed.meta;
  profiles[editIdx].addr = eparsed.addr;
  pushLog('INFO', 'Profil guncellendi: ' + ename);
  toast(ename + ' guncellendi', 'ok');
  var ei = editIdx;
  closeEditModal();
  renderProfs();
  saveProfiles();
  if(profiles[ei] && profiles[ei].active) window.actProf(ei);
}

/* Recalculate stored meta/addr with final parser (XFUSE_PARSE_FIX) */
function refixProfiles(){
  try{
    if(profiles && profiles.length){
      var changed = false;
      profiles.forEach(function(p){
        if(p.link){
          var pl = parseLink(p.link);
          if(pl && (p.meta !== pl.meta || p.addr !== pl.addr)){
            p.meta = pl.meta;
            p.addr = pl.addr;
            changed = true;
          }
        }
      });
      renderProfs();
      updateHero();
      if(changed) saveProfiles();
    }
  }catch(e){}
}

/* TCP Ping: host/port linkin kendisinden (xfParse) cikarilir; addr yedegi sayilir */
function pingOne(i, cb){
  var p = profiles[i];
  if(!p){ if(cb) cb(i, '?'); return; }
  var host = '', port = '443';
  var f = (typeof xfParse === 'function' && p.link) ? xfParse(p.link) : null;
  if(f && f.addr){
    host = f.addr.replace(/^\[(.*)\]$/, '$1');
    port = f.port || '443';
  } else {
    var raw = p.addr || (p.link && p.link.match(/[@]([^/?#]+)/) && p.link.match(/[@]([^/?#]+)/)[1]) || '8.8.8.8';
    if(raw.charAt(0) === '['){
      var rb = raw.indexOf(']');
      host = raw.substring(1, rb);
      port = (raw.charAt(rb + 1) === ':' ? raw.substring(rb + 2).replace(/\D/g, '') : '') || '443';
    } else {
      var parts = raw.split(':');
      host = parts[0];
      port = parts[1] ? parts[1].replace(/\D/g, '') : '443';
    }
  }
  host = host.replace(/[^A-Za-z0-9.:-]/g, '');
  if(!port) port = '443';
  var el = document.getElementById('pp' + i);
  if(el){ el.textContent = '...'; el.style.color = 'var(--amber)'; }
  var t0 = Date.now();
  var url = '/cmd.cgi?a=tcpping&host=' + encodeURIComponent(host) + '&port=' + port + '&_=' + t0;
  var req = (typeof fetchJsonTimeout === 'function')
    ? fetchJsonTimeout(url, 15000)
    : fetch(url).then(function(r){ return r.json(); });
  req
    .then(function(d){
      var ms = d && d.ok ? (d.ms > 0 ? d.ms + 'ms' : 'OK') : '\u2717';
      p.ping = ms;
      var el2 = document.getElementById('pp' + i);
      if(el2){ el2.textContent = ms; el2.style.color = ms === '\u2717' ? '#ff5370' : '#4db874'; }
      if(cb) cb(i, ms);
    })
    .catch(function(){
      var el2 = document.getElementById('pp' + i);
      if(el2){ el2.textContent = '\u2717'; el2.style.color = '#ff5370'; }
      if(cb) cb(i, '\u2717');
    });
}

function pingAll(){
  var done = 0;
  profiles.forEach(function(p, i){
    setTimeout(function(){
      pingOne(i, function(){ done++; });
    }, i * 400);
  });
}

function stalePingTemizle(){
  if(profiles && profiles.forEach) profiles.forEach(function(p){ p.ping = '-'; });
}

function pingTazele(){
  if(!profiles || !profiles.length) return;
  profiles.forEach(function(p, i){
    setTimeout(function(){ pingOne(i); }, i * 400);
  });
}
