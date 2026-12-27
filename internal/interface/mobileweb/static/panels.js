(function () {
  'use strict';

  const AH = window.AH;
  let sessionFilter = '';
  let logs = [];
  let logFilter = 'all';

  function el(tag, cls, text) {
    const node = document.createElement(tag);
    if (cls) node.className = cls;
    if (text != null) node.textContent = text;
    return node;
  }

  function svgIcon(path) {
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('aria-hidden', 'true');
    const p = document.createElementNS('http://www.w3.org/2000/svg', 'path');
    p.setAttribute('d', path);
    svg.appendChild(p);
    return svg;
  }

  function emptyState(title, text) {
    const wrap = el('div', 'empty-inline');
    wrap.appendChild(el('strong', '', title));
    wrap.appendChild(document.createTextNode(text));
    return wrap;
  }

  function handleError(err) {
    AH.toast((err && err.message) || 'Request failed', 3200);
  }

  async function applyStateResponse(res) {
    AH.state = res.state;
    AH.applyStateMeta();
    AH.updateComposer();
  }

  // ---- Sessions ----

  AH.setSessionFilter = function (value) {
    sessionFilter = String(value || '').trim().toLowerCase();
    AH.renderSessions();
  };

  AH.renderSessions = function () {
    const list = document.getElementById('sessionList');
    if (!list) return;
    list.textContent = '';
    const state = AH.state || {};
    const sessions = state.sessions || [];
    if (!sessions.length) {
      list.appendChild(emptyState('No saved sessions yet', 'Start a chat and it will appear here.'));
      return;
    }
    const filtered = sessions.filter(function (s) {
      if (!sessionFilter) return true;
      return (s.title || '').toLowerCase().indexOf(sessionFilter) >= 0 ||
        (s.model || '').toLowerCase().indexOf(sessionFilter) >= 0;
    });
    if (!filtered.length) {
      list.appendChild(emptyState('No matches', 'Try a different filter.'));
      return;
    }
    filtered.forEach(function (s) {
      const card = el('div', 'session-card' + (s.isActive ? ' active' : ''));
      const main = el('button', 'session-main');
      main.type = 'button';
      const title = el('div', 'session-title');
      title.appendChild(el('span', '', s.title || 'Session'));
      if (s.isActive) title.appendChild(el('span', 'badge', 'Active'));
      main.appendChild(title);
      const metaParts = [];
      metaParts.push((s.messageCount || 0) + ' messages');
      if (s.model) metaParts.push(s.model);
      if (s.updatedAt) metaParts.push(AH.relTime(s.updatedAt));
      main.appendChild(el('div', 'session-meta', metaParts.join(' · ')));
      main.addEventListener('click', async function () {
        if (s.isActive) { AH.switchTab('chat'); return; }
        try {
          const res = await AH.req('/api/sessions/select', { body: { id: s.id } });
          await applyStateResponse(res);
          AH.renderTranscript();
          AH.renderSessions();
          AH.switchTab('chat');
          AH.toast('Session loaded');
        } catch (err) { handleError(err); }
      });
      const del = el('button', 'session-del');
      del.type = 'button';
      del.setAttribute('aria-label', 'Delete session');
      del.appendChild(svgIcon('M5 7h14M10 11v6M14 11v6M6 7l1 12h10l1-12M9 7V5h6v2'));
      del.addEventListener('click', function () {
        AH.confirmSheet({
          title: 'Delete session?',
          message: 'This removes the saved conversation "' + (s.title || 'Session') + '" from this device.',
          confirmLabel: 'Delete',
          danger: true,
          onConfirm: async function () {
            try {
              const res = await AH.req('/api/sessions/delete', { body: { id: s.id } });
              await applyStateResponse(res);
              AH.renderSessions();
              if (s.isActive) AH.renderTranscript();
              AH.toast('Session deleted');
            } catch (err) { handleError(err); }
          }
        });
      });
      card.appendChild(main);
      card.appendChild(del);
      list.appendChild(card);
    });
  };

  AH.newSession = async function () {
    try {
      const res = await AH.req('/api/sessions/new', { body: {} });
      await applyStateResponse(res);
      AH.renderTranscript();
      AH.renderSessions();
      AH.switchTab('chat');
      AH.toast('Started a new chat');
    } catch (err) { handleError(err); }
  };

  // ---- Settings ----

  function settingMap() {
    const map = {};
    const rows = (AH.state && AH.state.settings) || [];
    rows.forEach(function (s) { map[s.key] = s; });
    return map;
  }

  async function postSetting(key, value, message) {
    if (AH.busy) {
      AH.toast('Stop the current turn before changing settings.');
      AH.renderSettings();
      return;
    }
    try {
      const before = (AH.state && AH.state.settings) || [];
      const old = before.find(function (s) { return s.key === key; });
      if (old && String(old.value == null ? '' : old.value) === String(value) && old.type !== 'bool') return;
      const res = await AH.req('/api/settings', { body: { key: key, value: String(value) } });
      await applyStateResponse(res);
      AH.renderSettings();
      if (message) AH.toast(message);
    } catch (err) {
      handleError(err);
      AH.renderSettings();
    }
  }

  function row(label, desc, control, stacked) {
    const wrap = el('div', 'field-row' + (stacked ? ' stacked' : ''));
    const copy = el('div');
    copy.appendChild(el('div', 'field-label', label));
    if (desc) copy.appendChild(el('div', 'field-desc', desc));
    const holder = el('div', 'field-control');
    holder.appendChild(control);
    wrap.appendChild(copy);
    wrap.appendChild(holder);
    return wrap;
  }

  function selectControl(options, value, onChange) {
    const select = document.createElement('select');
    options.forEach(function (opt) {
      const o = document.createElement('option');
      o.value = opt;
      o.textContent = opt;
      select.appendChild(o);
    });
    if (value) select.value = value;
    select.disabled = AH.busy;
    select.addEventListener('change', function () { onChange(select.value); });
    return select;
  }

  function segmented(options, labels, value, onChange) {
    const wrap = el('div', 'segmented');
    options.forEach(function (opt, i) {
      const btn = el('button', value === opt ? 'active' : '', labels[i] || opt);
      btn.type = 'button';
      btn.disabled = AH.busy;
      btn.addEventListener('click', function () { if (value !== opt) onChange(opt); });
      wrap.appendChild(btn);
    });
    return wrap;
  }

  function numberControl(value, step, min, max, onChange) {
    const input = document.createElement('input');
    input.type = 'number';
    input.inputMode = 'decimal';
    input.value = value == null ? '' : value;
    if (step) input.step = step;
    if (min != null) input.min = min;
    if (max != null) input.max = max;
    input.disabled = AH.busy;
    input.addEventListener('change', function () {
      if (input.value.trim() === '') return;
      onChange(input.value.trim());
    });
    return input;
  }

  function switchControl(checked, onChange) {
    const label = el('label', 'switch');
    const input = document.createElement('input');
    input.type = 'checkbox';
    input.checked = !!checked;
    input.disabled = AH.busy;
    input.addEventListener('change', function () { onChange(input.checked); });
    label.appendChild(input);
    label.appendChild(el('span'));
    return label;
  }

  function sectionTitle(text) {
    return el('div', 'settings-section-title', text);
  }

  AH.renderSettings = function () {
    const body = document.getElementById('settingsBody');
    if (!body || !AH.state) return;
    body.textContent = '';
    const state = AH.state;
    const map = settingMap();

    // Connection card
    body.appendChild(sectionTitle('Connection'));
    const connCard = el('div', 'settings-card conn-card');
    const connTop = el('div', 'conn-top');
    const connInfo = el('div');
    connInfo.appendChild(el('div', 'conn-provider', state.providerLabel || state.provider || 'Not connected'));
    connInfo.appendChild(el('div', 'conn-model', state.model || 'No model selected'));
    if (state.endpoint) connInfo.appendChild(el('div', 'conn-endpoint', state.endpoint));
    const changeBtn = el('button', 'btn small', 'Change');
    changeBtn.type = 'button';
    changeBtn.addEventListener('click', function () { AH.openConnectSheet(); });
    connTop.appendChild(connInfo);
    connTop.appendChild(changeBtn);
    connCard.appendChild(connTop);
    const connNote = el('div', 'conn-note');
    const dot = el('span', 'conn-dot' + (state.ready ? ' ready' : ''));
    connNote.appendChild(dot);
    connNote.appendChild(document.createTextNode(
      state.ready
        ? (state.platform === 'android' ? 'Ready · runs on this device' : 'Ready · local server')
        : (state.notice || 'Not connected — add a provider to begin')
    ));
    connCard.appendChild(connNote);
    const connTooltip = el('div', 'conn-endpoint', state.platform === 'android' ? 'On-device runtime' : 'Local server runtime');
    connTooltip.style.marginTop = '8px';
    connCard.appendChild(connTooltip);
    body.appendChild(connCard);

    // Agent behavior
    body.appendChild(sectionTitle('Agent behavior'));
    const behavior = el('div', 'settings-card');
    const permission = map.permissions || { value: 'workspace-write', options: ['read-only', 'workspace-write', 'danger-full-access'], description: 'Preset that controls which tools can run.' };
    behavior.appendChild(row(
      'Permission mode',
      permission.description || 'Preset that controls which tools can run.',
      selectControl(permission.options || ['read-only', 'workspace-write', 'danger-full-access'], permission.value, function (v) {
        postSetting('permissions', v, 'Permission mode updated');
      }),
      true
    ));
    const exec = map.execution_mode || { value: 'interactive', options: ['interactive', 'yolo'], description: 'Ask before risky commands, or approve automatically.' };
    behavior.appendChild(row(
      'Execution mode',
      exec.description || 'Ask before risky commands, or approve automatically.',
      segmented(exec.options || ['interactive', 'yolo'], ['Ask first', 'Auto-approve'], exec.value, function (v) {
        postSetting('execution_mode', v, v === 'yolo' ? 'Commands auto-approve this session' : 'Command approval restored');
      })
    ));
    const persona = map.persona || { value: 'developer', options: ['developer', 'designer', 'pm', 'scientist', 'explorer'], description: 'Behavior mode for replies.' };
    behavior.appendChild(row(
      'Persona',
      persona.description || 'Behavior mode for replies.',
      selectControl(persona.options || ['developer', 'designer', 'pm', 'scientist', 'explorer'], persona.value, function (v) {
        postSetting('persona', v, 'Persona updated');
      })
    ));
    const effort = map.reasoning_effort || { value: 'medium', options: ['low', 'medium', 'high'], description: 'Reasoning effort sent per request.' };
    behavior.appendChild(row(
      'Reasoning effort',
      effort.description || 'Reasoning effort sent per request.',
      segmented(effort.options || ['low', 'medium', 'high'], ['Low', 'Medium', 'High'], effort.value, function (v) {
        postSetting('reasoning_effort', v, 'Reasoning effort updated');
      })
    ));
    const temperature = map.temperature || { value: '0.20' };
    behavior.appendChild(row(
      'Temperature',
      'Lower is more deterministic (0.0–2.0).',
      numberControl(temperature.value, '0.05', 0, 2, function (v) { postSetting('temperature', v, 'Temperature saved'); })
    ));
    const maxTokens = map.max_tokens || { value: '4096' };
    behavior.appendChild(row(
      'Max tokens',
      'Maximum reply length per turn.',
      numberControl(maxTokens.value, '256', 256, 200000, function (v) { postSetting('max_tokens', v, 'Max tokens saved'); })
    ));
    const contextLen = map.context_length || { value: '8192' };
    behavior.appendChild(row(
      'Context length',
      'Configured token budget for context.',
      numberControl(contextLen.value, '1024', 1024, 2000000, function (v) { postSetting('context_length', v, 'Context length saved'); })
    ));
    body.appendChild(behavior);

    // Granular permissions
    body.appendChild(sectionTitle('Tool permissions'));
    const perms = el('div', 'settings-card');
    [
      ['perm_read', 'Allow read', 'Read and search files and the web.'],
      ['perm_write', 'Allow write', 'Create and edit files in the workspace.'],
      ['perm_delete', 'Allow delete', 'Remove or move files in the workspace.'],
      ['perm_execute', 'Allow execute', 'Run shell commands; approval mode still controls consent.']
    ].forEach(function (item) {
      const s = map[item[0]] || { boolValue: false };
      perms.appendChild(row(item[1], item[2], switchControl(s.boolValue, function (checked) {
        postSetting(item[0], checked ? 'true' : 'false', item[1] + (checked ? ' enabled' : ' disabled'));
      })));
    });
    body.appendChild(perms);

    // Workspace
    body.appendChild(sectionTitle('Workspace'));
    const workspaceCard = el('div', 'settings-card conn-card');
    workspaceCard.appendChild(el('div', 'field-label', 'Workspace folder'));
    const pathBox = el('div', 'workspace-path', state.workspace || '');
    pathBox.style.marginTop = '8px';
    workspaceCard.appendChild(pathBox);
    const wsNote = el('div', 'conn-note');
    wsNote.textContent = state.platform === 'android'
      ? 'Files stay in this app’s private workspace. Shell commands run inside the app sandbox.'
      : 'The agent reads and writes files under this folder.';
    workspaceCard.appendChild(wsNote);
    const copyBtn = el('button', 'btn ghost small', 'Copy path');
    copyBtn.type = 'button';
    copyBtn.style.marginTop = '10px';
    copyBtn.addEventListener('click', async function () {
      try {
        await navigator.clipboard.writeText(state.workspace || '');
        AH.toast('Workspace path copied');
      } catch (_) { AH.toast(state.workspace || '', 3200); }
    });
    workspaceCard.appendChild(copyBtn);
    body.appendChild(workspaceCard);

    body.appendChild(el('div', 'settings-version', 'Agent Harness ' + (state.version || 'dev')));
  };

  // ---- Logs ----

  AH.setLogFilter = function (level) {
    logFilter = level || 'all';
    AH.renderLogs();
  };

  AH.renderLogs = function () {
    const list = document.getElementById('logList');
    if (!list) return;
    list.textContent = '';
    const rows = logs.filter(function (entry) {
      return logFilter === 'all' || entry.level === logFilter;
    });
    if (!rows.length) {
      list.appendChild(emptyState('No activity yet', 'Diagnostics from turns, tools, and providers will appear here.'));
      return;
    }
    rows.slice().reverse().forEach(function (entry) {
      const row = el('div', 'log-row' + (entry.level === 'error' || entry.level === 'panic' ? ' error-row' : entry.level === 'warning' ? ' warning-row' : ''));
      const top = el('div', 'log-top');
      top.appendChild(el('span', 'log-level ' + (entry.level || 'info'), entry.level || 'info'));
      top.appendChild(el('span', 'log-site', entry.site || ''));
      top.appendChild(el('span', 'log-time', AH.clock(entry.timestamp)));
      row.appendChild(top);
      let text = entry.message || '';
      if (entry.detail) text += (text ? '\n' : '') + entry.detail;
      if (!text) text = entry.caller || '';
      row.appendChild(el('div', 'log-msg', text));
      list.appendChild(row);
    });
  };

  AH.loadLogs = async function (silent) {
    try {
      const data = await AH.req('/api/logs');
      logs = data.entries || [];
      AH.renderLogs();
    } catch (err) {
      if (!silent) handleError(err);
    }
  };

  AH.refreshPanels = function () { logs = logs; };
})();
