/* Modem: LTE/5G NSA/5G SA band lock, network mode, operator scan/register/auto, cell lock, status */

function _getCheckedBands(containerId){
  return Array.from(document.querySelectorAll('#' + containerId + ' input:checked')).map(function(c){ return c.value; });
}

function _setCheckedBands(containerId, vals){
  var cbs = document.querySelectorAll('#' + containerId + ' input[type=checkbox]');
  cbs.forEach(function(c){ c.checked = vals.indexOf(c.value) !== -1; });
}

function _updateBandCount(containerId, cntId, total){
  var n = document.querySelectorAll('#' + containerId + ' input:checked').length;
  var el = document.getElementById(cntId);
  if(el) el.textContent = n + ' / ' + total + ' secili';
}

function _bindBandCounts(){
  var map = [
    ['lteChips', 'lteCnt', 11],
    ['nsaChips', 'nsaCnt', 13],
    ['saChips', 'saCnt', 13]
  ];
  map.forEach(function(m){
    var cbs = document.querySelectorAll('#' + m[0] + ' input');
    cbs.forEach(function(cb){
      cb.addEventListener('change', function(){ _updateBandCount(m[0], m[1], m[2]); });
    });
    _updateBandCount(m[0], m[1], m[2]);
  });
}

function _restoreBandSelections(){
  var lte = LS.get('band_lte');
  var nsa = LS.get('band_nsa');
  var sa = LS.get('band_sa');
  if(lte && lte.length) _setCheckedBands('lteChips', lte);
  if(nsa && nsa.length) _setCheckedBands('nsaChips', nsa);
  if(sa && sa.length) _setCheckedBands('saChips', sa);
  _updateBandCount('lteChips', 'lteCnt', 11);
  _updateBandCount('nsaChips', 'nsaCnt', 13);
  _updateBandCount('saChips', 'saCnt', 13);
}

function selAll(group, state){
  var map = { lte: 'lteChips', nsa: 'nsaChips', sa: 'saChips' };
  var cnt = { lte: ['lteCnt', 11], nsa: ['nsaCnt', 13], sa: ['saCnt', 13] };
  var cbs = document.querySelectorAll('#' + map[group] + ' input[type=checkbox]');
  cbs.forEach(function(c){ c.checked = state; });
  _updateBandCount(map[group], cnt[group][0], cnt[group][1]);
}
window.selAll = selAll;

function applyLteBand(){
  var bands = _getCheckedBands('lteChips');
  var fb = document.getElementById('lteFb');
  if(!bands.length){ showFb(fb, 'err', 'En az bir band secin'); return; }
  showFb(fb, 'ok', 'Uygulan\u0131yor...');
  fetch('/band.cgi?a=set_lte&bands=' + bands.join(',') + '&_=' + Date.now())
    .then(function(r){ return r.json(); })
    .then(function(d){
      showFb(fb, d.ok ? 'ok' : 'err', d.msg);
      if(d.ok){
        LS.set('band_lte', bands);
        toast('LTE: ' + bands.join(',') + ' uygulandi', 'ok');
        pushLog('OK', 'LTE band: ' + bands.join(','));
      }
    })
    .catch(function(){ showFb(fb, 'err', 'Baglanti hatasi'); });
}
window.applyLteBand = applyLteBand;

function applyNrBand(type){
  var srcId = type === 'NSA' ? 'nsaChips' : 'saChips';
  var fbId = type === 'NSA' ? 'nsaFb' : 'saFb';
  var lsKey = type === 'NSA' ? 'band_nsa' : 'band_sa';
  var bands = _getCheckedBands(srcId);
  var fb = document.getElementById(fbId);
  if(!bands.length){ showFb(fb, 'err', 'En az bir band secin'); return; }
  showFb(fb, 'ok', 'Uygulan\u0131yor...');
  var url = type === 'NSA'
    ? '/band.cgi?a=set_nr&type=NSA&bands=' + bands.join(',') + '&_=' + Date.now()
    : '/band.cgi?a=set_nr&type=SA&bands=' + bands.join(',') + '&_=' + Date.now();
  fetch(url)
    .then(function(r){ return r.json(); })
    .then(function(d){
      showFb(fb, d.ok ? 'ok' : 'err', d.msg);
      if(d.ok){
        LS.set(lsKey, bands);
        toast('5G ' + type + ': ' + bands.join(',') + ' uygulandi', 'ok');
        pushLog('OK', 'NR ' + type + ' band: ' + bands.join(','));
      }
    })
    .catch(function(){ showFb(fb, 'err', 'Baglanti hatasi'); });
}
window.applyNrBand = applyNrBand;

function applyNetMode(){
  var r = document.querySelector('input[name=netMode]:checked');
  if(!r) return;
  var fb = document.getElementById('modeFb');
  showFb(fb, 'ok', 'Uygulan\u0131yor...');
  fetch('/band.cgi?a=set_mode&mode=' + encodeURIComponent(r.value) + '&_=' + Date.now())
    .then(function(res){ return res.json(); })
    .then(function(d){
      showFb(fb, d.ok ? 'ok' : 'err', d.msg);
      if(d.ok){
        toast(d.msg, 'ok');
        pushLog('OK', d.msg);
        setTimeout(loadBandStatus, 15000);
      }
    })
    .catch(function(){ showFb(fb, 'err', 'Baglanti hatasi'); });
}
window.applyNetMode = applyNetMode;

function scanNetworks(){
  var list = document.getElementById('netScanList');
  list.innerHTML = '<div style="color:var(--tx3);font-size:11px;padding:8px">Taran\u0131yor...</div>';
  fetch('/band.cgi?a=scan&_=' + Date.now())
    .then(function(r){ return r.json(); })
    .then(function(d){
      list.innerHTML = '';
      if(!d.ok || !d.networks || !d.networks.length){
        list.innerHTML = '<div style="color:var(--tx3);font-size:11px;padding:8px">' + (d.msg || 'Ag bulunamadi') + '</div>';
        return;
      }
      d.networks.forEach(function(n){
        var row = document.createElement('div');
        row.style.cssText = 'display:flex;align-items:center;justify-content:space-between;padding:10px 12px;background:rgba(0,0,0,0.2);border:1px solid var(--border);border-radius:9px;';
        var info = document.createElement('div');
        info.innerHTML = '<div style="font-size:12px;font-weight:700;color:var(--tx)">' + n.name + '</div>'
          + '<div style="font-size:10px;color:var(--tx3);font-family:var(--mono)">' + n.mcc_mnc + ' \u00b7 ' + n.rat + '</div>';
        var btn = document.createElement('button');
        btn.textContent = 'Baglan';
        btn.style.cssText = 'padding:6px 14px;border-radius:8px;border:1px solid rgba(212,165,116,0.35);background:rgba(212,165,116,0.1);color:var(--cyan);font-size:11px;font-weight:700;cursor:pointer;';
        btn.onclick = function(){
          var fb = document.getElementById('nselFb');
          showFb(fb, 'ok', n.name + ' secildi...');
          fetch('/band.cgi?a=register&mcc_mnc=' + n.mcc_mnc + '&rat=' + n.rat + '&_=' + Date.now())
            .then(function(r){ return r.json(); })
            .then(function(rd){ showFb(fb, rd.ok ? 'ok' : 'err', rd.msg); });
        };
        row.appendChild(info);
        row.appendChild(btn);
        list.appendChild(row);
      });
    })
    .catch(function(){ list.innerHTML = '<div style="color:#ff5370;font-size:11px;padding:8px">Tarama hatasi</div>'; });
}
window.scanNetworks = scanNetworks;

function lockCell(){
  var pci = document.getElementById('cellPci').value;
  var earfcn = document.getElementById('cellEarfcn').value;
  var fb = document.getElementById('cellFb');
  if(!pci || !earfcn){ showFb(fb, 'err', 'PCI ve EARFCN girin'); return; }
  fetch('/band.cgi?a=lock_cell&pci=' + pci + '&earfcn=' + earfcn + '&_=' + Date.now())
    .then(function(r){ return r.json(); })
    .then(function(d){
      showFb(fb, d.ok ? 'ok' : 'err', d.msg);
      if(d.ok){ toast(d.msg, 'ok'); pushLog('OK', d.msg); }
    })
    .catch(function(){ showFb(fb, 'err', 'Baglanti hatasi'); });
}
window.lockCell = lockCell;

function unlockCell(){
  var fb = document.getElementById('cellFb');
  fetch('/band.cgi?a=unlock_cell&_=' + Date.now())
    .then(function(r){ return r.json(); })
    .then(function(d){ showFb(fb, d.ok ? 'ok' : 'err', d.msg); if(d.ok) toast(d.msg, 'ok'); })
    .catch(function(){ showFb(fb, 'err', 'Baglanti hatasi'); });
}
window.unlockCell = unlockCell;

function resetAllBands(){
  var fb = document.getElementById('resetFb');
  showFb(fb, 'ok', 'S\u0131f\u0131rlan\u0131yor...');
  fetch('/band.cgi?a=reset&_=' + Date.now())
    .then(function(r){ return r.json(); })
    .then(function(d){
      showFb(fb, d.ok ? 'ok' : 'err', d.msg);
      if(d.ok){
        LS.set('band_lte', null);
        LS.set('band_nsa', null);
        LS.set('band_sa', null);
        localStorage.removeItem('band_lte');
        localStorage.removeItem('band_nsa');
        localStorage.removeItem('band_sa');
        selAll('lte', false);
        selAll('nsa', false);
        selAll('sa', false);
        toast(d.msg, 'ok');
        pushLog('OK', d.msg);
        setTimeout(loadBandStatus, 15000);
      }
    })
    .catch(function(){ showFb(fb, 'err', 'Baglanti hatasi'); });
}
window.resetAllBands = resetAllBands;

function loadBandStatus(){
  fetch('/band.cgi?a=status&_=' + Date.now())
    .then(function(r){ return r.json(); })
    .then(function(d){
      if(!d.ok) return;
      var f = function(id, v){ var e = document.getElementById(id); if(e) e.textContent = v || '\u2014'; };
      f('bsNetType', d.net_type);
      f('bsActBand', d.act_band);
      f('bsNrBand', d.nr_band || '\u2014');
      f('bsLtePci', d.lte_pci);
      var ph = document.getElementById('cellCurPci');
      if(ph) ph.textContent = d.lte_pci || '\u2014';
      var modeVal = d.net_sel;
      var radios = document.querySelectorAll('input[name=netMode]');
      radios.forEach(function(r){ if(r.value === modeVal) r.checked = true; });
    })
    .catch(function(){});
}
window.loadBandStatus = loadBandStatus;

function initModem(){
  _bindBandCounts();
  _restoreBandSelections();
  document.querySelectorAll('input[name=nselType]').forEach(function(r){
    r.addEventListener('change', function(){
      var wrap = document.getElementById('manualNetWrap');
      if(wrap) wrap.style.display = r.value === 'manual' ? 'block' : 'none';
      /* Sadece operator secimini otomatige al; ag modu ve bant kilitlerine dokunma */
      if(r.value === 'auto'){
        fetch('/band.cgi?a=auto_op&_=' + Date.now())
          .then(function(x){ return x.json(); })
          .then(function(d){ showFb(document.getElementById('nselFb'), d.ok ? 'ok' : 'err', d.msg); })
          .catch(function(){});
      }
    });
  });
  var pg = document.getElementById('page-modem');
  if(pg && pg.classList.contains('active')) loadBandStatus();
}
