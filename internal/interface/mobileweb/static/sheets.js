(function () {
  'use strict';

  const AH = window.AH;
  let sheetOnClose = null;
  let pendingRequestId = null;

  function el(tag, cls, text) {
    const node = document.createElement(tag);
    if (cls) node.className = cls;
    if (text != null) node.textContent = text;
    return node;
  }

  AH.openSheet = function (title, body, opts) {
    opts = opts || {};
    document.getElementById('sheetTitle').textContent = title;
    const holder = document.getElementById('sheetBody');
    holder.textContent = '';
    if (body) holder.appendChild(body);
    sheetOnClose = typeof opts.onClose === 'function' ? opts.onClose : null;
    document.getElementById('sheetBackdrop').classList.remove('hidden');
    holder.scrollTop = 0;
  };

  AH.closeSheet = function (skipCallback) {
    const cb = sheetOnClose;
    sheetOnClose = null;
    document.getElementById('sheetBackdrop').classList.add('hidden');
    document.getElementById('sheetBody').textContent = '';
    if (!skipCallback && cb) cb();
  };

  AH.sheetOpen = function () {
    return !document.getElementById('sheetBackdrop').classList.contains('hidden');
  };

  // dismissRequestSheet closes an approval or question sheet without sending a
  // reply. The turn has ended, so the server no longer waits for an answer.
  AH.dismissRequestSheet = function () {
    if (!pendingRequestId) return;
    pendingRequestId = null;
    if (AH.sheetOpen()) AH.closeSheet(true);
  };

  // confirmSheet asks before a destructive action, then runs onConfirm.
  AH.confirmSheet = function (opts) {
    const body = el('div');
    body.appendChild(el('p', 'sheet-copy', opts.message || ''));
    const actions = el('div', 'sheet-actions');
    const cancel = el('button', 'btn ghost', opts.cancelLabel || 'Cancel');
    cancel.type = 'button';
    const confirm = el('button', 'btn ' + (opts.danger ? 'danger' : 'primary'), opts.confirmLabel || 'Confirm');
    confirm.type = 'button';
    cancel.addEventListener('click', function () { AH.closeSheet(true); });
    confirm.addEventListener('click', function () {
      AH.closeSheet(true);
      if (opts.onConfirm) opts.onConfirm();
    });
    actions.appendChild(cancel);
    actions.appendChild(confirm);
    body.appendChild(actions);
    AH.openSheet(opts.title || 'Confirm', body);
  };

  function field(labelText, control, hint) {
    const wrap = el('div', 'sheet-field');
    const label = el('label', '', labelText);
    wrap.appendChild(label);
    wrap.appendChild(control);
    if (hint) wrap.appendChild(el('div', 'hint', hint));
    return wrap;
  }

  function inlineMessage(cls) {
    const node = el('div', cls + ' hidden');
    return {
      node: node,
      show: function (text) { node.textContent = text; node.classList.remove('hidden'); },
      hide: function () { node.textContent = ''; node.classList.add('hidden'); }
    };
  }

  // Connect sheet: provider, key, endpoint, and model. Mirrors the TUI
  // login wizard so first-run setup is one sheet on a phone.
  AH.openConnectSheet = async function () {
    const body = el('div');
    body.appendChild(el('p', 'sheet-copy', 'Pick a provider. Hosted providers need an API key; local servers use the endpoint URL.'));
    const loading = el('div', 'inline-note', 'Loading providers…');
    body.appendChild(loading);
    AH.openSheet('Connect provider', body);

    let providers = [];
    try {
      const data = await AH.req('/api/providers');
      providers = data.providers || [];
    } catch (err) {
      loading.className = 'inline-error';
      loading.textContent = 'Could not load providers: ' + (err.message || 'unknown error');
      return;
    }
    if (!AH.sheetOpen()) return;
    body.textContent = '';
    body.appendChild(el('p', 'sheet-copy', 'Pick a provider. Hosted providers need an API key; local servers use the endpoint URL.'));

    const state = AH.state || {};
    const isAndroid = state.platform === 'android';
    const providerSelect = document.createElement('select');
    const localGroup = document.createElement('optgroup');
    localGroup.label = 'Local and on-device';
    const hostedGroup = document.createElement('optgroup');
    hostedGroup.label = 'Hosted inference';
    providers.forEach(function (p) {
      const opt = document.createElement('option');
      opt.value = p.id;
      opt.textContent = p.label || p.id;
      (p.local ? localGroup : hostedGroup).appendChild(opt);
    });
    if (localGroup.childElementCount) providerSelect.appendChild(localGroup);
    if (hostedGroup.childElementCount) providerSelect.appendChild(hostedGroup);
    if (state.provider) providerSelect.value = state.provider;
    if (!providerSelect.value && providers.length) providerSelect.value = providers[0].id;

    const blurb = el('div', 'inline-note', '');
    const keyInput = document.createElement('input');
    keyInput.type = 'password';
    keyInput.autocomplete = 'off';
    keyInput.spellcheck = false;
    const keyField = field('API key', keyInput, 'Stored in the app-private credential store and never shown again.');
    const endpointInput = document.createElement('input');
    endpointInput.type = 'url';
    endpointInput.autocomplete = 'off';
    endpointInput.spellcheck = false;
    endpointInput.placeholder = 'http://192.168.1.20:8080/v1';
    const endpointField = field('Endpoint URL', endpointInput, 'OpenAI-compatible base URL. Use a LAN address for a server on your computer.');
    const modelInput = document.createElement('input');
    modelInput.type = 'text';
    modelInput.autocomplete = 'off';
    modelInput.spellcheck = false;
    modelInput.placeholder = 'Model id';
    const datalist = document.createElement('datalist');
    datalist.id = 'connectModels';
    modelInput.setAttribute('list', 'connectModels');
    const fetchBtn = el('button', 'btn ghost small', 'Fetch models');
    fetchBtn.type = 'button';
    fetchBtn.style.marginTop = '6px';
    const modelWrap = field('Model', modelInput, 'Fetch the list from the endpoint, or type a model id.');
    modelWrap.appendChild(fetchBtn);
    modelWrap.appendChild(datalist);

    const warning = inlineMessage('inline-warning');
    const errorBox = inlineMessage('inline-error');
    const connectBtn = el('button', 'btn primary', 'Connect');
    connectBtn.type = 'button';
    const cancelBtn = el('button', 'btn ghost', 'Cancel');
    cancelBtn.type = 'button';
    const actions = el('div', 'sheet-actions');
    actions.appendChild(cancelBtn);
    actions.appendChild(connectBtn);

    body.appendChild(field('Provider', providerSelect));
    body.appendChild(blurb);
    body.appendChild(keyField);
    body.appendChild(endpointField);
    body.appendChild(modelWrap);
    body.appendChild(warning.node);
    body.appendChild(errorBox.node);
    body.appendChild(actions);

    let fetchGen = 0;
    function currentProvider() {
      for (let i = 0; i < providers.length; i++) {
        if (providers[i].id === providerSelect.value) return providers[i];
      }
      return providers[0] || null;
    }

    function defaultEndpointForInput(p) {
      const ep = p.defaultEndpoint || '';
      // On a phone, a loopback default points at the phone itself. Ask for
      // the computer's LAN address instead of pre-filling an unreachable URL.
      if (p.local && isAndroid && /^https?:\/\/(127\.0\.0\.1|localhost|\[::1\])[:/]/i.test(ep)) return '';
      return ep;
    }

    function syncProviderDefaults() {
      const p = currentProvider();
      if (!p) return;
      blurb.textContent = p.blurb || '';
      keyField.classList.toggle('hidden', !!p.local);
      keyInput.placeholder = p.hasStoredKey ? 'Using saved key (leave blank)' : 'Paste your API key';
      endpointInput.value = defaultEndpointForInput(p);
      const hint = endpointField.querySelector('.hint');
      if (hint) {
        hint.textContent = p.local && isAndroid
          ? 'On a phone, enter the server address on your Wi-Fi network, for example http://192.168.1.20:8080/v1.'
          : 'OpenAI-compatible base URL. Use a LAN address for a server on your computer.';
      }
      modelInput.value = p.defaultModel || '';
      warning.hide();
      errorBox.hide();
    }

    async function loadModels() {
      const p = currentProvider();
      if (!p) return;
      const apiKey = keyInput.value.trim();
      if (!p.local && !apiKey && !p.hasStoredKey) {
        warning.show('Enter an API key first, or type a model id directly.');
        return;
      }
      if (p.local && isAndroid && !endpointInput.value.trim()) {
        warning.show('Enter the server URL on your Wi-Fi network first.');
        return;
      }
      const gen = ++fetchGen;
      fetchBtn.disabled = true;
      fetchBtn.textContent = 'Fetching…';
      warning.hide();
      errorBox.hide();
      try {
        const data = await AH.req('/api/login/models', {
          body: { provider: p.id, api_key: apiKey, endpoint: endpointInput.value.trim() }
        });
        if (gen !== fetchGen) return;
        datalist.textContent = '';
        const models = data.models || [];
        let picked = '';
        models.forEach(function (m) {
          const opt = document.createElement('option');
          opt.value = m.ID || m.id;
          opt.label = m.Name || m.ID || m.id;
          datalist.appendChild(opt);
          if (!picked && m.IsDefault) picked = m.ID || m.id;
        });
        if (models.length && (!modelInput.value.trim() || data.recommend)) {
          modelInput.value = picked || models[0].ID || models[0].id;
        }
        if (data.warning) warning.show(data.warning);
      } catch (err) {
        if (gen !== fetchGen) return;
        warning.show('Model list unavailable: ' + (err.message || 'unknown error') + '. You can still type a model id.');
      } finally {
        if (gen === fetchGen) {
          fetchBtn.disabled = false;
          fetchBtn.textContent = 'Fetch models';
        }
      }
    }

    providerSelect.addEventListener('change', function () {
      syncProviderDefaults();
      const p = currentProvider();
      if (!p) return;
      if (p.local ? (!isAndroid || endpointInput.value.trim()) : (p.hasStoredKey || keyInput.value.trim())) loadModels();
    });
    keyInput.addEventListener('change', function () {
      const p = currentProvider();
      if (p && !p.local && keyInput.value.trim()) loadModels();
    });
    endpointInput.addEventListener('change', function () {
      const p = currentProvider();
      if (p && p.local && endpointInput.value.trim()) loadModels();
    });
    fetchBtn.addEventListener('click', loadModels);
    cancelBtn.addEventListener('click', function () { AH.closeSheet(true); });
    connectBtn.addEventListener('click', async function () {
      const p = currentProvider();
      if (!p) return;
      const apiKey = keyInput.value.trim();
      if (!p.local && !apiKey && !p.hasStoredKey) {
        errorBox.show('Enter an API key for ' + (p.label || p.id) + '.');
        return;
      }
      const model = modelInput.value.trim() || p.defaultModel || '';
      const endpoint = endpointInput.value.trim();
      if (p.local && !endpoint) {
        errorBox.show(isAndroid ? 'Enter the server URL on your Wi-Fi network.' : 'Enter the endpoint URL.');
        return;
      }
      errorBox.hide();
      connectBtn.disabled = true;
      connectBtn.textContent = 'Connecting…';
      try {
        const res = await AH.req('/api/connect', {
          body: { provider: p.id, api_key: apiKey, model: model, endpoint: endpoint }
        });
        AH.state = res.state;
        AH.busy = false;
        AH.applyStateMeta();
        AH.updateComposer();
        AH.closeSheet(true);
        AH.renderTranscript();
        AH.renderSessions();
        AH.renderSettings();
        AH.switchTab('chat');
        AH.toast('Connected to ' + (p.label || p.id));
      } catch (err) {
        errorBox.show(err.message || 'Could not connect.');
        connectBtn.disabled = false;
        connectBtn.textContent = 'Connect';
      }
    });

    syncProviderDefaults();
    const active = currentProvider();
    if (active && (active.local ? (!isAndroid || endpointInput.value.trim()) : active.hasStoredKey)) loadModels();
  };

  // Approval sheet: shown while the agent waits on a tool permission.
  AH.showApprovalSheet = function (ev) {
    let resolved = false;
    let busy = false;
    const body = el('div');
    const meta = el('div', 'sheet-copy');
    meta.textContent = (ev.display || ev.tool || 'Tool') + (ev.destructive ? ' · destructive' : '');
    if (ev.destructive) {
      const tag = el('span', 'destructive-tag', 'review closely');
      meta.appendChild(tag);
    }
    body.appendChild(meta);
    if (ev.description) body.appendChild(el('p', 'sheet-copy', ev.description));
    if (ev.command) {
      const block = el('div', 'sheet-block');
      block.textContent = ev.command;
      body.appendChild(block);
    }
    if (ev.preview) {
      const preview = el('div', 'sheet-block');
      preview.textContent = ev.preview;
      body.appendChild(preview);
    }
    const noteLabel = el('label', '', 'Note for the agent (optional)');
    noteLabel.style.cssText = 'display:block;font-size:12px;font-weight:600;color:var(--muted);margin-bottom:5px';
    const noteInput = document.createElement('textarea');
    noteInput.rows = 2;
    noteInput.placeholder = 'Why reject, or what to try instead';
    noteInput.style.cssText = 'width:100%;padding:9px 11px;border-radius:10px;border:1px solid var(--border);background:var(--surface-2);color:var(--text);resize:vertical;outline:none;margin-bottom:10px';
    body.appendChild(noteLabel);
    body.appendChild(noteInput);
    const errorBox = inlineMessage('inline-error');
    body.appendChild(errorBox.node);
    const actions = el('div', 'sheet-actions');
    const rejectBtn = el('button', 'btn danger', 'Reject');
    const onceBtn = el('button', 'btn primary', 'Approve once');
    const allBtn = el('button', 'btn', 'Always this session');
    [rejectBtn, onceBtn, allBtn].forEach(function (b) { b.type = 'button'; actions.appendChild(b); });
    body.appendChild(actions);

    async function decide(decision) {
      if (busy) return;
      busy = true;
      errorBox.hide();
      rejectBtn.disabled = true;
      onceBtn.disabled = true;
      allBtn.disabled = true;
      try {
        await AH.req('/api/approval', {
          body: { id: ev.id, decision: decision, note: noteInput.value.trim() }
        });
        resolved = true;
        if (pendingRequestId === ev.id) pendingRequestId = null;
        AH.closeSheet(true);
      } catch (err) {
        errorBox.show(err.message || 'Could not send decision.');
        busy = false;
        rejectBtn.disabled = false;
        onceBtn.disabled = false;
        allBtn.disabled = false;
      }
    }
    rejectBtn.addEventListener('click', function () { decide('reject'); });
    onceBtn.addEventListener('click', function () { decide('approve'); });
    allBtn.addEventListener('click', function () { decide('approve_all'); });

    AH.openSheet('Approve tool call', body, {
      onClose: function () {
        if (pendingRequestId === ev.id) pendingRequestId = null;
        if (resolved) return;
        AH.req('/api/approval', { body: { id: ev.id, decision: 'reject', note: '' } }).catch(function () {});
      }
    });
    pendingRequestId = ev.id;
  };

  // Question sheet: ask_user_question tool options or a free-text answer.
  AH.showQuestionSheet = function (ev) {
    let resolved = false;
    let busy = false;
    const body = el('div');
    body.appendChild(el('p', 'sheet-copy', ev.question || 'The agent has a question.'));
    const errorBox = inlineMessage('inline-error');
    const options = ev.options || [];
    const actions = el('div', 'sheet-actions');
    const cancelBtn = el('button', 'btn ghost', 'Cancel');
    cancelBtn.type = 'button';

    async function answer(value, cancelled) {
      if (busy) return;
      busy = true;
      errorBox.hide();
      try {
        await AH.req('/api/question', { body: { id: ev.id, answer: value || '', cancelled: !!cancelled } });
        resolved = true;
        if (pendingRequestId === ev.id) pendingRequestId = null;
        AH.closeSheet(true);
      } catch (err) {
        errorBox.show(err.message || 'Could not send answer.');
        busy = false;
      }
    }

    options.forEach(function (option) {
      const btn = el('button', 'option-btn', option);
      btn.type = 'button';
      btn.addEventListener('click', function () { answer(option, false); });
      body.appendChild(btn);
    });
    if (!options.length) {
      const input = document.createElement('input');
      input.type = 'text';
      input.placeholder = 'Type your answer';
      input.style.cssText = 'width:100%;padding:10px 12px;border-radius:10px;border:1px solid var(--border);background:var(--surface-2);color:var(--text);outline:none;margin-bottom:10px';
      body.appendChild(input);
      const sendAnswer = el('button', 'btn primary', 'Send answer');
      sendAnswer.type = 'button';
      sendAnswer.addEventListener('click', function () {
        const value = input.value.trim();
        if (!value) { errorBox.show('Enter an answer first.'); return; }
        answer(value, false);
      });
      actions.appendChild(cancelBtn);
      actions.appendChild(sendAnswer);
    } else {
      actions.appendChild(cancelBtn);
    }
    cancelBtn.addEventListener('click', function () { answer('', true); });
    body.appendChild(errorBox.node);
    body.appendChild(actions);
    AH.openSheet('Agent question', body, {
      onClose: function () {
        if (pendingRequestId === ev.id) pendingRequestId = null;
        if (!resolved) {
          AH.req('/api/question', { body: { id: ev.id, answer: '', cancelled: true } }).catch(function () {});
        }
      }
    });
    pendingRequestId = ev.id;
  };
})();
