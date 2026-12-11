/* Config: config.json editor load, validate, save, reset, and save+restart helper */

var DEFAULT_XRAY_CONFIG = {
  log: { access: '', loglevel: 'warning', error: '/tmp/xray-error.log' },
  inbounds: [
    { tag: 'tproxy-in', port: 12345, protocol: 'dokodemo-door', settings: { network: 'tcp,udp', followRedirect: true } },
    { port: 1080, protocol: 'socks', settings: { auth: 'noauth', udp: true } }
  ],
  outbounds: [
    { tag: 'proxy', protocol: 'vless', settings: {}, streamSettings: { network: 'ws', security: 'tls', wsSettings: { path: '/' } } },
    { tag: 'direct', protocol: 'freedom' },
    { tag: 'block', protocol: 'blackhole' }
  ],
  routing: {
    domainStrategy: 'IPIfNonMatch',
    rules: [
      { type: 'field', ip: ['127.0.0.0/8', '10.0.0.0/8', '172.16.0.0/12', '192.168.0.0/16', '169.254.0.0/16', '::1/128', 'fc00::/7', 'fe80::/10'], outboundTag: 'direct' },
      { type: 'field', domain: ['domain:local', 'domain:lan', 'domain:localhost', 'full:localhost'], outboundTag: 'direct' }
    ]
  }
};

function saveConfigToModem(cb){
  var ed = document.getElementById('cfgEd');
  if(!ed){ if(cb) cb(false); return; }
  fetch('/cmd.cgi?a=save_config', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: ed.value
  })
    .then(function(r){ return r.json(); })
    .then(function(d){ if(cb) cb(d.ok); })
    .catch(function(){ if(cb) cb(false); });
}

function saveConfigAndRestart(onSave, label){
  saveConfigToModem(function(ok){
    if(onSave) onSave(ok);
    if(ok){
      toast('Kaydedildi, xray yeniden baslatiliyor...', 'warn');
      callCmd('restart', function(d){
        if(d && d.ok){
          toast((label || 'Config') + ' uygulandi, xray calisiyor', 'ok');
          pushLog('OK', (label || 'Config') + ' -> xray restart OK');
        } else {
          toast('Xray restart hatasi', 'err');
          pushLog('ERR', 'Xray restart basarisiz');
        }
      });
    }
  });
}

function saveCfg(){
  var ed = document.getElementById('cfgEd');
  if(!ed) return;
  try{ JSON.parse(ed.value); }catch(e){ pushLog('WARN', 'Gecersiz JSON'); toast('Gecersiz JSON!', 'err'); return; }
  saveConfigToModem(function(ok){
    if(ok){ pushLog('OK', 'config.json modeme kaydedildi'); toast('Config kaydedildi', 'ok'); }
    else { pushLog('ERR', 'Config kayit hatasi'); toast('Kayit hatasi', 'err'); }
  });
}

function resetCfg(){
  var ed = document.getElementById('cfgEd');
  var nextText = origCfg || JSON.stringify(DEFAULT_XRAY_CONFIG, null, 2);
  try{
    var parsed = JSON.parse(nextText);
    if(typeof normalizePrivateRoutingRules === 'function') normalizePrivateRoutingRules(parsed);
    if(parsed.log && parsed.log.error === '/data/xray/logs/error.log') parsed.log.error = '/tmp/xray-error.log';
    nextText = JSON.stringify(parsed, null, 2);
  }catch(e){}
  if(ed) ed.value = nextText;
  saveConfigToModem(function(ok){
    pushLog('INFO', 'config.json sifirlandi' + (ok ? ' ve kaydedildi' : ''));
    toast('Config sifirlandi', 'warn');
  });
}

function loadConfigFromModem(){
  fetch('/config.json?_=' + Date.now())
    .then(function(r){ return r.text(); })
    .then(function(t){
      try{ JSON.parse(t); }catch(e){ return; }
      var ed = document.getElementById('cfgEd');
      if(ed){ ed.value = t; origCfg = t; }
      /* TTL ttl.cgi'dan okunur (config.json'daki eski policy.system.ttl gercek degil) */
      try{
        var p = JSON.parse(t);
        if(p.dns && p.dns.servers && p.dns.servers.length){
          var sv = p.dns.servers;
          var i1 = document.getElementById('dns1Inp');
          var i2 = document.getElementById('dns2Inp');
          if(i1) i1.value = sv[0] || '';
          if(i2) i2.value = sv[1] || '';
          try{
            localStorage.setItem('xfuse_dns1', sv[0] || '');
            localStorage.setItem('xfuse_dns2', sv[1] || '');
          }catch(e){}
          if(typeof updateDnsBadge === 'function') updateDnsBadge();
        }
      }catch(e){}
    })
    .catch(function(){});
}

/* XFUSE_FINAL_FIX: pretty-print config.json into editor */
function loadConfig(){
  fetch('/config.json?_=' + Date.now())
    .then(function(r){ return r.text(); })
    .then(function(body){
      var ed = document.getElementById('cfgEd');
      if(!ed) return;
      try{ body = JSON.stringify(JSON.parse(body), null, 2); }catch(e){}
      ed.value = body;
      try{ origCfg = body; }catch(e){}
    })
    .catch(function(){});
}
window.loadConfig = loadConfig;
