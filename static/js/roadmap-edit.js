// Roadmap editor. The page works as a plain form; this adds drag and arrow-key reorder, open/close rows,
// a markdown toolbar, paste cleanup, character counters, delete dialogs and the unsaved-changes warning.
// Rows post as parallel id/title/body fields, so their order in the page is the order saved.
(() => {
  const form = document.getElementById('rme-form');
  if (!form) return;
  form.classList.add('js');
  const rows = form.querySelector('[data-rows]');
  const live = form.querySelector('[data-live]');
  const tpl = document.getElementById('rme-row-tpl');
  const addBtn = form.querySelector('[data-add]');
  const MAX_STEPS = 30, MAX_BODY = 2000, WARN = 150;
  let dirty = false, submitting = false, uid = 0;

  const all = () => [...rows.children];
  const titleOf = (li) => li.querySelector('.rme-title').value.trim() || 'Untitled step';
  const touch = () => {
    dirty = true;
    const s = form.querySelector('[data-status]');
    if (!s.querySelector('.form-error')) s.textContent = 'You have unsaved changes';
  };

  // Labels say "Step N", so they follow the order. IDs stay unique, not ordered.
  function renumber() {
    const list = all();
    list.forEach((li, i) => {
      const n = i + 1, name = titleOf(li);
      li.querySelector('[data-title-label]').textContent = `Step ${n} title`;
      li.querySelector('[data-body-label]').textContent = `Step ${n}: what to learn and read`;
      li.querySelector('[data-handle]').setAttribute('aria-label', `Reorder step ${n}, ${name}. Drag, or use the arrow keys`);
      li.querySelector('[data-del]').setAttribute('aria-label', `Delete step ${n}, ${name}`);
      li.querySelector('[role=toolbar]').setAttribute('aria-label', `Formatting for step ${n}`);
      const open = li.classList.contains('is-open');
      li.querySelector('[data-toggle]').setAttribute('aria-label', `${open ? 'Close' : 'Open'} step ${n}: what to learn and what to read`);
    });
    form.querySelector('[data-count-line]').textContent = `${list.length} of ${MAX_STEPS} steps`;
    if (addBtn) addBtn.hidden = list.length >= MAX_STEPS;
  }

  function setOpen(li, open) {
    li.classList.toggle('is-open', open);
    li.querySelector('[data-toggle]').setAttribute('aria-expanded', open);
    summarize(li);
  }

  // A closed row says "Empty" when it has no text, like the design.
  function summarize(li) {
    li.querySelector('[data-sum]').textContent =
      !li.classList.contains('is-open') && !li.querySelector('.rme-text').value.trim() ? 'Empty' : '';
  }

  function setup(li) {
    li.querySelector('[data-handle]').hidden = false;
    li.querySelector('[data-toggle]').hidden = false;
    li.querySelector('[role=toolbar]').hidden = false;
    setOpen(li, li.hasAttribute('data-open'));
    count(li.querySelector('.rme-text'), false);
  }

  // --- order ---

  function announce(li) {
    live.textContent = `${titleOf(li)}, moved to position ${all().indexOf(li) + 1} of ${all().length}`;
  }

  rows.addEventListener('keydown', (e) => {
    const h = e.target.closest('[data-handle]');
    if (!h || (e.key !== 'ArrowUp' && e.key !== 'ArrowDown')) return;
    e.preventDefault();
    const li = h.closest('li');
    const to = e.key === 'ArrowUp' ? li.previousElementSibling : li.nextElementSibling;
    if (!to) return;
    e.key === 'ArrowUp' ? to.before(li) : to.after(li);
    h.focus();
    renumber(); touch(); announce(li);
  });

  // Pointer events, not HTML drag and drop, so it works the same with a finger.
  rows.addEventListener('pointerdown', (e) => {
    const h = e.target.closest('[data-handle]');
    if (!h || e.button > 0) return;
    e.preventDefault();
    const li = h.closest('li');
    h.setPointerCapture(e.pointerId);
    li.classList.add('is-dragging');
    let moved = false;
    const move = (ev) => {
      const over = document.elementFromPoint(ev.clientX, ev.clientY)?.closest('.rme-row');
      if (!over || over === li || over.parentNode !== rows) return;
      const r = over.getBoundingClientRect();
      ev.clientY < r.top + r.height / 2 ? over.before(li) : over.after(li);
      moved = true;
    };
    const up = () => {
      h.removeEventListener('pointermove', move);
      li.classList.remove('is-dragging');
      if (moved) { renumber(); touch(); announce(li); }
      h.focus();
    };
    h.addEventListener('pointermove', move);
    h.addEventListener('pointerup', up, { once: true });
    h.addEventListener('pointercancel', up, { once: true });
  });

  // --- rows ---

  rows.addEventListener('click', (e) => {
    const t = e.target.closest('[data-toggle]');
    if (t) {
      const li = t.closest('li');
      setOpen(li, !li.classList.contains('is-open'));
      renumber();
      if (li.classList.contains('is-open')) li.querySelector('.rme-text').focus();
      return;
    }
    const d = e.target.closest('[data-del]');
    if (d) {
      e.preventDefault();
      const li = d.closest('li');
      const empty = !li.querySelector('.rme-title').value.trim() && !li.querySelector('.rme-text').value.trim();
      if (empty) removeRow(li);
      else ask(stepDlg, d, () => removeRow(li), (dlg) => { dlg.querySelector('[data-step-name]').textContent = `“${titleOf(li)}”`; });
      return;
    }
    const m = e.target.closest('[data-md]');
    if (m) format(m.closest('li').querySelector('.rme-text'), m.dataset.md);
  });

  function removeRow(li) {
    const next = li.nextElementSibling || li.previousElementSibling;
    li.remove();
    if (!all().length) addRow();
    renumber(); touch();
    (next && next.isConnected ? next : all()[0]).querySelector('.rme-title').focus();
  }

  function addRow() {
    const li = tpl.content.firstElementChild.cloneNode(true);
    const n = `new${++uid}`;
    for (const el of li.querySelectorAll('[id]')) el.id = el.id.replace(/-\d+$/, `-${n}`);
    for (const el of li.querySelectorAll('[for]')) el.htmlFor = el.htmlFor.replace(/-\d+$/, `-${n}`);
    for (const el of li.querySelectorAll('[aria-controls],[aria-describedby]')) {
      for (const a of ['aria-controls', 'aria-describedby']) if (el.hasAttribute(a)) el.setAttribute(a, el.getAttribute(a).replace(/-\d+$/, `-${n}`));
    }
    rows.append(li);
    setup(li);
    return li;
  }

  if (addBtn) addBtn.addEventListener('click', (e) => {
    e.preventDefault();
    if (all().length >= MAX_STEPS) return;
    const li = addRow();
    renumber(); touch();
    li.querySelector('.rme-title').focus();
  });

  // --- text box ---

  function format(ta, kind) {
    const { selectionStart: a, selectionEnd: b, value: v } = ta;
    const sel = v.slice(a, b);
    let text, from, to;
    if (kind === 'bold' || kind === 'italic') {
      const m = kind === 'bold' ? '**' : '_';
      text = m + (sel || (kind === 'bold' ? 'bold' : 'italic')) + m;
      from = a + m.length; to = from + (sel || (kind === 'bold' ? 'bold' : 'italic')).length;
    } else if (kind === 'link') {
      const url = /^https?:\/\/\S+$/.test(sel) ? sel : 'https://';
      const label = sel && url !== sel ? sel : sel || 'link text';
      text = `[${label}](${url})`;
      [from, to] = url === 'https://' && sel ? [a + label.length + 3, a + label.length + 3 + url.length] : [a + 1, a + 1 + label.length];
    } else {
      const start = v.lastIndexOf('\n', a - 1) + 1;
      const lines = v.slice(start, b).split('\n');
      const on = lines.every((l) => /^\s*- /.test(l));
      text = lines.map((l) => (on ? l.replace(/^(\s*)- /, '$1') : `- ${l}`)).join('\n');
      ta.setSelectionRange(start, b);
      insert(ta, text);
      return;
    }
    ta.setSelectionRange(a, b);
    insert(ta, text);
    ta.setSelectionRange(from, to);
  }

  // insertText keeps the browser's undo; setRangeText is the fallback.
  function insert(ta, text) {
    ta.focus();
    if (!document.execCommand('insertText', false, text)) {
      ta.setRangeText(text, ta.selectionStart, ta.selectionEnd, 'end');
      ta.dispatchEvent(new Event('input', { bubbles: true }));
    }
  }

  rows.addEventListener('keydown', (e) => {
    if (!e.target.matches('.rme-text') || !(e.metaKey || e.ctrlKey) || e.altKey) return;
    const k = e.key.toLowerCase();
    if (k === 'b' || k === 'i') {
      e.preventDefault();
      format(e.target, k === 'b' ? 'bold' : 'italic');
    }
  });

  rows.addEventListener('paste', (e) => {
    if (!e.target.matches('.rme-text')) return;
    const html = e.clipboardData?.getData('text/html');
    if (!html) return; // plain text stays as it is
    const md = htmlToMarkdown(html);
    if (!md) return;
    e.preventDefault();
    insert(e.target, md);
  });

  // htmlToMarkdown keeps what a step can show: bold, italic, links, lists with one sub-level. Headings
  // become bold lines; code, tables and quotes become plain text; images go.
  function htmlToMarkdown(html) {
    const body = new DOMParser().parseFromString(html, 'text/html').body;
    const lines = [];
    let line = '', flushes = 0, depth = 0, plain = 0, bold = 0;
    const flush = () => { if (line.trim()) lines.push(line.replace(/\s+$/, '')); line = ''; flushes++; };
    const gap = () => { flush(); if (lines.length && lines[lines.length - 1] !== '') lines.push(''); };
    const isBold = (n) => (/^(B|STRONG)$/.test(n.tagName) && !/font-weight:\s*(normal|400)/.test(n.getAttribute('style') || '')) ||
      /^(bold|[6-9]00)$/.test(n.style?.fontWeight || '');
    const isItalic = (n) => /^(I|EM)$/.test(n.tagName) || n.style?.fontStyle === 'italic';
    // wrap puts marks around what the children add, unless they broke the line.
    const wrap = (n, open, close, b = 0) => {
      if (plain) return kids(n);
      const before = line, f = flushes;
      bold += b;
      kids(n);
      bold -= b;
      if (f !== flushes) return;
      const added = line.slice(before.length);
      const m = added.match(/^(\s*)([\s\S]*?)(\s*)$/);
      if (m[2]) line = before + m[1] + open + m[2] + close(m[2]) + m[3];
    };
    const kids = (n) => n.childNodes.forEach(walk);
    function walk(n) {
      if (n.nodeType === 3) {
        line += plain > 1 ? n.data : n.data.replace(/\s+/g, ' ').replace(/^ /, line && !/\s$/.test(line) ? ' ' : '');
        return;
      }
      if (n.nodeType !== 1) return;
      const tag = n.tagName;
      if (/^(IMG|SCRIPT|STYLE|META|LINK|TITLE|svg|SVG|PICTURE|VIDEO|FIGCAPTION)$/.test(tag)) return;
      if (tag === 'BR') return flush();
      if (/^H[1-6]$/.test(tag)) { gap(); wrap(n, '**', () => '**', 1); return gap(); }
      if (tag === 'PRE') { gap(); plain += 2; kids(n); plain -= 2; flushLines(); return gap(); }
      if (tag === 'TABLE') { gap(); plain++; n.querySelectorAll('tr').forEach((tr) => { line = [...tr.cells].map((c) => c.textContent.trim()).join(' '); flush(); }); plain--; return gap(); }
      if (tag === 'UL' || tag === 'OL') {
        if (!depth) gap(); else flush();
        depth++;
        let i = 0;
        for (const li of n.children) {
          if (li.tagName !== 'LI') { walk(li); continue; }
          flush();
          line = '  '.repeat(Math.min(depth, 2) - 1) + (tag === 'OL' ? `${++i}. ` : '- ');
          kids(li);
          flush();
        }
        depth--;
        return depth ? undefined : gap();
      }
      if (tag === 'A' && /^https?:/i.test(n.getAttribute('href') || '')) return wrap(n, '[', () => `](${n.getAttribute('href')})`);
      if (isBold(n) && !bold && !n.querySelector('p,div,li,h1,h2,h3,h4,h5,h6')) return wrap(n, '**', () => '**', 1);
      if (isItalic(n) && !n.querySelector('p,div,li')) return wrap(n, '_', () => '_');
      if (tag === 'BLOCKQUOTE') { gap(); kids(n); return gap(); }
      if (tag === 'P') { if (depth) return kids(n); gap(); kids(n); return gap(); }
      if (/^(DIV|SECTION|ARTICLE|TR|DT|DD|FIGURE)$/.test(tag)) { if (!depth) flush(); kids(n); if (!depth) flush(); return; }
      kids(n);
    }
    // In <pre>, keep the lines as they were.
    function flushLines() {
      const parts = line.split('\n');
      line = '';
      for (const p of parts) { line = p; flush(); }
    }
    walk(body);
    flush();
    return lines.join('\n').replace(/\n{3,}/g, '\n\n').trim();
  }

  // --- counters ---

  // Like the server's markdown.VisibleLen: link addresses and markdown marks don't count, and runs of
  // whitespace count as one. The server decides; this only warns early.
  function visibleLen(md) {
    const s = md
      .replace(/!?\[([^\]]*)\]\([^)]*\)/g, '$1')
      .replace(/^\s*(?:[-*+]|\d+[.)])\s+/gm, '')
      .replace(/^#{1,6}\s+/gm, '')
      .replace(/\*\*|__|(^|\s)[*_]|[*_](?=\s|$)/g, '$1')
      .trim()
      .split(/\s+/)
      .join(' ');
    return [...s].length;
  }

  const HELP = 'Bold, italic, links and lists. Up to 2,000 characters; link addresses don’t count.';

  // count shows "N left" near the limit. Before any typing it keeps what the server wrote there.
  function count(ta, typed) {
    const hint = ta.closest('li').querySelector('[data-count]');
    const left = MAX_BODY - visibleLen(ta.value);
    const over = left < 0;
    if (!typed && !over && left > WARN) return;
    hint.classList.toggle('form-error', over);
    hint.classList.toggle('is-low', !over && left <= WARN);
    ta.closest('.rme-box').classList.toggle('is-invalid', over);
    ta.toggleAttribute('aria-invalid', over);
    hint.textContent = over ? `${-left} over the limit. Shorten it to save.` : left <= WARN ? `${left} left` : HELP;
  }

  form.addEventListener('input', (e) => {
    if (e.target.matches('.rme-text')) { count(e.target, true); summarize(e.target.closest('li')); }
    if (e.target.matches('.rme-title')) e.target.removeAttribute('aria-invalid');
    touch();
  });
  form.addEventListener('change', (e) => { if (e.target.matches('.rme-title')) renumber(); });

  // --- save and leave ---

  form.addEventListener('submit', (e) => {
    const over = all().find((li) => li.querySelector('.rme-box.is-invalid'));
    if (over) {
      e.preventDefault();
      setOpen(over, true);
      over.querySelector('.rme-text').focus();
      return;
    }
    submitting = true;
  });

  window.addEventListener('beforeunload', (e) => {
    if (dirty && !submitting) e.preventDefault();
  });

  // --- dialogs ---

  const stepDlg = document.getElementById('rme-step-dlg');
  const delDlg = document.getElementById('rme-delete-dlg');

  // ask opens a dialog; focus returns to the button that opened it. Esc closes it (the browser does that).
  function ask(dlg, from, onConfirm, fill) {
    if (fill) fill(dlg);
    const confirm = dlg.querySelector('[data-confirm]');
    const done = (ok) => () => { dlg.close(); if (ok) onConfirm(); };
    const yes = done(true), no = done(false);
    if (confirm) confirm.onclick = yes;
    dlg.querySelector('[data-cancel]').onclick = (e) => { e.preventDefault(); no(); };
    dlg.onclose = () => { if (from.isConnected) from.focus(); };
    dlg.onclick = (e) => { // a click on the backdrop, outside the box
      const r = dlg.getBoundingClientRect();
      if (e.target === dlg && (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom)) no();
    };
    dlg.showModal();
    dlg.querySelector('[data-cancel]').focus();
  }

  const delLink = document.querySelector('[data-delete-roadmap]');
  if (delLink && delDlg) delLink.addEventListener('click', (e) => {
    e.preventDefault();
    ask(delDlg, delLink, () => {});
    delDlg.querySelector('form').addEventListener('submit', () => { submitting = true; }, { once: true });
  });

  all().forEach(setup);
  renumber();
})();
