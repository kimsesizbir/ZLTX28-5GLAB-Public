/* Xray log viewer (single-flight guarded, 150-line cap, UTC->local timestamp) and clearlog */

var _busyLog = false;

function loadXrayLog(){
  var lb = document.getElementById('logBody');
  if(!lb || _busyLog) return;
  _busyLog = true;
  fetchJsonTimeout('/cmd.cgi?a=getlog&n=200&_=' + Date.now(), 3500)
    .then(function(d){
      if(!d || !d.ok) return;
      var lines = (d.log || '').split('\n').filter(function(l){ return l.trim(); });
      if(lines.length > 150) lines = lines.slice(lines.length - 150);
      lb.innerHTML = '';
      var pad = function(n){ return n < 10 ? '0' + n : '' + n; };
      lines.forEach(function(line){
        var div = document.createElement('div');
        div.className = 'log-row';
        var cls = line.indexOf('[Warning]') > -1 ? 'lwrn'
                : line.indexOf('[Error]') > -1 ? 'lerr'
                : line.indexOf('[Info]') > -1 ? 'linf'
                : 'linf';
        /* Modem UTC damgasini ("2026/07/31 21:07:46") tarayici yerel saatine cevir */
        var m = line.match(/^(\d{4})\/(\d{2})\/(\d{2})\s+(\d{2}):(\d{2}):(\d{2})/);
        var t, msg;
        if(m){
          var dt = new Date(Date.UTC(+m[1], +m[2] - 1, +m[3], +m[4], +m[5], +m[6]));
          t = pad(dt.getHours()) + ':' + pad(dt.getMinutes()) + ':' + pad(dt.getSeconds());
          msg = line.substring(19).trim();
        } else {
          t = '';
          msg = line;
        }
        var tag = cls === 'lerr' ? 'ERR' : cls === 'lwrn' ? 'WRN' : 'INF';
        div.innerHTML = (t ? '<span class="lt">' + t + '</span>' : '')
          + '<span class="ltag ' + cls + '">' + tag + '</span>'
          + '<span class="lmsg">' + escHtml(msg) + '</span>';
        lb.appendChild(div);
      });
      while(lb.children.length > 150) lb.removeChild(lb.firstChild);
      if(!lines.length){
        lb.innerHTML = '<div style="color:var(--tx3);font-size:11px;padding:12px;text-align:center">Log bos</div>';
      }
      lb.scrollTop = lb.scrollHeight;
    })
    .catch(function(){})
    .then(function(){ _busyLog = false; });
}
window.loadXrayLog = loadXrayLog;

/* XFUSE_FINAL_FIX: server-side log clear + reload */
function clearLog(){
  var lb = document.getElementById('logBody');
  if(lb) lb.innerHTML = '<div style="color:var(--tx3);font-size:11px;padding:12px;text-align:center">Temizleniyor...</div>';
  fetch('/cmd.cgi?a=clearlog&_=' + Date.now())
    .then(function(r){ return r.json(); })
    .then(function(){
      if(typeof pushLog === 'function') pushLog('OK', 'Log temizlendi');
      setTimeout(window.loadXrayLog, 400);
    })
    .catch(function(){ if(lb) lb.innerHTML = ''; });
}
window.clearLog = clearLog;
