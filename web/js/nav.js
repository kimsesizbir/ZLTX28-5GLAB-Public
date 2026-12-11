/* Navigation: tab switching (localStorage persistence), live clock, and modem time sync */

function showTab(n, el){
  document.querySelectorAll('.page').forEach(function(p){ p.classList.remove('active'); });
  document.querySelectorAll('.tab').forEach(function(t){ t.classList.remove('active'); });
  var pg = document.getElementById('page-' + n);
  if(pg) pg.classList.add('active');
  if(el) el.classList.add('active');

  if(n === 'profil'){
    if(typeof renderProfs === 'function') renderProfs();
    fetch('/profiles.json?_=' + Date.now())
      .then(function(r){ return r.json(); })
      .then(function(p){
        if(Array.isArray(p) && p.length){
          profiles = p;
          if(typeof renderProfs === 'function') renderProfs();
        }
      })
      .catch(function(){});
    if(typeof pingTazele === 'function') setTimeout(pingTazele, 250);
  }
  if(n === 'geo'){
    if(typeof renderAdb === 'function') renderAdb();
    if(typeof loadGeoInfo === 'function') setTimeout(loadGeoInfo, 100);
  }
  if(n === 'config'){
    if(typeof loadConfig === 'function') setTimeout(loadConfig, 100);
  }
  if(n === 'log'){
    if(typeof loadXrayLog === 'function') loadXrayLog();
  }
  if(n === 'modem'){
    if(typeof loadBandStatus === 'function') setTimeout(loadBandStatus, 100);
  }
  if(n === 'about'){
    if(typeof loadAboutInfo === 'function') loadAboutInfo();
  }
  try{ localStorage.setItem('xfuse_tab', n); }catch(e){}
}
window.showTab = showTab;
window.switchPage = showTab;

/* Live header clock */
var _AY = ['Ocak','Subat','Mart','Nisan','Mayis','Haziran','Temmuz','Agustos','Eylul','Ekim','Kasim','Aralik'];
var _GN = ['Pazar','Pazartesi','Sali','Carsamba','Persembe','Cuma','Cumartesi'];
function tickClock(){
  var now = new Date();
  var pad = function(n){ return n < 10 ? '0' + n : '' + n; };
  var te = document.getElementById('navTime');
  var de = document.getElementById('navDate');
  if(te) te.textContent = pad(now.getHours()) + ':' + pad(now.getMinutes()) + ':' + pad(now.getSeconds());
  if(de) de.textContent = _GN[now.getDay()] + ', ' + pad(now.getDate()) + ' ' + _AY[now.getMonth()];
}

/* Sync modem clock from browser (single-flight guarded) */
var _busySync = false;
function syncTime(){
  if(_busySync) return;
  _busySync = true;
  var ts = Math.floor(Date.now() / 1000);
  fetchJsonTimeout('/cmd.cgi?a=time_sync&ts=' + ts, 3500)
    .then(function(d){ if(d && d.ok && typeof pushLog === 'function') pushLog('OK', 'Saat sync: ' + d.msg); })
    .catch(function(){})
    .then(function(){ _busySync = false; });
}
