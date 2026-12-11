/* Application bootstrap, periodic timers (document.hidden-paused), tab restore, and anti-FOUC reveal */

(function(){
  /* 1. Initial state hydration */
  loadProfiles();
  loadAdbState();
  loadDns();
  loadConfigFromModem();
  updateHero();
  renderRoutes();
  loadDnsServers();
  drawChart();
  renderProfs();
  renderAdb();

  /* 2. Restore saved active tab */
  var saved = '';
  try{ saved = localStorage.getItem('xfuse_tab') || ''; }catch(e){}
  if(saved && saved !== 'dash'){
    var tabs = document.querySelectorAll('.tab');
    for(var i = 0; i < tabs.length; i++){
      if(tabs[i].getAttribute('onclick') && tabs[i].getAttribute('onclick').indexOf("'" + saved + "'") > -1){
        showTab(saved, tabs[i]);
        break;
      }
    }
  }

  /* 3. Modem band controls init */
  initModem();

  /* 4. Immediate polls & live clock */
  pollStatus();
  tickClock();
  syncTime();
  loadTTL();
  loadGeoInfo();

  /* 5. Periodic timers (paused when document.hidden) */
  setInterval(tickUptime, 1000);
  setInterval(tickClock, 1000);
  setInterval(function(){ if(!document.hidden) pollStatus(); }, 5000);
  setInterval(function(){ if(!document.hidden) syncTime(); }, 300000);

  setTimeout(function(){
    if(typeof updateSig === 'function'){
      updateSig();
      setInterval(function(){ if(!document.hidden) updateSig(); }, 3000);
    }
  }, 300);

  setInterval(function(){
    if(document.hidden) return;
    var logPage = document.getElementById('page-log');
    if(logPage && logPage.classList.contains('active')) loadXrayLog();
  }, 10000);

  setInterval(function(){
    if(document.hidden) return;
    var profPage = document.getElementById('page-profil');
    if(profPage && profPage.classList.contains('active')) pingTazele();
  }, 60000);

  /* 6. Post-boot deferred refreshes */
  setTimeout(function(){ if(typeof loadConfig === 'function') loadConfig(); }, 800);
  setTimeout(loadTTL, 1300);
  setTimeout(loadGeoInfo, 1500);
  setTimeout(refixProfiles, 1700);
  setTimeout(function(){
    stalePingTemizle();
    renderProfs();
    var pg = document.getElementById('page-profil');
    if(pg && pg.classList.contains('active')) pingTazele();
  }, 1800);

  /* 7. Anti-FOUC reveal */
  document.documentElement.style.visibility = '';
  setTimeout(function(){ document.documentElement.style.visibility = ''; }, 500);
  function reveal(){ document.body.classList.add('x28ready'); }
  function go(){
    requestAnimationFrame(function(){ requestAnimationFrame(reveal); });
  }
  if(document.readyState === 'complete' || document.readyState === 'interactive') go();
  else document.addEventListener('DOMContentLoaded', go);
  setTimeout(reveal, 800);
})();
