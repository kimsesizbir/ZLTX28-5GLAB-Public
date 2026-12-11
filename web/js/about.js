/* Modem Hakkinda tab: /info.cgi single-flight guarded loader */

var _busyAbout = false;

function loadAboutInfo(){
  if(_busyAbout) return;
  _busyAbout = true;
  var url = '/info.cgi?t=' + Date.now();
  fetchJsonTimeout(url, 3500)
    .then(function(d){
      if(!d) return;
      function s(id, v, cls){
        var e = document.getElementById(id);
        if(!e) return;
        e.textContent = v;
        if(cls !== undefined){ e.className = cls ? ('ab-v ' + cls) : 'ab-v'; }
      }
      s('ab-device', d.device || 'ZLT X28 5G', 'accent');
      s('ab-kernel', (d.kernel || '-') + ' \u00b7 ' + (d.arch || '-'));
      s('ab-uptime', d.uptime || '-');
      s('ab-temp', (d.temp || 0) + '\u00b0C \u00b7 ' + (d.load || '-'));
      s('ab-lan', d.lan_ip || '-');
      s('ab-wan', d.wan_ip || '-');
      s('ab-xver', 'v' + (d.xray_ver || '-'), 'accent');
      s('ab-xram', (d.xray_rss || 0) + ' MB \u00b7 PID ' + (d.xray_pid || '-'));
      s('ab-xfd', (d.xray_fds || 0) + ' / ' + (d.xray_fd_limit || 0));
      s('ab-tun', (d.tun || '-') + ' \u00b7 ' + (d.autostart ? 'Oto: A\u00e7\u0131k' : 'Oto: Kapal\u0131'), d.tun === 'Aktif' ? 'ok' : '');
      s('ab-ram', (d.mem_used || 0) + ' / ' + (d.mem_total || 0) + ' MB (' + (d.mem_avail || 0) + ' bo\u015f)');
      s('ab-swap', (d.swap_used || 0) + '/' + (d.swap_total || 0) + ' MB \u00b7 Panel ' + (d.panel_rss || 0) + ' MB');
      s('ab-ddata', d.disk_data || '-');
      s('ab-dtmp', d.disk_tmp || '-');
    })
    .catch(function(){})
    .then(function(){ _busyAbout = false; });
}
window.loadAboutInfo = loadAboutInfo;
