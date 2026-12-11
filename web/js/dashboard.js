/* Dashboard: signal, CA/MIMO, CPU/RAM/temp/uptime metrics, bandwidth chart, service status & controls */

/* Service controls */
function svc(a){
  if(a === 'start'){
    callCmd('start', function(d){ if(d.ok){ running = true; } });
  } else if(a === 'stop'){
    callCmd('stop', function(d){ if(d.ok){ running = false; } });
  } else if(a === 'restart'){
    running = false;
    callCmd('restart', function(d){
      if(d.ok){ setTimeout(function(){ running = true; }, 2000); }
    });
  }
}

function toggleAuto(){
  var t = document.getElementById('autoTog');
  if(!t) return;
  var was = t.classList.contains('on');
  t.classList.toggle('on');
  t.classList.toggle('off');
  callCmd(was ? 'autostart_off' : 'autostart_on');
}

/* XFUSE_FIX4: doPing intentionally no-op (ICMP blocked by carrier; tcpping used on profiles) */
function doPing(){}
window.doPing = doPing;

/* Signal bars & bandwidth chart */
function drawBars(id, level, gen){
  var c = document.getElementById(id);
  if(!c) return;
  c.innerHTML = '';
  var h = [6, 9, 13, 17, 22];
  for(var i = 0; i < 5; i++){
    var b = document.createElement('div');
    b.className = 'sig-bar';
    b.style.width = '7px';
    b.style.height = h[i] + 'px';
    if(i < level) b.className += (gen === '5G') ? ' a5' : ' a4';
    else b.style.opacity = '.15';
    c.appendChild(b);
  }
}

function drawChart(){
  var c = document.getElementById('bwBars');
  if(!c) return;
  var mx = Math.max.apply(null, bwData) || 1;
  c.innerHTML = '';
  bwData.forEach(function(v, i){
    var b = document.createElement('div');
    b.className = 'bw-bar';
    b.style.height = Math.max(2, Math.round((v / mx) * 50)) + 'px';
    b.style.background = i % 2 === 0
      ? 'linear-gradient(180deg,rgba(212,165,116,.6),rgba(212,165,116,.15))'
      : 'linear-gradient(180deg,rgba(91,143,230,.5),rgba(91,143,230,.1))';
    b.style.opacity = (0.4 + (v / mx) * 0.55).toFixed(2);
    c.appendChild(b);
  });
}

/* Formatting utilities */
function fmtBytes(bps){
  if(bps >= 1048576) return (bps / 1048576).toFixed(1) + ' MB/s';
  if(bps >= 1024) return (bps / 1024).toFixed(0) + ' KB/s';
  return bps + ' B/s';
}

function fmtMB(mb){
  var n = parseFloat(mb) || 0;
  if(n >= 1024) return (n / 1024).toFixed(1) + ' GB';
  return n.toFixed(0) + ' MB';
}

/* Uptime 1s ticker */
function tickUptime(){
  if(uptSec === 0) return;
  uptSec++;
  var h = Math.floor(uptSec / 3600);
  var m = Math.floor((uptSec % 3600) / 60);
  var s = uptSec % 60;
  var ev = document.getElementById('uptV');
  var eu = document.getElementById('uptU');
  var es = document.getElementById('uptS');
  var ef = document.getElementById('uptFill');
  if(h > 0){
    if(ev) ev.textContent = h;
    if(eu) eu.textContent = 'sa';
    if(es) es.textContent = m + 'dk kesintisiz';
  } else {
    if(ev) ev.textContent = m || s;
    if(eu) eu.textContent = m ? 'dk' : 'sn';
    if(es) es.textContent = 'Kesintisiz';
  }
  if(ef) ef.style.width = Math.min(100, (uptSec / 86400) * 100) + '%';
}

/* CPU / RAM / Temperature / Uptime from /stats.cgi payload */
function applyStats(d){
  var tv = document.getElementById('tempV');
  var tf = document.getElementById('tempFill');
  var ts = document.getElementById('tempSub');
  if(tv && d.temp !== undefined){
    tv.textContent = d.temp;
    tv.style.color = d.temp > 70 ? '#ff5370' : d.temp > 55 ? '#ff9800' : '#4db874';
    if(tf) tf.style.width = Math.min(100, d.temp) + '%';
    if(ts) ts.textContent = d.temp > 70 ? '\u26a0 Y\u00fcksek' : d.temp > 55 ? 'Il\u0131k' : 'Normal';
  }
  if(d.mem_total && d.mem_used){
    var pct = Math.round(d.mem_used / d.mem_total * 100);
    var rv = document.getElementById('ramV');
    var rs = document.getElementById('ramSub');
    var rf = document.getElementById('ramFill');
    if(rv) rv.textContent = d.mem_used;
    if(rs) rs.textContent = '/ ' + d.mem_total + ' MB \u00b7 ' + pct + '%';
    if(rf) rf.style.width = pct + '%';
  }
  if(d.uptime) uptSec = d.uptime;
  if(d.cpu_pct !== undefined){
    var cv = document.getElementById('cpuV');
    var cf = document.getElementById('cpuFill');
    if(cv) cv.textContent = d.cpu_pct;
    if(cf) cf.style.width = Math.min(100, d.cpu_pct) + '%';
  }
}

/* Service status polling (single-flight guarded) */
function dot(on){
  return on ? '<span style="color:#4db874">&#9679;</span> ' : '<span style="color:#ff5370">&#9679;</span> ';
}

var _busyStatus = false;
function pollStatus(){
  if(_busyStatus) return;
  _busyStatus = true;
  fetchJsonTimeout('/cmd.cgi?a=status&_=' + Date.now(), 3500)
    .then(function(d){
      if(!d) return;
      running = d.xray;
      var ex = document.getElementById('svcXray');
      var tp = document.getElementById('svcTProxy');
      var tn = document.getElementById('svcTun');
      if(ex) ex.innerHTML = dot(d.xray) + (d.xray ? 'Aktif' : 'Durdu');
      if(tp) tp.innerHTML = dot(d.tproxy) + (d.tproxy ? 'A\u00e7\u0131k' : 'Kapal\u0131');
      if(tn) tn.innerHTML = dot(d.tun) + (d.tun ? 'A\u00e7\u0131k' : 'Kapal\u0131');
      var at = document.getElementById('autoTog');
      if(at){
        if(d.autostart && !at.classList.contains('on')){ at.classList.add('on'); at.classList.remove('off'); }
        if(!d.autostart && at.classList.contains('on')){ at.classList.remove('on'); at.classList.add('off'); }
      }
    })
    .catch(function(){})
    .then(function(){ _busyStatus = false; });
}

/* Signal + stats polling (updateSig FULL OVERRIDE v3, single-flight guarded) */
var _busySig = false;
function updateSig(){
  if(_busySig) return;
  _busySig = true;
  fetchJsonTimeout('/stats.cgi?_=' + Date.now(), 3500)
    .then(function(d){
      if(!d) return;
      if(typeof applyStats === 'function') applyStats(d);
      var el;
      var mcc = d.mcc || (d.plmn ? d.plmn.slice(0, 3) : '?');
      var mnc = d.mnc || (d.plmn ? d.plmn.slice(3) : '?');
      el = document.getElementById('simOp'); if(el) el.textContent = d.operator || '-';
      el = document.getElementById('simMcc'); if(el) el.textContent = 'TR \u00b7 MCC:' + mcc + ' \u00b7 MNC:' + mnc;
      el = document.getElementById('simModule'); if(el && d.module) el.textContent = d.module;
      var nt = (d.net_type || '').replace('+(', '(');
      el = document.getElementById('simGen'); if(el) el.textContent = nt || '5G';
      var rsrp = parseInt(d.rsrp) || 0;
      var sinr = parseFloat(d.sinr || 0);
      var rsrq = parseInt(d.rsrq) || 0;
      el = document.getElementById('simRsrp'); if(el) el.textContent = rsrp;
      el = document.getElementById('simSinr'); if(el) el.textContent = sinr.toFixed(1);
      el = document.getElementById('rsrq'); if(el) el.textContent = rsrq;
      el = document.getElementById('sinrVal'); if(el) el.style.color = sinr > 13 ? '#4db874' : sinr > 7 ? 'var(--amber)' : '#ff5370';
      var is5g = nt && nt.indexOf('5G') > -1;
      var lvl = is5g
        ? (rsrp > -80 ? 5 : rsrp > -90 ? 4 : rsrp > -100 ? 3 : rsrp > -110 ? 2 : 1)
        : (rsrp > -80 ? 5 : rsrp > -90 ? 4 : rsrp > -100 ? 3 : rsrp > -110 ? 2 : 1);
      var qlbl = [,'Cok Zayif','Zayif','Orta','Iyi','Mukemmel'][lvl];
      el = document.getElementById('sigLevel'); if(el) el.textContent = qlbl;
      if(typeof drawBars === 'function') drawBars('simBars', lvl, is5g ? '5G' : '4G');
      var rank = parseInt(d.nr_rank) || parseInt(d.lte_rank) || 1;
      el = document.getElementById('simMimo'); if(el) el.textContent = rank + '\u00d7' + rank;
      el = document.getElementById('simDlMcs'); if(el) el.textContent = d.dl_mcs || '\u2014';
      el = document.getElementById('simUlMcs'); if(el) el.textContent = d.ul_mcs || '\u2014';
      var totalCa = parseInt(d.nr_ca || 0) + parseInt(d.lte_ca || 0);
      el = document.getElementById('caBadge'); if(el) el.textContent = totalCa > 1 ? totalCa + '\u00d7CA' : '1CC';
      var ccDiv = document.getElementById('caCarriers');
      if(ccDiv){
        ccDiv.innerHTML = '';
        var b5 = (d.band_5g || '').split('+').filter(Boolean);
        var w5 = (d.bw5 || '').split('+').filter(Boolean);
        var p5 = (d.pci5 || '').split('+').filter(Boolean);
        var b4 = (d.band_4g || '').split('+').filter(Boolean);
        var w4 = (d.bw4 || '').split('+').filter(Boolean);
        var p4 = (d.pci4 || '').split('+').filter(Boolean);
        var all = [];
        b5.forEach(function(b, i){ all.push({ band: 'n' + b, bw: w5[i] || '', pci: p5[i] || '' }); });
        b4.forEach(function(b, i){ all.push({ band: 'B' + b, bw: w4[i] || '', pci: p4[i] || '' }); });
        all.forEach(function(cc, i){
          var row = document.createElement('div');
          row.style.cssText = 'display:flex;align-items:center;gap:6px;padding:5px 8px;background:rgba(255,255,255,0.03);border-radius:7px;font-size:11px;font-family:var(--mono)';
          row.innerHTML = '<span style="color:var(--tx3);font-size:9px;font-weight:700;min-width:24px">CC' + (i + 1) + '</span>'
            + '<span style="color:var(--cyan);font-weight:800;min-width:32px">' + cc.band + '</span>'
            + (cc.bw ? '<span style="color:var(--tx2)">' + cc.bw + ' MHz</span>' : '')
            + (cc.pci ? '<span style="color:var(--tx3);margin-left:auto">PCI ' + cc.pci + '</span>' : '');
          ccDiv.appendChild(row);
        });
        if(!all.length) ccDiv.innerHTML = '<span style="color:var(--tx3);font-size:10px">Veri bekleniyor...</span>';
      }
      var dl = (d.dl_bps || 0) / 1024;
      var ul = (d.ul_bps || 0) / 1024;
      function fs(kb){ return kb < 1024 ? kb.toFixed(0) + ' KB/s' : (kb / 1024).toFixed(1) + ' MB/s'; }
      el = document.getElementById('dlV'); if(el) el.textContent = fs(dl);
      el = document.getElementById('ulV'); if(el) el.textContent = fs(ul);
      if(typeof bwData !== 'undefined'){ bwData.push(Math.max(dl, ul)); if(bwData.length > 30) bwData.shift(); }
      if(typeof drawChart === 'function') drawChart();
      function fmb(mb){ var n = parseFloat(mb) || 0; return n > 1024 ? (n / 1024).toFixed(1) + ' GB' : n.toFixed(0) + ' MB'; }
      el = document.getElementById('totalDl'); if(el) el.textContent = fmb(d.day_dl_mb);
      el = document.getElementById('totalUl'); if(el) el.textContent = fmb(d.day_ul_mb);
    })
    .catch(function(){})
    .then(function(){ _busySig = false; });
}
window.updateSig = updateSig;
