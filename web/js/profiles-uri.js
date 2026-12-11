/* Profile URI parser, builder, and Xray outbound serializer (VLESS / VMess / Trojan / Reality / gRPC) */

/* Final URI parser (XFUSE_PARSE_GLOBAL: Reality + gRPC + IPv6 + port sanitize) */
function xfParse(link){
  if(!link) return null;
  try{
    var ci = link.indexOf(':');
    var proto = (ci > -1 ? link.substring(0, ci) : '').toLowerCase();
    if(proto === 'vmess'){
      var b64 = link.substring(ci + 3).split('#')[0];
      var c = JSON.parse(atob(b64));
      return {
        proto: 'vmess', id: c.id || '', addr: c.add || '',
        port: (String(c.port || '443').replace(/[^0-9]/g, '')) || '443',
        net: c.net || 'tcp', security: c.tls || 'none',
        path: c.path || '/', sni: c.sni || c.host || '', host: c.host || '',
        fp: '', pbk: '', sid: '', spx: '', flow: '', serviceName: '',
        headerType: c.type || '', alpn: '', encryption: 'none'
      };
    }
    if(proto === 'vless' || proto === 'trojan'){
      var body = link.substring(ci + 3);
      var hi = body.indexOf('#'); if(hi > -1) body = body.substring(0, hi);
      var ai = body.indexOf('@');
      var uuid = ai > -1 ? body.substring(0, ai) : '';
      var rest = ai > -1 ? body.substring(ai + 1) : body;
      var qi = rest.indexOf('?');
      var qs = qi > -1 ? rest.substring(qi + 1) : '';
      var auth = qi > -1 ? rest.substring(0, qi) : rest;
      var sx = auth.indexOf('/'); if(sx > -1) auth = auth.substring(0, sx);
      var addr, port;
      if(auth.charAt(0) === '['){
        var rb = auth.indexOf(']');
        addr = auth.substring(0, rb + 1);
        var af = auth.substring(rb + 1);
        port = af.charAt(0) === ':' ? af.substring(1) : '443';
      } else {
        var cx = auth.lastIndexOf(':');
        addr = cx > -1 ? auth.substring(0, cx) : auth;
        port = cx > -1 ? auth.substring(cx + 1) : '443';
      }
      port = (port.replace(/[^0-9]/g, '')) || '443';
      var qp = function(k){
        var m = qs.match(new RegExp('(?:^|&)' + k + '=([^&#]*)'));
        return m ? decodeURIComponent(m[1]) : '';
      };
      return {
        proto: proto, id: uuid, addr: addr, port: port,
        net: qp('type') || 'tcp', security: qp('security') || 'none',
        path: qp('path') || '/', sni: qp('sni') || qp('host') || '', host: qp('host') || '',
        fp: qp('fp') || '', pbk: qp('pbk') || '', sid: qp('sid') || '', spx: qp('spx') || '',
        flow: qp('flow') || '', serviceName: qp('serviceName') || '',
        headerType: qp('headerType') || '', alpn: qp('alpn') || '',
        encryption: qp('encryption') || 'none'
      };
    }
  }catch(e){}
  return null;
}
window.xfParse = xfParse;
window.parseFullLink = xfParse;

function parseLink(link){
  var f = xfParse(link);
  if(f){
    var parts = [f.proto.toUpperCase()];
    if(f.net && f.net !== 'none') parts.push(f.net.toUpperCase());
    if(f.security && f.security !== 'none') parts.push(f.security.toUpperCase());
    var addr = f.addr + (f.port ? ':' + f.port : '');
    return { meta: addr + ' \u00b7 ' + parts.join('\u00b7'), addr: addr };
  }
  return { meta: link.substring(0, 45), addr: 'custom' };
}

function _mkMeta(f){
  if(!f) return null;
  var parts = [f.proto.toUpperCase(), (f.net || 'tcp').toUpperCase()];
  if(f.security && f.security !== 'none') parts.push(f.security.toUpperCase());
  return { meta: f.addr + ':' + f.port + ' \u00b7 ' + parts.join('\u00b7'), addr: f.addr + ':' + f.port };
}

/* Final URI builder (XFUSE_EDIT_REALITY) */
function buildLink(f, name){
  try{
    if(!f.pbk) f.pbk = _getEl('editPbk');
    if(!f.sid) f.sid = _getEl('editSid');
    if(!f.fp) f.fp = _getEl('editFp');
    if(!f.spx) f.spx = _getEl('editSpx');
    if(!f.serviceName) f.serviceName = _getEl('editSvcName');
    if(!f.flow) f.flow = _getEl('editFlow');
    if(!f.encryption) f.encryption = _getEl('editEnc') || 'none';
    if(f.proto === 'vmess'){
      var cfg = {
        v: '2', ps: name, add: f.addr, port: f.port, id: f.id, aid: '0', scy: 'auto',
        net: f.net, type: 'none', host: f.sni, path: f.path,
        tls: f.security === 'tls' ? 'tls' : '', sni: f.sni
      };
      return 'vmess://' + btoa(JSON.stringify(cfg));
    }
    var q = 'type=' + (f.net || 'ws');
    if(f.security && f.security !== 'none') q += '&security=' + f.security;
    if(f.path && f.path !== '/') q += '&path=' + encodeURIComponent(f.path);
    if(f.sni) q += '&sni=' + encodeURIComponent(f.sni);
    if(f.security === 'reality'){
      if(f.pbk) q += '&pbk=' + encodeURIComponent(f.pbk);
      if(f.sid) q += '&sid=' + encodeURIComponent(f.sid);
      if(f.fp) q += '&fp=' + encodeURIComponent(f.fp);
      if(f.spx) q += '&spx=' + encodeURIComponent(f.spx);
    }
    if(f.net === 'grpc' && f.serviceName) q += '&serviceName=' + encodeURIComponent(f.serviceName);
    if(f.flow) q += '&flow=' + encodeURIComponent(f.flow);
    if(f.encryption && f.encryption !== 'none') q += '&encryption=' + encodeURIComponent(f.encryption);
    return f.proto + '://' + f.id + '@' + f.addr + ':' + f.port + '?' + q + '#' + encodeURIComponent(name);
  }catch(e){ return ''; }
}
window.buildLink = buildLink;

/* Outbound builder (XFUSE_FINAL / __XFUSE_REALITY) */
function xfBuildOutbound(f){
  var port = parseInt(f.port) || 443;
  var ob = { tag: 'proxy', protocol: f.proto };
  if(f.proto === 'trojan'){
    var srv = { address: f.addr, port: port, password: f.id };
    if(f.flow) srv.flow = f.flow;
    ob.settings = { servers: [srv] };
  } else if(f.proto === 'vmess'){
    ob.settings = { vnext: [{ address: f.addr, port: port, users: [{ id: f.id, alterId: 0, security: 'auto' }] }] };
  } else {
    var u = { id: f.id, encryption: f.encryption || 'none' };
    if(f.flow) u.flow = f.flow;
    ob.settings = { vnext: [{ address: f.addr, port: port, users: [u] }] };
  }
  var sec = (f.security && f.security !== 'none') ? f.security : 'none';
  var ss = { network: f.net || 'tcp', security: sec };
  if(sec === 'tls'){
    var t = { serverName: f.sni || f.addr, verifyPeerCertByName: f.addr };
    if(f.fp) t.fingerprint = f.fp;
    if(f.alpn) t.alpn = f.alpn.split(',');
    ss.tlsSettings = t;
  } else if(sec === 'reality'){
    var rs = { serverName: f.sni || f.addr, publicKey: f.pbk || '', shortId: f.sid || '', spiderX: f.spx || '/' };
    rs.fingerprint = f.fp || 'chrome';
    ss.realitySettings = rs;
  }
  var net = ss.network;
  if(net === 'ws'){
    var w = { path: f.path || '/' };
    var h = f.host || f.sni;
    w.headers = h ? { Host: h } : {};
    ss.wsSettings = w;
  } else if(net === 'grpc'){
    ss.grpcSettings = { serviceName: f.serviceName || '', multiMode: false };
  } else if(net === 'h2' || net === 'http'){
    var hh = f.host || f.sni;
    ss.httpSettings = { path: f.path || '/', host: hh ? [hh] : [] };
  } else if(net === 'tcp' && f.headerType === 'http'){
    ss.tcpSettings = { header: { type: 'http', request: { path: [f.path || '/'], headers: f.host ? { Host: [f.host] } : {} } } };
  } else if(net === 'kcp'){
    ss.kcpSettings = { header: { type: f.headerType || 'none' } };
  }
  ob.streamSettings = ss;
  return ob;
}
window.xfBuildOutbound = xfBuildOutbound;
