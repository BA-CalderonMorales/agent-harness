(function () {
  'use strict';

  const AH = window.AH;
  let busyPoll = null;

  function $(id) { return document.getElementById(id); }

  AH.applyStateMeta = function () {
    const state = AH.state;
    if (!state) return;
    const dot = $('connDot');
    const text = $('connText');
    const label = state.providerLabel || state.provider || 'Not connected';
    let summary = label;
    if (state.model) summary += ' · ' + state.model;
    summary += state.platform === 'android' ? ' · On-device' : ' · Local server';
    text.textContent = summary;
    dot.className = 'conn-dot' + (AH.busy ? ' busy' : state.ready ? ' ready' : '');
    $('connChip').title = summary + (state.endpoint ? ' · ' + state.endpoint : '');

    const banner = $('setupBanner');
    const bannerText = $('setupBannerText');
    const ready = !!state.ready;
    banner.classList.toggle('hidden', ready || AH.busy);
    if (!ready) {
      bannerText.textContent = state.notice || 'Choose a provider and enter an API key, or point at a local server on your network.';
    }
    const emptyTitle = $('chatEmptyTitle');
    const emptyText = $('chatEmptyText');
    if (emptyTitle && emptyText) {
      if (!ready) {
        emptyTitle.textContent = 'Connect a model to start';
        emptyText.textContent = state.notice || 'Use a hosted API key or a local OpenAI-compatible endpoint on your network.';
      } else {
        emptyTitle.textContent = 'What should we build?';
        emptyText.textContent = 'Ask about the workspace, plan a change, or let the agent inspect files and run tools on this device.';
      }
    }
    AH.updateComposer();
  };

  AH.switchTab = function (tab) {
    if (!tab) tab = 'chat';
    AH.tab = tab;
    document.querySelectorAll('.tab').forEach(function (sec) {
      sec.classList.toggle('active', sec.id === 'tab-' + tab);
    });
    document.querySelectorAll('.tab-btn').forEach(function (btn) {
      btn.classList.toggle('active', btn.getAttribute('data-tab') === tab);
    });
    if (tab === 'chat') {
      if (!(AH.chat && AH.chat.live)) AH.renderTranscript();
      const input = $('input');
      if (input) input.blur();
    }
    if (tab === 'sessions') AH.renderSessions();
    if (tab === 'settings') AH.renderSettings();
    if (tab === 'logs') AH.loadLogs(true);
  };

  function stopBusyPoll() {
    if (busyPoll) { clearInterval(busyPoll); busyPoll = null; }
  }

  function startBusyPoll() {
    if (busyPoll) return;
    busyPoll = setInterval(async function () {
      try {
        const state = await AH.req('/api/state');
        AH.state = state;
        if (!state.busy) {
          stopBusyPoll();
          AH.busy = false;
          AH.applyStateMeta();
          AH.updateComposer();
          AH.renderTranscript();
          AH.renderSessions();
          if (AH.tab === 'settings') AH.renderSettings();
        }
      } catch (_) { /* keep polling while the connection recovers */ }
    }, 1200);
  }

  AH.refreshState = async function (opts) {
    opts = opts || {};
    try {
      const state = await AH.req('/api/state');
      AH.state = state;
      if (!AH.chat || !AH.chat.live) AH.busy = !!state.busy;
      AH.applyStateMeta();
      if (!opts.quiet) {
        if (AH.tab === 'chat' && !(AH.chat && AH.chat.live)) AH.renderTranscript();
        if (AH.tab === 'sessions') AH.renderSessions();
        if (AH.tab === 'settings') AH.renderSettings();
        if (AH.tab === 'logs') AH.loadLogs(true);
      }
      if (state.busy && !(AH.chat && AH.chat.live)) startBusyPoll();
      return state;
    } catch (err) {
      if (!opts.quiet) AH.toast((err && err.message) || 'Could not refresh', 2800);
      return null;
    }
  };

  async function boot() {
    const params = new URLSearchParams(window.location.search);
    let token = params.get('token') || '';
    if (token) {
      try { sessionStorage.setItem('ah_token', token); } catch (_) {}
      if (window.history && window.history.replaceState) {
        window.history.replaceState(null, '', window.location.pathname);
      }
    } else {
      try { token = sessionStorage.getItem('ah_token') || ''; } catch (_) {}
    }
    AH.token = token;

    $('tab-chat').classList.add('active');

    document.querySelectorAll('.tab-btn').forEach(function (btn) {
      btn.addEventListener('click', function () {
        AH.switchTab(btn.getAttribute('data-tab'));
        if (btn.getAttribute('data-tab') === 'settings') AH.refreshState({ quiet: true });
      });
    });

    $('connChip').addEventListener('click', function () { AH.switchTab('settings'); });
    $('refreshBtn').addEventListener('click', function () {
      AH.refreshState({ quiet: false }).then(function (state) {
        if (state) AH.toast('Refreshed', 1200);
      });
    });
    $('setupBannerBtn').addEventListener('click', function () { AH.openConnectSheet(); });
    $('sheetClose').addEventListener('click', function () { AH.closeSheet(false); });
    $('sheetBackdrop').addEventListener('click', function (e) {
      if (e.target === $('sheetBackdrop')) AH.closeSheet(false);
    });
    $('newSessionBtn').addEventListener('click', function () { AH.newSession(); });
    $('sessionSearch').addEventListener('input', function (e) { AH.setSessionFilter(e.target.value); });
    $('logsRefreshBtn').addEventListener('click', function () { AH.loadLogs(false); });
    document.querySelectorAll('#logFilters .chip').forEach(function (chip) {
      chip.addEventListener('click', function () {
        document.querySelectorAll('#logFilters .chip').forEach(function (c) { c.classList.remove('active'); });
        chip.classList.add('active');
        AH.setLogFilter(chip.getAttribute('data-level'));
      });
    });
    document.addEventListener('keydown', function (e) {
      if (e.key === 'Escape' && AH.sheetOpen()) AH.closeSheet(false);
    });

    AH.initChat();
    AH.renderTranscript();
    AH.updateComposer();

    const state = await AH.refreshState({ quiet: true });
    if (state) {
      // Quiet refresh skips rendering; paint the restored state now so a
      // resumed session is visible on first load.
      AH.renderTranscript();
      AH.renderSessions();
      AH.renderSettings();
    } else {
      AH.toast('Could not reach the local server.', 3200);
    }
    if (state && state.busy && !(AH.chat && AH.chat.live)) {
      AH.busy = true;
      AH.applyStateMeta();
      AH.updateComposer();
      startBusyPoll();
    }

    document.addEventListener('visibilitychange', function () {
      if (document.visibilityState === 'visible' && !AH.busy) {
        AH.refreshState({ quiet: true });
      }
    });
    setInterval(function () {
      if (AH.tab === 'logs' && !document.hidden) AH.loadLogs(true);
    }, 3000);
  }

  window.AHBack = function () {
    if (AH.sheetOpen && AH.sheetOpen()) { AH.closeSheet(false); return true; }
    if (AH.tab !== 'chat') { AH.switchTab('chat'); return true; }
    return false;
  };

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', boot);
  } else {
    boot();
  }
})();
