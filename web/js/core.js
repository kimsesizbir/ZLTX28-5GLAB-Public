/* Core shared state, storage, timeout fetch, feedback, panel log, and helpers */

/* bfcache'ten geri donuldu ise (yenile/geri) taze yukle — eski panel goruntusunu onler */
window.addEventListener('pageshow', function(e){
  if(e.persisted){ location.reload(); }
});

/* Shared state */
window.__XFUSE_REALITY = 1;
var running = true;
var uptSec = 0;
var ttlVal = null;
var editIdx = -1;
var origCfg = (document.getElementById('cfgEd') || {}).value || '';
var bwData = [];
for(var _i = 0; _i < 30; _i++) bwData.push(0);

/* JSON localStorage helper */
var LS = {
  get: function(k){ try{ return JSON.parse(localStorage.getItem(k) || 'null'); }catch(e){ return null; } },
  set: function(k, v){ try{ localStorage.setItem(k, JSON.stringify(v)); }catch(e){} }
};

/* Toast (sessiz mod — XFUSE PATCH v3) */
var _toastTimer = null;
function toast(msg, type){ /* sessiz mod: buton islemlerinde popup/uyari gosterilmez */ }
var _origToast = toast;
toast = function(){};

/* confirm() auto-true (XFUSE PATCH v3) */
window.confirm = function(){ return true; };

/* Fetch with AbortController timeout (default 3.5s) */
function fetchJsonTimeout(url, ms){
  var t = ms || 3500;
  if(typeof AbortController === 'undefined'){
    return fetch(url).then(function(r){ return r.json(); });
  }
  var c = new AbortController();
  var id = setTimeout(function(){ try{ c.abort(); }catch(e){} }, t);
  return fetch(url, { signal: c.signal }).then(function(r){
    clearTimeout(id);
    return r.json();
  }, function(e){
    clearTimeout(id);
    throw e;
  });
}

/* CMD API helper */
function callCmd(action, cb){
  fetch('/cmd.cgi?a=' + action + '&_=' + Date.now())
    .then(function(r){ return r.json(); })
    .then(function(d){ if(cb) cb(d); })
    .catch(function(){ if(cb) cb({ ok: false }); });
}

/* Feedback banner (sessiz mod: sadece hatalar 6 sn gosterilir) */
function showFb(el, type, msg){
  if(!el) return;
  if(type !== 'err' || !msg){ el.style.display = 'none'; return; }
  el.className = 'fb fb-err';
  el.textContent = msg;
  el.style.display = 'flex';
  clearTimeout(el._t);
  el._t = setTimeout(function(){ el.style.display = 'none'; }, 6000);
}

/* Panel event log (150-line cap) */
var _panelLogs = [];
function pushLog(type, msg){
  _panelLogs.push({ t: Date.now(), type: type, msg: msg });
  if(_panelLogs.length > 150) _panelLogs.splice(0, _panelLogs.length - 150);
  /* Panel ici olaylar toast ile gosterilir, xray log'una karistirilmaz */
  toast('[' + type + '] ' + msg, type === 'OK' ? 'ok' : type === 'ERR' ? 'err' : 'warn');
}

/* Shared DOM & string helpers */
function _setEl(id, v){ var e = document.getElementById(id); if(e) e.value = v || ''; }
function _getEl(id){ var e = document.getElementById(id); return e ? e.value.trim() : ''; }
function escHtml(s){
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}
