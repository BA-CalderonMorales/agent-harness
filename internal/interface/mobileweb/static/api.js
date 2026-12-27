(function () {
  'use strict';

  const AH = window.AH = window.AH || {};
  AH.token = '';
  AH.state = null;
  AH.tab = 'chat';
  AH.busy = false;

  AH.esc = function (value) {
    return String(value == null ? '' : value).replace(/[&<>"']/g, function (ch) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[ch];
    });
  };

  AH.req = async function (path, opts) {
    opts = opts || {};
    const headers = Object.assign({ Accept: 'application/json' }, opts.headers || {});
    if (AH.token) headers['X-AH-Token'] = AH.token;
    let body;
    if (opts.body !== undefined) {
      headers['Content-Type'] = 'application/json';
      body = JSON.stringify(opts.body);
    }
    const res = await fetch(path, {
      method: opts.method || (opts.body !== undefined ? 'POST' : 'GET'),
      headers: headers,
      body: body,
      signal: opts.signal
    });
    let data = null;
    const ct = res.headers.get('content-type') || '';
    if (ct.indexOf('application/json') >= 0) {
      data = await res.json().catch(function () { return null; });
    }
    if (!res.ok) {
      const err = new Error((data && (data.error || data.message)) || 'Request failed (' + res.status + ')');
      err.status = res.status;
      err.data = data;
      throw err;
    }
    return data;
  };

  // streamChat opens a POST SSE response and calls onEvent for each JSON event.
  AH.streamChat = async function (message, onEvent, signal) {
    const headers = { Accept: 'text/event-stream', 'Content-Type': 'application/json' };
    if (AH.token) headers['X-AH-Token'] = AH.token;
    const res = await fetch('/api/chat', {
      method: 'POST',
      headers: headers,
      body: JSON.stringify({ message: message }),
      signal: signal
    });
    if (!res.ok) {
      let data = null;
      try { data = await res.json(); } catch (_) {}
      throw new Error((data && data.error) || 'Request failed (' + res.status + ')');
    }
    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let buffer = '';
    for (;;) {
      const chunk = await reader.read();
      if (chunk.done) break;
      buffer += decoder.decode(chunk.value, { stream: true });
      let idx;
      while ((idx = buffer.indexOf('\n\n')) >= 0) {
        const block = buffer.slice(0, idx).replace(/\r/g, '');
        buffer = buffer.slice(idx + 2);
        const lines = block.split('\n');
        for (let i = 0; i < lines.length; i++) {
          if (lines[i].indexOf('data:') === 0) {
            const raw = lines[i].slice(5).trim();
            if (!raw) continue;
            try { onEvent(JSON.parse(raw)); } catch (err) { console.error('bad SSE event', err, raw); }
          }
        }
      }
    }
  };

  function appendInline(parent, text) {
    const re = /(`[^`]+`|\*\*[^*]+\*\*)/g;
    let last = 0;
    let match;
    while ((match = re.exec(text))) {
      if (match.index > last) parent.appendChild(document.createTextNode(text.slice(last, match.index)));
      const tok = match[0];
      if (tok.charAt(0) === '`') {
        const code = document.createElement('code');
        code.textContent = tok.slice(1, -1);
        parent.appendChild(code);
      } else {
        const strong = document.createElement('strong');
        strong.textContent = tok.slice(2, -2);
        parent.appendChild(strong);
      }
      last = re.lastIndex;
    }
    if (last < text.length) parent.appendChild(document.createTextNode(text.slice(last)));
  }

  function renderProse(el, text) {
    const lines = text.replace(/^\n+|\n+$/g, '').split('\n');
    if (lines.length === 1 && !lines[0].trim()) return;
    let p = null;
    let ul = null;
    const flush = function () { p = null; ul = null; };
    for (let i = 0; i < lines.length; i++) {
      const raw = lines[i];
      const t = raw.trim();
      if (!t) { flush(); continue; }
      if (t.indexOf('### ') === 0) {
        flush();
        const h = document.createElement('h3');
        appendInline(h, t.slice(4));
        el.appendChild(h);
        continue;
      }
      if (t.indexOf('## ') === 0 || t.indexOf('# ') === 0) {
        flush();
        const h = document.createElement('h3');
        appendInline(h, t.replace(/^#+\s*/, ''));
        el.appendChild(h);
        continue;
      }
      if (/^[-*]\s/.test(t)) {
        if (!ul) { ul = document.createElement('ul'); p = null; el.appendChild(ul); }
        const li = document.createElement('li');
        appendInline(li, t.slice(2));
        ul.appendChild(li);
        continue;
      }
      if (/^\d+\.\s/.test(t)) {
        if (!ul) { ul = document.createElement('ul'); p = null; el.appendChild(ul); }
        const li = document.createElement('li');
        appendInline(li, t.replace(/^\d+\.\s/, ''));
        ul.appendChild(li);
        continue;
      }
      if (!p) { p = document.createElement('p'); el.appendChild(p); }
      else { p.appendChild(document.createElement('br')); }
      appendInline(p, t);
    }
  }

  // renderMarkdown renders model text with DOM APIs only: no raw HTML is
  // ever interpreted, so model or tool output cannot inject markup.
  AH.renderMarkdown = function (el, text) {
    el.textContent = '';
    const parts = String(text || '').split(/```/);
    for (let i = 0; i < parts.length; i++) {
      if (i % 2 === 1) {
        let code = parts[i];
        const nl = code.indexOf('\n');
        if (nl >= 0) code = code.slice(nl + 1);
        code = code.replace(/\n$/, '');
        const pre = document.createElement('pre');
        const c = document.createElement('code');
        c.textContent = code;
        pre.appendChild(c);
        el.appendChild(pre);
      } else {
        renderProse(el, parts[i]);
      }
    }
  };

  AH.relTime = function (iso) {
    if (!iso) return '';
    const then = new Date(iso).getTime();
    if (isNaN(then)) return '';
    const sec = Math.max(0, Math.floor((Date.now() - then) / 1000));
    if (sec < 45) return 'just now';
    if (sec < 3600) return Math.floor(sec / 60) + 'm ago';
    if (sec < 86400) return Math.floor(sec / 3600) + 'h ago';
    if (sec < 86400 * 7) return Math.floor(sec / 86400) + 'd ago';
    return new Date(then).toLocaleDateString([], { month: 'short', day: 'numeric' });
  };

  AH.clock = function (iso) {
    const d = new Date(iso);
    if (isNaN(d.getTime())) return '';
    return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
  };

  let toastTimer = null;
  AH.toast = function (message, ms) {
    const el = document.getElementById('toast');
    if (!el) return;
    el.textContent = message;
    el.classList.remove('hidden');
    if (toastTimer) clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { el.classList.add('hidden'); }, ms || 2400);
  };

  AH.toolInputText = function (input, activity) {
    if (!input) return activity || '';
    if (typeof input.command === 'string' && input.command) return '$ ' + input.command;
    try { return JSON.stringify(input, null, 2); } catch (_) { return String(input); }
  };
})();
