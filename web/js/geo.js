/* Geo databases: geoinfo, updgeo (GitHub download + refresh), delgeo */

function loadGeoInfo(){
  fetch('/cmd.cgi?a=geoinfo&_=' + Date.now())
    .then(function(res){ return res.json(); })
    .then(function(d){
      var dates = document.querySelectorAll('.geo-date');
      if(d.geoip && dates[0]){
        var szMb = (d.geoip.size / 1024 / 1024).toFixed(1);
        dates[0].textContent = (d.geoip.exists ? szMb + ' MB' : 'YOK') + ' \u00b7 ' + (d.geoip.date || '-');
      }
      if(d.geosite && dates[1]){
        var szMb2 = (d.geosite.size / 1024 / 1024).toFixed(1);
        dates[1].textContent = (d.geosite.exists ? szMb2 + ' MB' : 'YOK') + ' \u00b7 ' + (d.geosite.date || '-');
      }
    })
    .catch(function(){});
}
window.loadGeoInfo = loadGeoInfo;

/* XFUSE_FIX4: update geo DB + refresh info */
function updGeo(t){
  var dates = document.querySelectorAll('.geo-date');
  var idx = t === 'geoip' ? 0 : 1;
  if(dates[idx]) dates[idx].textContent = 'Indiriliyor...';
  pushLog('INFO', t + '.dat indiriliyor (GitHub)...');
  fetch('/cmd.cgi?a=updgeo&type=' + t + '&ts=' + Date.now())
    .then(function(res){ return res.json(); })
    .then(function(d){
      if(d && d.ok){
        pushLog('OK', d.msg || t + '.dat guncellendi');
        toast(d.msg || t + '.dat guncellendi', 'ok');
        loadGeoInfo();
      } else {
        pushLog('ERR', d && d.msg ? d.msg : t + '.dat indirilemedi');
        toast(d && d.msg ? d.msg : 'Indirme basarisiz', 'err');
        loadGeoInfo();
      }
    })
    .catch(function(){
      pushLog('ERR', t + '.dat baglanti hatasi');
      toast('Baglanti hatasi', 'err');
      loadGeoInfo();
    });
}
window.updGeo = updGeo;

function delGeo(t){
  fetch('/cmd.cgi?a=delgeo&type=' + t)
    .then(function(r){ return r.json(); })
    .then(function(d){
      pushLog(d && d.ok ? 'WARN' : 'ERR', d && d.msg ? d.msg : t + '.dat silindi');
      toast(d && d.msg ? d.msg : t + '.dat silindi', 'warn');
    })
    .catch(function(){ pushLog('ERR', 'Silme hatasi'); });
}
