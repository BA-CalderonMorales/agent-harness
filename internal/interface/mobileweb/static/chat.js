(function () {
  'use strict';

  const AH = window.AH;
  const chat = AH.chat = {
    live: null,
    controller: null,
    notes: [],
    nearBottom: true
  };

  const ICON_DONE = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12l4 4L19 6"/></svg>';
  const ICON_FAIL = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"/></svg>';
  const ICON_TOOL = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M14 6l4 6-4 6M4 12h10"/></svg>';

  function el(tag, cls, text) {
    const node = document.createElement(tag);
    if (cls) node.className = cls;
    if (text != null) node.textContent = text;
    return node;
  }

  function bubble(role, text) {
    const msg = el('div', 'msg ' + role);
    if (role === 'assistant') {
      const md = el('div', 'md');
      AH.renderMarkdown(md, text || '');
      msg.appendChild(md);
    } else {
      msg.textContent = text || '';
    }
    return msg;
  }

  function note(text) {
    return el('div', 'note', text);
  }

  function makeToolCard(ev) {
    const details = el('details', 'tool-card');
    const summary = el('summary');
    const icon = el('span', 'tool-icon running');
    const spin = el('span', 'spinner');
    icon.appendChild(spin);
    const name = el('span', 'tool-name', ev.display || ev.name || 'Tool');
    const activity = el('span', 'tool-activity', ev.activity || AH.toolInputText(ev.input, ''));
    const state = el('span', 'tool-state', 'running');
    summary.appendChild(icon);
    summary.appendChild(name);
    summary.appendChild(activity);
    summary.appendChild(state);
    const body = el('div', 'tool-body');
    const inputText = AH.toolInputText(ev.input, ev.activity || '');
    body.textContent = inputText || '(no input)';
    details.appendChild(summary);
    details.appendChild(body);
    return { details: details, icon: icon, state: state, body: body, output: '' };
  }

  function updateToolDone(card, ev) {
    card.icon.classList.remove('running');
    card.icon.innerHTML = ev.success ? ICON_DONE : ICON_FAIL;
    card.state.textContent = ev.success ? 'done' : 'failed';
    card.state.className = 'tool-state ' + (ev.success ? 'ok' : 'fail');
    if (ev.output) {
      card.output = ev.output;
      card.body.textContent += '\n\n' + ev.output;
    }
  }

  function clearLive() {
    const liveTurn = document.getElementById('liveTurn');
    if (liveTurn) liveTurn.textContent = '';
    chat.live = null;
    chat.notes = [];
  }

  function ensureLive() {
    const root = document.getElementById('liveTurn');
    if (!chat.live) {
      chat.live = {
        root: root,
        statusEl: null,
        assistantEl: null,
        assistantMd: null,
        tools: {},
        text: '',
        raf: 0,
        notes: [],
        error: false
      };
      chat.live.statusEl = el('div', 'turn-status');
      chat.live.statusEl.appendChild(el('span', 'spinner'));
      chat.live.statusEl.appendChild(el('span', '', 'Starting…'));
    }
    return chat.live;
  }

  function setStatus(live, text, spinner) {
    if (!live.statusEl) return;
    live.statusEl.textContent = '';
    if (spinner !== false) live.statusEl.appendChild(el('span', 'spinner'));
    live.statusEl.appendChild(el('span', '', text));
    live.statusEl.classList.remove('hidden');
    live.root.appendChild(live.statusEl);
  }

  function hideStatus(live) {
    if (live && live.statusEl) live.statusEl.classList.add('hidden');
  }

  function newAssistantBubble(live) {
    const wrap = el('div', 'msg assistant');
    const md = el('div', 'md');
    wrap.appendChild(md);
    live.root.insertBefore(wrap, live.statusEl);
    live.assistantEl = wrap;
    live.assistantMd = md;
    live.text = '';
  }

  function insertBeforeStatus(live, node) {
    if (live.statusEl && live.statusEl.parentNode === live.root) {
      live.root.insertBefore(node, live.statusEl);
    } else {
      live.root.appendChild(node);
    }
  }

  function isNearBottom() {
    const s = document.getElementById('chatScroll');
    return s.scrollHeight - s.scrollTop - s.clientHeight < 150;
  }

  function scrollBottom(force) {
    if (!force && !chat.nearBottom) return;
    const s = document.getElementById('chatScroll');
    requestAnimationFrame(function () { s.scrollTop = s.scrollHeight; });
  }

  function showEmptyIfNeeded() {
    const empty = document.getElementById('chatEmpty');
    const hasHistory = AH.state && AH.state.transcript && AH.state.transcript.length > 0;
    const liveEmpty = !chat.live || !chat.live.root.childElementCount;
    empty.classList.toggle('hidden', hasHistory || !liveEmpty);
  }

  AH.renderTranscript = function () {
    const transcript = document.getElementById('transcript');
    const liveTurn = document.getElementById('liveTurn');
    transcript.textContent = '';
    liveTurn.textContent = '';
    chat.live = null;
    const items = (AH.state && AH.state.transcript) || [];
    items.forEach(function (item) {
      if (item.role === 'user' || item.role === 'assistant') {
        transcript.appendChild(bubble(item.role, item.text));
      } else if (item.role === 'system') {
        transcript.appendChild(note(item.text));
      } else if (item.role === 'tool') {
        const card = makeToolCard({ name: item.tool || 'tool', display: item.tool || 'Tool', activity: item.text, input: null });
        card.state.textContent = '';
        card.icon.classList.remove('running');
        card.icon.innerHTML = ICON_TOOL;
        transcript.appendChild(card.details);
      }
    });
    const empty = document.getElementById('chatEmpty');
    empty.classList.toggle('hidden', items.length > 0);
    scrollBottom(true);
  };

  function appendAssistantText(live, text) {
    if (!live.assistantEl) newAssistantBubble(live);
    live.text += text;
    if (live.raf) return;
    live.raf = requestAnimationFrame(function () {
      live.raf = 0;
      if (!live.assistantMd) return;
      AH.renderMarkdown(live.assistantMd, live.text);
      scrollBottom(false);
    });
  }

  function markUserBubble(text) {
    const live = ensureLive();
    const msg = bubble('user', text);
    live.root.appendChild(msg);
    live.root.appendChild(live.statusEl);
    setStatus(live, 'Thinking…', true);
    const empty = document.getElementById('chatEmpty');
    empty.classList.add('hidden');
    scrollBottom(true);
  }

  function finishLive(cancelled, errorText) {
    const live = chat.live;
    if (!live) return;
    if (live.raf) { cancelAnimationFrame(live.raf); live.raf = 0; }
    if (live.assistantMd) AH.renderMarkdown(live.assistantMd, live.text);
    if (errorText) {
      live.error = true;
      const err = el('div', 'error-card');
      err.appendChild(el('strong', '', 'Turn failed'));
      err.appendChild(document.createTextNode(errorText));
      insertBeforeStatus(live, err);
    }
    if (cancelled) {
      const stopped = el('div', 'note', 'Stopped');
      insertBeforeStatus(live, stopped);
    }
    hideStatus(live);
    chat.notes = live.notes;
  }

  function handleEvent(ev) {
    if (!ev || !ev.type) return;
    const live = ensureLive();
    switch (ev.type) {
      case 'start':
        setStatus(live, 'Thinking…', true);
        break;
      case 'status':
        setStatus(live, ev.text || 'Working…', true);
        break;
      case 'delta':
        if (ev.text) {
          if (live.statusEl) setStatus(live, 'Writing…', true);
          appendAssistantText(live, ev.text);
        }
        break;
      case 'thinking':
        if (!live.thinkingBody) {
          const details = el('details', 'thinking');
          const summary = el('summary', '', 'Reasoning');
          live.thinkingBody = el('div', 'thinking-body');
          details.appendChild(summary);
          details.appendChild(live.thinkingBody);
          insertBeforeStatus(live, details);
        }
        live.thinkingBody.textContent = ev.text || '';
        scrollBottom(false);
        break;
      case 'tool_start': {
        if (live.assistantEl) {
          live.assistantEl = null;
          live.assistantMd = null;
          live.text = '';
        }
        const card = makeToolCard(ev);
        live.tools[ev.id] = card;
        insertBeforeStatus(live, card.details);
        setStatus(live, 'Running ' + (ev.display || ev.name || 'tool') + '…', true);
        scrollBottom(false);
        break;
      }
      case 'tool_done': {
        const card = live.tools[ev.id];
        if (card) updateToolDone(card, ev);
        setStatus(live, 'Thinking…', true);
        scrollBottom(false);
        break;
      }
      case 'note':
        if (ev.text) {
          const n = note(ev.text);
          live.notes.push(ev.text);
          insertBeforeStatus(live, n);
          scrollBottom(false);
        }
        break;
      case 'error':
        if (ev.message) {
          live.error = true;
          const err = el('div', 'error-card');
          err.appendChild(el('strong', '', 'Error'));
          err.appendChild(document.createTextNode(ev.message));
          insertBeforeStatus(live, err);
          scrollBottom(false);
        }
        break;
      case 'command_result':
        if (ev.text) {
          const block = el('div', 'note', ev.text);
          live.notes.push(ev.text);
          insertBeforeStatus(live, block);
          scrollBottom(false);
        }
        break;
      case 'approval':
        AH.showApprovalSheet(ev);
        break;
      case 'question':
        AH.showQuestionSheet(ev);
        break;
      case 'end':
        onTurnEnd(ev);
        break;
      default:
        break;
    }
  }

  function onTurnEnd(ev) {
    AH.busy = false;
    AH.chat.controller = null;
    if (AH.dismissRequestSheet) AH.dismissRequestSheet();
    AH.updateComposer();
    if (ev && ev.state) {
      AH.state = ev.state;
      AH.applyStateMeta();
    }
    const live = chat.live;
    const commandOnly = live && !live.assistantEl && !Object.keys(live.tools).length && live.notes.length > 0;
    if (ev && ev.cancelled) {
      finishLive(true, '');
    } else if (ev && ev.error) {
      finishLive(false, ev.error);
    } else if (live && live.error) {
      finishLive(false, '');
    } else if (commandOnly) {
      const savedNotes = live.notes.slice();
      AH.renderTranscript();
      savedNotes.forEach(function (text) {
        document.getElementById('transcript').appendChild(note(text));
      });
      scrollBottom(true);
    } else if (live) {
      const savedNotes = live.notes.slice();
      AH.renderTranscript();
      savedNotes.forEach(function (text) {
        document.getElementById('transcript').appendChild(note(text));
      });
      scrollBottom(true);
    } else {
      AH.renderTranscript();
    }
    if (AH.tab === 'sessions') AH.renderSessions();
    if (AH.tab === 'settings') AH.renderSettings();
    if (!AH.state || !AH.state.ready) AH.applyStateMeta();
  }

  function showTurnError(message) {
    AH.busy = false;
    AH.chat.controller = null;
    if (AH.dismissRequestSheet) AH.dismissRequestSheet();
    AH.updateComposer();
    const live = ensureLive();
    hideStatus(live);
    const err = el('div', 'error-card');
    err.appendChild(el('strong', '', 'Could not send'));
    err.appendChild(document.createTextNode(message));
    live.root.appendChild(err);
    chat.live = null;
    const input = document.getElementById('input');
    if (input && !input.value.trim() && chat.lastText) {
      input.value = chat.lastText;
      input.dispatchEvent(new Event('input'));
    }
    AH.toast(message, 3200);
  }

  async function sendMessage(text) {
    text = String(text || '').trim();
    if (!text || AH.busy) return;
    if (AH.state && !AH.state.ready && text.charAt(0) !== '/') {
      AH.openConnectSheet();
      return;
    }
    const input = document.getElementById('input');
    input.value = '';
    input.style.height = 'auto';
    chat.lastText = text;
    clearLive();
    AH.busy = true;
    AH.updateComposer();
    markUserBubble(text);
    const controller = new AbortController();
    chat.controller = controller;
    try {
      await AH.streamChat(text, handleEvent, controller.signal);
      if (AH.busy) {
        // Stream closed without an explicit end event. Refresh state so the
        // transcript reflects what the server kept.
        let state = AH.state;
        try { state = await AH.req('/api/state'); } catch (_) {}
        onTurnEnd({ state: state, cancelled: false });
      }
    } catch (err) {
      if (err && err.name === 'AbortError') return;
      showTurnError((err && err.message) || 'Network error');
    }
  }

  async function stopTurn() {
    if (!AH.busy) return;
    const btn = document.getElementById('sendBtn');
    btn.disabled = true;
    btn.textContent = 'Stopping';
    try {
      await AH.req('/api/cancel', { body: {} });
    } catch (err) {
      AH.toast(err.message || 'Could not cancel', 3000);
      btn.disabled = false;
      AH.updateComposer();
    }
  }

  AH.updateComposer = function () {
    const btn = document.getElementById('sendBtn');
    if (!btn) return;
    btn.disabled = false;
    if (AH.busy) {
      btn.textContent = 'Stop';
      btn.classList.add('stop');
      btn.setAttribute('aria-label', 'Stop');
    } else {
      btn.textContent = 'Send';
      btn.classList.remove('stop');
      btn.setAttribute('aria-label', 'Send');
    }
  };

  AH.initChat = function () {
    const input = document.getElementById('input');
    const send = document.getElementById('sendBtn');
    const scroll = document.getElementById('chatScroll');
    scroll.addEventListener('scroll', function () { chat.nearBottom = isNearBottom(); });
    input.addEventListener('input', function () {
      input.style.height = 'auto';
      input.style.height = Math.min(input.scrollHeight, 128) + 'px';
    });
    input.addEventListener('keydown', function (e) {
      if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
        e.preventDefault();
        if (AH.busy) return;
        sendMessage(input.value);
      }
    });
    send.addEventListener('click', function () {
      if (AH.busy) { stopTurn(); return; }
      sendMessage(input.value);
    });
    document.querySelectorAll('#chatPrompts .chip').forEach(function (chip) {
      chip.addEventListener('click', function () {
        const prompt = chip.getAttribute('data-prompt') || '';
        input.value = prompt;
        input.dispatchEvent(new Event('input'));
        if (AH.state && AH.state.ready) {
          sendMessage(prompt);
        } else {
          input.focus();
        }
      });
    });
  };

  AH.sendMessage = sendMessage;
})();
