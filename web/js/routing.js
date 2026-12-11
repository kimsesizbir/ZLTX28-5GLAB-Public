/* Routing: DNS presets & servers, legacy DNS modal, AdBlock with routeOnly sniffing, custom rules */

var dnsList = [
  { l: 'Cloudflare', v: '1.1.1.1', d: 'Hizli & gizlilik odakli' },
  { l: 'Google', v: '8.8.8.8', d: 'Guvenilir & genis' },
  { l: 'Quad9', v: '9.9.9.9', d: 'Zararli site engelleme' },
  { l: 'OpenDNS', v: '208.67.222.222', d: 'Phishing korumasi' },
  { l: 'AdGuard DNS', v: '94.140.14.14', d: 'Reklam engelleme' },
  { l: 'AdGuard Aile', v: '94.140.14.15', d: 'Reklam+yetiskin engelleme' },
  { l: 'NextDNS', v: '45.90.28.0', d: 'Ozellestirilebilir' },
  { l: 'CleanBrowsing', v: '185.228.168.168', d: 'Guvenli aile filtresi' }
];
var selDns = dnsList[0];
var tmpDns = dnsList[0];

var DNS_PRESETS = {
  '1.1.1.1': 'Cloudflare',
  '8.8.8.8': 'Google',
  '94.140.14.14': 'AdGuard',
  '9.9.9.9': 'Quad9'
};

var adbRules = [
  { name: 'Reklam Engelleme', desc: 'Buyuk reklam aglari', key: ['geosite:category-ads-all'], on: true },
  { name: 'Izleyici / Telemetri', desc: 'Analytics, tracking ve uygulama telemetrisi', key: ['geosite:category-ads-and-telemetry', 'geosite:category-telemetry'], on: true },
  { name: 'Windows Izleme', desc: 'Windows telemetri sunuculari', key: ['geosite:win-spy'], on: false },
  { name: 'Yetiskin Icerik', desc: '18+ domain engelleme', key: ['geosite:category-porn'], on: false }
];

/* Inline private CIDRs & LAN domains — avoids loading 26.6 MB geoip.dat/geosite.dat when AdBlock is OFF */
var INLINE_PRIVATE_IPS = [
  '127.0.0.0/8',
  '10.0.0.0/8',
  '172.16.0.0/12',
  '192.168.0.0/16',
  '169.254.0.0/16',
  '::1/128',
  'fc00::/7',
  'fe80::/10'
];

var INLINE_PRIVATE_DOMAINS = [
  'domain:local',
  'domain:lan',
  'domain:localhost',
  'full:localhost'
];

function _dedupArr(arr){
  var seen = {}, out = [];
  for(var i = 0; i < arr.length; i++){
    var v = arr[i];
    if(v && !seen[v]){ seen[v] = true; out.push(v); }
  }
  return out;
}

function normalizePrivateRoutingRules(cfg){
  if(!cfg || typeof cfg !== 'object') return cfg;
  if(!cfg.routing) cfg.routing = { domainStrategy: 'IPIfNonMatch', rules: [] };
  if(!Array.isArray(cfg.routing.rules)) cfg.routing.rules = [];

  var hasPrivIP = false;
  var hasPrivDom = false;
  cfg.routing.rules.forEach(function(r){
    if(!r || r.outboundTag !== 'direct') return;
    if(Array.isArray(r.ip)){
      var nextIP = [];
      r.ip.forEach(function(x){
        if(x === 'geoip:private'){
          nextIP = nextIP.concat(INLINE_PRIVATE_IPS);
          hasPrivIP = true;
        } else {
          if(x === '192.168.0.0/16' || x === '127.0.0.0/8') hasPrivIP = true;
          nextIP.push(x);
        }
      });
      r.ip = _dedupArr(nextIP);
    }
    if(Array.isArray(r.domain)){
      var nextDom = [];
      r.domain.forEach(function(x){
        if(x === 'geosite:private'){
          nextDom = nextDom.concat(INLINE_PRIVATE_DOMAINS);
          hasPrivDom = true;
        } else {
          if(x === 'domain:local' || x === 'domain:lan' || x === 'domain:localhost') hasPrivDom = true;
          nextDom.push(x);
        }
      });
      r.domain = _dedupArr(nextDom);
    }
  });

  if(!hasPrivIP){
    cfg.routing.rules.push({ type: 'field', ip: INLINE_PRIVATE_IPS.slice(), outboundTag: 'direct' });
  }
  if(!hasPrivDom){
    cfg.routing.rules.push({ type: 'field', domain: INLINE_PRIVATE_DOMAINS.slice(), outboundTag: 'direct' });
  }
  return cfg;
}
window.normalizePrivateRoutingRules = normalizePrivateRoutingRules;

/* Custom routing rules */
var routeRules = { direct: [], proxy: [], block: [] };
var activeRtab = 'direct';
try{
  var _rs = localStorage.getItem('xfuse_routes');
  if(_rs) routeRules = JSON.parse(_rs);
}catch(e){}

function switchRtab(type){
  activeRtab = type;
  ['direct', 'proxy', 'block'].forEach(function(k){
    var el = document.getElementById('rtab-' + k[0]);
    if(!el) return;
    el.className = 'rtab' + (k === type ? ' on-' + (k === 'direct' ? 'd' : k === 'proxy' ? 'p' : 'b') : '');
  });
  renderRoutes();
}

function renderRoutes(){
  var c = document.getElementById('routeList');
  if(!c) return;
  var list = routeRules[activeRtab] || [];
  if(!list.length){ c.innerHTML = '<div class="route-empty">Kural yok</div>'; return; }
  c.innerHTML = '';
  list.forEach(function(r, i){
    var d = document.createElement('div');
    d.className = 'route-item';
    d.innerHTML = '<span class="route-item-txt">' + r + '</span>'
      + '<button class="route-item-del" onclick="delRoute(' + i + ')">\u00d7</button>';
    c.appendChild(d);
  });
}

function addRoute(){
  var inp = document.getElementById('routeInp');
  var v = (inp && inp.value ? inp.value : '').trim();
  if(!v) return;
  if(routeRules[activeRtab].indexOf(v) > -1){ toast('Zaten var', 'warn'); return; }
  routeRules[activeRtab].push(v);
  inp.value = '';
  try{ localStorage.setItem('xfuse_routes', JSON.stringify(routeRules)); }catch(e){}
  renderRoutes();
}

function delRoute(i){
  routeRules[activeRtab].splice(i, 1);
  try{ localStorage.setItem('xfuse_routes', JSON.stringify(routeRules)); }catch(e){}
  renderRoutes();
}

function applyRoutes(){
  var ta = document.getElementById('cfgEd');
  if(!ta) return;
  try{
    var cfg = JSON.parse(ta.value);
    if(!cfg.routing) cfg.routing = {};
    if(!cfg.routing.rules) cfg.routing.rules = [];
    cfg.routing.rules = cfg.routing.rules.filter(function(r){ return !(r._xfuse); });
    var add = function(list, tag){
      if(list.length){
        var doms = [], ips = [];
        list.forEach(function(v){ /^\d[\d.]+$|^\d[\d.:]+$/.test(v) ? ips.push(v) : doms.push(v); });
        if(doms.length) cfg.routing.rules.push({ _xfuse: true, type: 'field', domain: doms, outboundTag: tag });
        if(ips.length) cfg.routing.rules.push({ _xfuse: true, type: 'field', ip: ips, outboundTag: tag });
      }
    };
    add(routeRules.direct, 'direct');
    add(routeRules.proxy, 'proxy');
    add(routeRules.block, 'block');
    normalizePrivateRoutingRules(cfg);
    ta.value = JSON.stringify(cfg, null, 2);
    saveConfigToModem();
    toast('Kurallar uyguland\u0131', 'ok');
    pushLog('OK', '\u00d6zel y\u00f6nlendirme kurallar\u0131 config.json yaz\u0131ld\u0131');
  }catch(e){ toast('Config JSON hatas\u0131', 'err'); }
}

/* Legacy DNS modal */
function renderDnsOpts(){
  var o = document.getElementById('dnsOpts');
  if(!o) return;
  o.innerHTML = '';
  dnsList.forEach(function(d){
    var r = document.createElement('div');
    r.className = 'mopt';
    var s = d.v === tmpDns.v;
    r.innerHTML = '<div class="radio' + (s ? ' sel' : '') + '">' + (s ? '<div class="rdot"></div>' : '') + '</div>'
      + '<div><div style="font-size:13px;font-weight:600;color:' + (s ? 'var(--cyan)' : 'var(--tx)') + '">' + d.l + '</div>'
      + '<div style="font-size:9px;color:var(--tx3);font-family:var(--mono);margin-top:2px">' + d.v + ' \u00b7 ' + d.d + '</div></div>';
    r.onclick = function(){ tmpDns = d; renderDnsOpts(); };
    o.appendChild(r);
  });
}

function openDns(){
  tmpDns = selDns;
  renderDnsOpts();
  document.getElementById('dnsModal').style.display = 'flex';
}

function closeDns(){
  document.getElementById('dnsModal').style.display = 'none';
}

function confirmDns(){
  selDns = tmpDns;
  var l = document.getElementById('dnsLbl');
  var v = document.getElementById('dnsV');
  if(l) l.textContent = selDns.l;
  if(v) v.textContent = selDns.v + ' \u00b7 ' + selDns.d;
  try{ localStorage.setItem('xfuse_dns', selDns.v); }catch(e){}
  pushLog('OK', 'DNS: ' + selDns.l + ' (' + selDns.v + ')');
  toast('DNS: ' + selDns.l, 'ok');
  closeDns();
}

function saveDns(){ confirmDns(); }

function loadDns(){
  try{
    var v = localStorage.getItem('xfuse_dns');
    if(v){
      var found = dnsList.filter(function(d){ return d.v === v; })[0];
      if(found){
        selDns = found;
        tmpDns = found;
        var l = document.getElementById('dnsLbl');
        var dv = document.getElementById('dnsV');
        if(l) l.textContent = found.l;
        if(dv) dv.textContent = found.v + ' \u00b7 ' + found.d;
      }
    }
  }catch(e){}
}

(function(){
  var dm = document.getElementById('dnsModal');
  if(dm) dm.addEventListener('click', function(e){ if(e.target === this) closeDns(); });
})();

/* DNS Servers card (XFUSE_FIX3: save + xray restart) */
function setDnsPreset(d1, d2, name, el){
  var i1 = document.getElementById('dns1Inp');
  var i2 = document.getElementById('dns2Inp');
  if(i1) i1.value = d1;
  if(i2) i2.value = d2;
  document.querySelectorAll('.dns-pre').forEach(function(b){ b.classList.remove('dp-active'); });
  if(el) el.classList.add('dp-active');
  var badge = document.getElementById('dnsBadge');
  if(badge) badge.textContent = name;
}

function updateDnsBadge(){
  var i1 = document.getElementById('dns1Inp');
  var d1 = (i1 && i1.value ? i1.value : '').trim();
  var badge = document.getElementById('dnsBadge');
  if(!badge) return;
  badge.textContent = DNS_PRESETS[d1] || (d1 ? '\u00d6zel' : '\u2014');
  document.querySelectorAll('.dns-pre').forEach(function(b){
    var a = b.querySelector('.dpre-addr');
    b.classList.toggle('dp-active', !!(a && a.textContent.split(' ')[0] === d1));
  });
}

function saveDnsServers(){
  var d1 = (document.getElementById('dns1Inp').value || '').trim();
  var d2 = (document.getElementById('dns2Inp').value || '').trim();
  if(!d1){ toast('En az DNS 1 girin', 'err'); return; }
  try{ localStorage.setItem('xfuse_dns1', d1); localStorage.setItem('xfuse_dns2', d2); }catch(e){}
  var ta = document.getElementById('cfgEd');
  if(!ta){ toast('Config yuklenemedi', 'err'); return; }
  var cfg;
  try{ cfg = JSON.parse(ta.value); }catch(e){ toast('Config JSON hatasi', 'err'); return; }
  var servers = [d1];
  if(d2) servers.push(d2);
  if(!cfg.dns) cfg.dns = {};
  cfg.dns.servers = servers;
  ta.value = JSON.stringify(cfg, null, 2);
  var fb = document.getElementById('dnsFb');
  saveConfigAndRestart(function(ok){
    if(ok){ if(fb) showFb(fb, 'ok', 'DNS kaydedildi: ' + servers.join(', ')); }
    else { if(fb) showFb(fb, 'err', 'Config kaydedilemedi'); }
  }, 'DNS ' + servers.join(', '));
}
window.saveDnsServers = saveDnsServers;

function loadDnsServers(){
  try{
    var d1 = localStorage.getItem('xfuse_dns1') || '';
    var d2 = localStorage.getItem('xfuse_dns2') || '';
    if(d1){ var i = document.getElementById('dns1Inp'); if(i) i.value = d1; }
    if(d2){ var j = document.getElementById('dns2Inp'); if(j) j.value = d2; }
    updateDnsBadge();
  }catch(e){}
}

/* AdBlock (XFUSE_FIX3: flat geosite list, block outbound, routeOnly sniffing, save + restart) */
function saveAdbState(){
  try{ localStorage.setItem('xfuse_adb2', JSON.stringify(adbRules.map(function(o){ return o.on; }))); }catch(e){}
}

function loadAdbState(){
  try{
    var s = localStorage.getItem('xfuse_adb2');
    if(s){
      var arr = JSON.parse(s);
      arr.forEach(function(v, i){ if(adbRules[i]) adbRules[i].on = !!v; });
    }
  }catch(e){}
}

function renderAdb(){
  var list = document.getElementById('adbList');
  if(!list) return;
  list.innerHTML = '';
  adbRules.forEach(function(opt){
    var row = document.createElement('div');
    row.className = 'adb-item' + (opt.on ? ' on' : '');
    row.onclick = function(){ opt.on = !opt.on; saveAdbState(); renderAdb(); };
    row.innerHTML = '<div><div class="adb-in">' + opt.name + '</div><div class="adb-id">' + opt.desc + '</div></div>'
      + '<div class="adb-tog ' + (opt.on ? 'on' : 'off') + '"><div class="adb-togk"></div></div>';
    list.appendChild(row);
  });
}

function applyAdb(){
  var fb = document.getElementById('adbFb');
  var ed = document.getElementById('cfgEd');
  if(!fb || !ed) return;
  var p;
  try{ p = JSON.parse(ed.value); }catch(e){ showFb(fb, 'err', 'config.json gecersiz JSON'); return; }
  var en = adbRules.filter(function(o){ return o.on; }).reduce(function(a, o){ return a.concat(o.key); }, []);
  if(!p.routing) p.routing = { domainStrategy: 'IPIfNonMatch', rules: [] };
  if(!p.routing.rules) p.routing.rules = [];
  p.routing.rules = p.routing.rules.filter(function(r){ return !r._xfb; });
  normalizePrivateRoutingRules(p);
  if(en.length > 0){
    p.routing.rules.unshift({ _xfb: true, type: 'field', domain: en, outboundTag: 'block' });
    p.outbounds = p.outbounds || [];
    if(!p.outbounds.some(function(o){ return o.tag === 'block'; })){
      p.outbounds.push({ tag: 'block', protocol: 'blackhole' });
    }
    /* REDIRECT ile gelen trafikte alan adi yok; sniffing olmadan domain kurallari hic eslesmez */
    (p.inbounds || []).forEach(function(ib){
      if(ib.protocol === 'dokodemo-door' && !ib.sniffing){
        ib.sniffing = { enabled: true, destOverride: ['http', 'tls'], routeOnly: true };
      }
    });
  }
  ed.value = JSON.stringify(p, null, 2);
  saveAdbState();
  showFb(fb, 'ok', 'Uygulaniyor...');
  saveConfigAndRestart(function(ok){
    if(ok){ showFb(fb, 'ok', en.length + ' kural uygulandi, xray restart edildi'); }
    else { showFb(fb, 'err', 'Config kaydedilemedi'); }
  }, 'AdBlock ' + en.length + ' kural');
}
window.applyAdb = applyAdb;
