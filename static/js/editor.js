// "Post a kuki" editor. The page works without this file (plain text boxes and buttons that post the form);
// this replaces those fields with formatted text, attachments, and autosave.
(() => {
  const form = document.querySelector("[data-compose]");
  const dataEl = document.getElementById("compose-data");
  if (!form || !dataEl) return;
  const D = JSON.parse(dataEl.textContent);
  const csrf = JSON.parse(document.body.getAttribute("hx-headers") || "{}")["X-CSRF-Token"];
  const MAX_CHUNKS = 10, MAX_LEN = 1000, SHOW_LEFT = 150, MAX_PICS = 4, MAX_ALT = 300;
  const editingPost = !!D.post_id;
  const $ = (sel, root = form) => root.querySelector(sel);
  const $$ = (sel, root = form) => [...root.querySelectorAll(sel)];
  const h = (tag, attrs = {}, ...kids) => {
    const el = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs)) {
      if (v === false || v == null) continue;
      if (k === "class") el.className = v;
      else if (k === "text") el.textContent = v;
      else if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
      else el.setAttribute(k, v === true ? "" : v);
    }
    el.append(...kids.filter((k) => k != null));
    return el;
  };
  const svg = (paths, size = 16, extra = "") =>
    `<svg aria-hidden="true" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="${extra || 2}" stroke-linecap="round" stroke-linejoin="round">${paths}</svg>`;
  const icon = (html) => { const s = document.createElement("span"); s.className = "cmp-ico"; s.innerHTML = html; return s.firstChild; };
  const I = {
    x: svg('<path d="M6 6l12 12M18 6 6 18"/>'),
    trash: svg('<path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3"/>'), plus: svg('<path d="M12 5v14M5 12h14"/>', 18, 2.2),
    link: svg('<path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/>', 18, 1.8),
    list: svg('<path d="M9 6h11M9 12h11M9 18h11M4.5 6v.01M4.5 12v.01M4.5 18v.01"/>', 18, 1.8), code: svg('<path d="m8 7-5 5 5 5M16 7l5 5-5 5"/>', 18, 1.8),
    codeblock: svg('<rect x="3" y="4" width="18" height="16" rx="2"/><path d="m9 10-2 2 2 2M15 10l2 2-2 2"/>', 18, 1.8),
    picture: svg('<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="9" cy="10" r="1.5"/><path d="m21 16-5-5-9 9"/>', 18, 1.8),
    quote: svg('<path d="M6 7h4v4c0 3-1.5 5-4 6M14 7h4v4c0 3-1.5 5-4 6"/>', 18, 1.8), formula: svg('<path d="M17 7V5H7l6 7-6 7h10v-2"/>', 18, 1.8),
    diagram: svg('<rect x="3" y="4" width="7" height="5" rx="1.3"/><rect x="14" y="15" width="7" height="5" rx="1.3"/><path d="M6.5 9v3.5a2 2 0 0 0 2 2h5.5"/><path d="m12 12.5 2 2-2 2"/>', 18, 1.8),
    check: svg('<path d="m5 12 5 5 9-10"/>', 18, 2.4), chev: svg('<path d="m6 9 6 6 6-6"/>', 12, 2.2),
  };

  // The + menu follows the track's topic. This is the only place that knows the mapping.
  const ATTACH_ORDER = [
    [/math|measure|algebra|calculus|geometr|topolog|statistic|probabilit|physic|analysis|number theory/i, ["formula", "picture", "quote", "code", "diagram"]],
    [/program|software|cod(e|ing)|web|database|system|gpu|inference|rust|golang|\bgo\b|python|javascript|typescript|machine learning|\bml\b|\bai\b|llm|devops|engineer|algorithm|comput|backend|frontend|security/i, ["code", "picture", "quote", "formula", "diagram"]],
    [/histor|language|linguist|literat|paleograph|philosoph|archiv|turkish|arabic|persian|latin|greek|japanese|chinese|french|german|spanish|reading|writing|poetry|religio/i, ["quote", "picture", "formula", "code", "diagram"]],
  ];
  const DEFAULT_ORDER = ["picture", "quote", "code", "formula", "diagram"];
  const LABELS = { code: "Code", quote: "Quote", picture: "Picture", formula: "Formula", diagram: "Diagram" };
  const attachOrder = () => {
    const t = (D.tracks || []).find((t) => t.id === trackID());
    const topics = (t && t.topics) || "";
    const hit = ATTACH_ORDER.find(([re]) => re.test(topics));
    return hit ? hit[1] : DEFAULT_ORDER;
  };

  // ---------- Markdown out (what the server stores) and in (pasted text) ----------
  const escText = (s) => s.replace(/[\\`*_[\]<>~$|&]/g, "\\$&");
  const escLineStart = (s) => s.replace(/^(\s*)([#>+-]|\d+[.)])/gm, (m, sp, mark) => sp + "\\" + mark);
  const wrapMark = (inner, mark) => {
    const m = inner.match(/^(\s*)([\s\S]*?)(\s*)$/);
    return m[2] ? m[1] + mark + m[2] + mark + m[3] : inner;
  };
  const inlineMD = (node) => {
    let out = "";
    node.childNodes.forEach((n) => {
      if (n.nodeType === 3) { out += escText(n.data.replace(/​/g, "")); return; }
      if (n.nodeType !== 1 || n.classList.contains("cmp-att")) return;
      const tag = n.nodeName;
      if (tag === "BR") out += "\\\n";
      else if (tag === "STRONG" || tag === "B") out += wrapMark(inlineMD(n), "**");
      else if (tag === "EM" || tag === "I") out += wrapMark(inlineMD(n), "_");
      else if (tag === "CODE") {
        const t = n.textContent;
        if (!t) return;
        const run = Math.max(0, ...(t.match(/`+/g) || []).map((r) => r.length)) + 1;
        const f = "`".repeat(run), pad = /^`|`$/.test(t) ? " " : "";
        out += f + pad + t + pad + f;
      } else if (tag === "VAR") { // an inline formula
        const tex = n.textContent.replace(/\$/g, "").replace(/\s+/g, " ").trim(); // a $ would end the formula early
        if (tex) out += "$" + tex + "$";
      } else if (tag === "A") {
        const href = n.getAttribute("href") || "", text = inlineMD(n);
        out += /^https?:\/\//i.test(href) && text.trim() ? `[${text}](<${href.replace(/[<>]/g, encodeURIComponent)}>)` : text;
      } else out += inlineMD(n);
    });
    return out;
  };
  // A break at the end of a block is the browser's caret placeholder; as Markdown it would show as a stray "\".
  const noTrailBR = (s) => s.replace(/(\\\n\s*)+$/, "").trim();
  const toMD = (root) => {
    const blocks = [];
    let line = null; // loose inline nodes collect into one paragraph
    const flush = () => { if (line) { const t = noTrailBR(escLineStart(inlineMD(line))); if (t) blocks.push(t); line = null; } };
    const list = (ul) => {
      const items = [];
      $$(":scope > li", ul).forEach((li) => {
        const inner = li.cloneNode(true);
        inner.querySelectorAll("ul,ol").forEach((x) => x.remove());
        const t = noTrailBR(inlineMD(inner));
        if (t) items.push("- " + t.replace(/\n/g, "\n  "));
        $$(":scope > ul, :scope > ol", li).forEach((sub) => { const s = list(sub); if (s) items.push(s.replace(/^/gm, "  ")); });
      });
      return items.join("\n");
    };
    root.childNodes.forEach((n) => {
      if (n.nodeType === 1 && /^(UL|OL)$/.test(n.nodeName)) { flush(); const t = list(n); if (t) blocks.push(t); return; }
      if (n.nodeType === 1 && /^(P|DIV|H[1-6]|BLOCKQUOTE|PRE)$/.test(n.nodeName)) {
        flush();
        if (n.querySelector("ul,ol")) { blocks.push(toMD(n)); return; }
        const t = noTrailBR(escLineStart(inlineMD(n)));
        if (t) blocks.push(t);
        return;
      }
      line = line || document.createElement("p");
      line.append(n.cloneNode(true));
    });
    flush();
    return blocks.join("\n\n");
  };

  const escHTML = (s) => s.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
  const safeURL = (u) => {
    u = (u || "").trim();
    if (!u) return "";
    if (!/^[a-z][a-z0-9+.-]*:/i.test(u)) u = "https://" + u.replace(/^\/+/, "");
    try { const x = new URL(u); return /^https?:$/.test(x.protocol) ? x.href : ""; } catch { return ""; }
  };
  // inlineHTML turns common Markdown marks into escaped HTML; everything else stays text.
  const inlineHTML = (s) => {
    const re = /`([^`]+)`|\*\*(.+?)\*\*|__(.+?)__|(?<![\w*])\*(?!\s)(.+?)\*(?![\w*])|(?<![\w_])_(?!\s)(.+?)_(?![\w_])|\[([^\]]+)\]\(<?([^)\s>]+)>?\)|(https?:\/\/[^\s<]+[^\s<.,;:!?)])|(?<!\\)\$([^\s$](?:[^$\n]*[^\s$\\])?)\$/g;
    let out = "", at = 0, m;
    while ((m = re.exec(s))) {
      out += escHTML(s.slice(at, m.index).replace(/\\([\\`*_[\]<>~$|&#+.!-])/g, "$1"));
      at = re.lastIndex;
      if (m[1] != null) out += `<code>${escHTML(m[1])}</code>`;
      else if (m[2] != null || m[3] != null) out += `<strong>${inlineHTML(m[2] ?? m[3])}</strong>`;
      else if (m[4] != null || m[5] != null) out += `<em>${inlineHTML(m[4] ?? m[5])}</em>`;
      else if (m[6] != null) { const u = safeURL(m[7]); out += u ? `<a href="${escHTML(u)}">${inlineHTML(m[6])}</a>` : escHTML(m[0]); }
      else if (m[8] != null) { const u = safeURL(m[8]); out += u ? `<a href="${escHTML(u)}">${escHTML(m[8])}</a>` : escHTML(m[8]); }
      else out += `<var>${escHTML(m[9])}</var>`;
    }
    return out + escHTML(s.slice(at).replace(/\\([\\`*_[\]<>~$|&#+.!-])/g, "$1"));
  };
  const blocksHTML = (text) => text.split(/\n\s*\n/).map((p) => p.replace(/^\n+|\n+$/g, "")).filter((p) => p.trim()).map((p) => {
    const lines = p.split("\n");
    if (lines.every((l) => /^\s*([-*+]|\d+[.)])\s+/.test(l) || /^\s{2,}\S/.test(l))) {
      return "<ul>" + lines.filter((l) => /^\s*([-*+]|\d+[.)])\s+/.test(l)).map((l) => `<li>${inlineHTML(l.replace(/^\s*([-*+]|\d+[.)])\s+/, ""))}</li>`).join("") + "</ul>";
    }
    return "<p>" + lines.map((l) => inlineHTML(l.replace(/^#{1,6}\s+|^>\s?/, ""))).join("<br>") + "</p>";
  }).join("");
  // splitFences cuts pasted text into text and ``` code parts.
  const splitFences = (text) => {
    const parts = [], re = /^ {0,3}(`{3,}|~{3,})[ \t]*([\w+#.-]*)[^\n]*\n([\s\S]*?)(?:^ {0,3}\1[ \t]*$|$(?![\s\S]))/gm;
    let at = 0, m;
    while ((m = re.exec(text))) {
      if (m.index > at) parts.push({ type: "text", text: text.slice(at, m.index) });
      parts.push({ type: "code", lang: m[2].toLowerCase(), text: m[3].replace(/\n$/, "") });
      at = re.lastIndex;
    }
    if (at < text.length) parts.push({ type: "text", text: text.slice(at) });
    return parts;
  };

  const LANGS = [
    ["go", "Go", /^\s*(package \w+|func [\w(]|import \(|\w+ := )/m], ["rust", "Rust", /^\s*(fn \w+|let mut |use \w+::|impl )/m],
    ["python", "Python", /^\s*(def \w+\(|import \w+|from \w+ import|class \w+.*:$|print\()/m], ["sql", "SQL", /^\s*(select|insert into|update \w+ set|create table|with \w+ as)\b/im],
    ["javascript", "JavaScript", /^\s*(const |let |function |import .* from|export |console\.)/m], ["bash", "Shell", /^\s*(\$ |sudo |cd |npm |pip |git |curl |docker )/m],
    ["html", "HTML", /^\s*<(!doctype|html|div|p|span|a)\b/im], ["json", "JSON", /^\s*[{[]\s*"[\w-]+"\s*:/], ["yaml", "YAML", /^[\w-]+:\s*\S*\n[\w-]+:/m],
    ["c", "C", /^\s*#include\s*</m], ["java", "Java", /^\s*(public (static )?(class|void)|System\.out)/m],
  ];
  // The picker also offers languages we can't detect; "text" is Plain text.
  const PICK = [...LANGS.map((l) => [l[0], l[1]]), ["typescript", "TypeScript"], ["cpp", "C++"], ["css", "CSS"]].sort((a, b) => a[1].localeCompare(b[1]));
  const langLabel = (id) => id === "text" ? "Plain text" : (PICK.find((l) => l[0] === id) || [])[1] || (id ? id[0].toUpperCase() + id.slice(1) : "Code");
  const detectLang = (code) => (LANGS.find((l) => l[2].test(code)) || [""])[0];

  // ---------- Messages and the server ----------
  const alertBox = $("[data-alert]");
  const live = h("div", { class: "sr-only", "aria-live": "polite" });
  form.append(live);
  const announce = (t) => { live.textContent = ""; setTimeout(() => (live.textContent = t), 30); };
  const showError = (msg, link) => {
    alertBox.replaceChildren();
    if (!msg) return;
    const p = h("p", { class: "form-error", text: msg });
    if (link) p.append(" ", h("a", { href: link.href, text: link.text }));
    alertBox.append(p);
  };
  const api = async (method, url, body, extra = {}) => {
    let res;
    try {
      res = await fetch(url, { method, headers: { "X-CSRF-Token": csrf, Accept: "application/json", "Content-Type": "application/json" },
        body: body === undefined ? undefined : JSON.stringify(body), credentials: "same-origin", ...extra });
    } catch { return { status: 0, ok: false, data: {} }; } // offline
    let data = {};
    try { data = await res.json(); } catch { /* empty body */ }
    return { status: res.status, ok: res.ok, data };
  };

  let draftId = D.draft_id || "";
  let revision = D.revision || 0, lastSaved = "", inflight = null, again = false, saveTimer = 0, firstChange = 0, retryN = 0, retryTimer = 0, stopped = "";
  let waiting = false, dirtyLeave = false;
  const LKEY = (id) => `kk-draft:${D.uid}:${id}`;
  function clearLocal(id = draftId) { if (id) try { localStorage.removeItem(LKEY(id)); } catch { /* ignore */ } }
  const foot = $("[data-foot]");
  const showDone = (url) => {
    foot.replaceChildren(
      h("span", { class: "cmp-done", role: "status" }, icon(I.check), "Posted"),
      h("a", { class: "cmp-see", href: url, text: "See your kuki" }));
    $$("[data-post]").forEach((b) => (b.hidden = true));
    clearLocal();
    dirtyLeave = false;
  };
  if (D.status === "posted") return;

  // ---------- Build the editor ----------
  form.classList.add("js");
  form.addEventListener("submit", (e) => e.preventDefault());
  const body = $("[data-plain]");
  const chunksBox = h("div", { class: "cmp-chunks" });
  const addChunkBtn = $(".cmp-add-chunk");
  addChunkBtn.type = "button";
  addChunkBtn.removeAttribute("name");
  body.replaceChildren(chunksBox, addChunkBtn);
  const trackSel = $("#cmp-track");
  const trackID = () => (trackSel && trackSel.value !== "new" ? trackSel.value : "") || "";
  document.execCommand("defaultParagraphSeparator", false, "p");

  // Title: optional, one line, up to 100 characters. Enter goes to the first chunk.
  const titleBox = $(".cmp-title-input"), titleLeft = $("[data-title-left]");
  const fitTitle = () => { if (!titleBox) return; titleBox.style.height = "auto"; titleBox.style.height = titleBox.scrollHeight + "px"; };
  if (titleBox) {
    titleBox.addEventListener("keydown", (e) => {
      if (e.key !== "Enter" || e.isComposing) return;
      e.preventDefault();
      const t = textOf(chunks()[0]);
      setActive(chunks()[0]);
      t.focus();
      const r = document.createRange();
      r.selectNodeContents(t);
      r.collapse(true);
      getSelection().removeAllRanges();
      getSelection().addRange(r);
    });
    titleBox.addEventListener("input", () => {
      const one = titleBox.value.replace(/\s*\n+\s*/g, " ");
      if (one !== titleBox.value) titleBox.value = one; // pasted lines become one
      fitTitle();
    });
    addEventListener("resize", fitTitle);
    document.fonts?.ready.then(fitTitle);
  }

  let active = null; // the chunk section being edited
  const chunks = () => $$(".cmp-chunk", chunksBox);
  const textOf = (sec) => $(".cmp-text", sec);

  // Toolbar: + menu, B, I, link, list, inline code, inline formula. One element, under the active chunk (fixed at the bottom on phones).
  const menu = h("div", { class: "cmp-menu", role: "menu", "aria-label": "Add to this chunk", hidden: true });
  const plusBtn = h("button", { type: "button", class: "cmp-plus", "aria-label": "Add a quote, picture, formula, code or diagram", title: "Add",
    "aria-haspopup": "menu", "aria-expanded": "false", onclick: () => toggleMenu() }, icon(I.plus));
  const fmtBtn = (label, html, cmd, extra = {}) => h("button", { type: "button", class: "cmp-tool", "aria-label": label, title: label, onclick: cmd, ...extra },
    typeof html === "string" && html.startsWith("<") ? icon(html) : h("span", { "aria-hidden": "true", text: html }));
  const boldBtn = fmtBtn("Bold", "B", () => exec("bold"), { "aria-pressed": "false", class: "cmp-tool cmp-b" });
  const italicBtn = fmtBtn("Italic", "I", () => exec("italic"), { "aria-pressed": "false", class: "cmp-tool cmp-i" });
  const linkBtn = fmtBtn("Link", I.link, () => openLink());
  const listBtn = fmtBtn("List", I.list, () => exec("insertUnorderedList"));
  const codeBtn = fmtBtn("Code in a sentence", I.code, () => inlineWrap("code", (t) => `<code>${t}</code>`, "code"));
  const mathBtn = fmtBtn("Formula in a sentence", I.formula, () => inlineWrap("var", (t) => `<var>${t}</var>`, "x^2"));
  const linkInput = h("input", { class: "cmp-link-input", type: "url", "aria-label": "Link address", placeholder: "Paste a link", inputmode: "url" });
  const linkBox = h("div", { class: "cmp-link", hidden: true }, linkInput,
    h("button", { type: "button", class: "btn-text", text: "Add link", onclick: () => addLink() }),
    h("button", { type: "button", class: "cmp-tool", "aria-label": "Cancel link", title: "Cancel link", onclick: () => closeLink(true) }, icon(I.x)));
  const fmtGroup = h("div", { class: "cmp-fmt" }, boldBtn, italicBtn, linkBtn, listBtn, codeBtn, mathBtn);
  const toolbar = h("div", { class: "cmp-toolbar", role: "toolbar", "aria-label": "Add and format" },
    h("div", { class: "cmp-plus-wrap" }, plusBtn, menu), h("span", { class: "cmp-sep", "aria-hidden": "true" }), fmtGroup, linkBox);
  // Up, down and × for the active chunk: at the toolbar's right end on web, the chunk's bottom right on phones.
  const ctrlBtn = (label, ic, run) => h("button", { type: "button", class: "cmp-icon", "aria-label": label, title: label, onclick: run }, icon(svg(ic, 14)));
  const upBtn = ctrlBtn("Move chunk up", '<path d="M12 19V5M6 11l6-6 6 6"/>', () => move(-1));
  const downBtn = ctrlBtn("Move chunk down", '<path d="M12 5v14M6 13l6 6 6-6"/>', () => move(1));
  const ctrls = h("div", { class: "cmp-ctrls", role: "group", "aria-label": "This chunk", hidden: true }, upBtn, downBtn,
    ctrlBtn("Remove chunk", '<path d="M6 6l12 12M18 6 6 18"/>', () => removeChunk(active)));
  ctrls.addEventListener("mousedown", (e) => e.preventDefault());
  const phone = matchMedia("(max-width: 760px)");
  const placeCtrls = () => { if (active) (phone.matches ? active : toolbar).append(ctrls); };
  phone.addEventListener("change", placeCtrls);
  toolbar.addEventListener("mousedown", (e) => { if (!e.target.closest("input")) e.preventDefault(); }); // keep the text's selection
  toolbar.addEventListener("keydown", (e) => {
    if (e.key === "Escape") { toggleMenu(false); closeLink(true); }
    if (e.key === "Enter" && e.target === linkInput) { e.preventDefault(); addLink(); }
  });
  document.addEventListener("pointerdown", (e) => { if (!menu.hidden && !e.target.closest(".cmp-plus-wrap")) toggleMenu(false); });

  function toggleMenu(open = menu.hidden) {
    menu.hidden = !open;
    plusBtn.setAttribute("aria-expanded", String(open));
    if (!open) return;
    const pics = $$('.cmp-att[data-type="picture"]', chunksBox).length;
    menu.replaceChildren(...attachOrder().map((t) => h("button", { type: "button", role: "menuitem", class: "cmp-menu-item",
      disabled: t === "picture" && pics >= MAX_PICS, title: t === "picture" && pics >= MAX_PICS ? "Up to 4 pictures per kuki" : null,
      onclick: () => { toggleMenu(false); if (t === "picture") pickPicture(); else addAttachment(active, { type: t }, true); } }, icon(I[t === "code" ? "codeblock" : t]), LABELS[t])));
    menu.querySelector("button:not([disabled])")?.focus();
  }
  menu.addEventListener("keydown", (e) => {
    const items = $$("button:not([disabled])", menu), at = items.indexOf(document.activeElement);
    if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); items[(at + (e.key === "ArrowDown" ? 1 : items.length - 1)) % items.length]?.focus(); }
    if (e.key === "Escape") { toggleMenu(false); plusBtn.focus(); }
  });

  let range = null;
  document.addEventListener("selectionchange", () => {
    const s = getSelection();
    if (!s.rangeCount || !active) return;
    const n = s.anchorNode, el = n && (n.nodeType === 1 ? n : n.parentElement);
    if (!el || el.closest(".cmp-text") !== textOf(active) || el.closest(".cmp-att")) return;
    range = s.getRangeAt(0).cloneRange();
    boldBtn.setAttribute("aria-pressed", String(document.queryCommandState("bold")));
    italicBtn.setAttribute("aria-pressed", String(document.queryCommandState("italic")));
  });
  const restore = () => {
    const t = textOf(active);
    t.focus({ preventScroll: true });
    const s = getSelection();
    if (!range || !t.contains(range.commonAncestorContainer)) { range = document.createRange(); range.selectNodeContents(t); range.collapse(false); }
    s.removeAllRanges();
    s.addRange(range);
    return t;
  };
  function exec(cmd, arg) { restore(); document.execCommand(cmd, false, arg); changed(); }
  // inlineWrap turns the selection into inline code or a formula, or one back into plain text.
  function inlineWrap(match, wrap, sample) {
    const t = restore(), s = getSelection(), r = s.getRangeAt(0);
    const host = r.startContainer.nodeType === 1 ? r.startContainer : r.startContainer.parentElement;
    const code = host.closest(match);
    if (code && t.contains(code)) { // turn it back into plain text
      const sel = document.createRange();
      sel.selectNode(code);
      s.removeAllRanges();
      s.addRange(sel);
      document.execCommand("insertText", false, code.textContent);
    } else {
      const text = r.toString();
      document.execCommand("insertHTML", false, wrap(escHTML(text || sample)));
      const el = !text && s.anchorNode?.parentElement?.closest(match);
      if (el) s.selectAllChildren(el); // typing replaces the sample
    }
    changed();
  }
  let linkWasEmpty = true;
  function openLink() {
    restore();
    linkWasEmpty = getSelection().isCollapsed;
    fmtGroup.hidden = true;
    linkBox.hidden = false;
    linkInput.value = "";
    linkInput.focus();
  }
  function closeLink(back) {
    if (linkBox.hidden) return;
    linkBox.hidden = true;
    fmtGroup.hidden = false;
    if (back) restore();
  }
  function addLink() {
    const url = safeURL(linkInput.value);
    if (!url) { linkInput.setCustomValidity("Use a web address starting with http or https"); linkInput.reportValidity(); return; }
    linkInput.setCustomValidity("");
    closeLink(true);
    if (linkWasEmpty) document.execCommand("insertHTML", false, `<a href="${escHTML(url)}">${escHTML(url)}</a>&nbsp;`);
    else document.execCommand("createLink", false, url);
    changed();
  }

  // ---------- Chunks ----------
  // The text box also holds attachment boxes; textIn reads only what was typed.
  const textIn = (t) => [...t.childNodes].map((n) => n.nodeType === 3 ? n.data : n.nodeType === 1 && !n.classList.contains("cmp-att") ? n.innerText : "").join("");
  const isEmptyText = (t) => !textIn(t).replace(/​/g, "").trim() && !t.querySelector("li");
  // A chunk is blocks top to bottom: text, and code, quotes, pictures, formulas and diagrams as boxes inside the text.
  // htmls are the server's renderings of its text blocks; drafts kept in this browser before blocks have text_md and attachments.
  function makeChunk(content = {}, htmls = []) {
    const text = h("div", { class: "cmp-text", contenteditable: "true", role: "textbox", "aria-multiline": "true", spellcheck: "true" });
    const count = h("p", { class: "cmp-count" });
    const sec = h("section", { class: "cmp-chunk", "data-id": content.id || "c" + Math.random().toString(36).slice(2, 8) }, text, count);
    text.addEventListener("paste", onPaste);
    text.addEventListener("keydown", onTextKey);
    const blocks = content.blocks || [...(content.text_md ? [{ type: "text", md: content.text_md }] : []), ...(content.attachments || [])];
    blocks.forEach((b, i) => {
      if (b.type !== "text") return addAttachment(sec, b, false);
      const part = h("div");
      part.innerHTML = ((htmls || [])[i] || blocksHTML(b.md || "")).replace(/>\s*\n\s*</g, "><").trim(); // newlines would show: the box keeps white space
      part.querySelectorAll("img").forEach((x) => x.remove()); // pictures are their own blocks
      part.querySelectorAll(".math.inline").forEach((x) => x.replaceWith(h("var", { text: x.textContent.replace(/^\\\(|\\\)$/g, "") })));
      text.append(...part.childNodes);
    });
    keepLine(text);
    return sec;
  }
  function setActive(sec) {
    if (!sec || sec === active) return;
    active = sec;
    toggleMenu(false);
    closeLink(false);
    range = null;
    sec.append(toolbar);
    placeCtrls();
    refresh();
  }
  chunksBox.addEventListener("focusin", (e) => setActive(e.target.closest(".cmp-chunk")));
  chunksBox.addEventListener("click", (e) => {
    const sec = e.target.closest(".cmp-chunk");
    if (sec && e.target === sec) textOf(sec).focus();
  });
  function move(d) {
    const btn = d < 0 ? upBtn : downBtn, sec = active, all = chunks(), i = all.indexOf(sec), j = i + d;
    if (j < 0 || j >= all.length) return;
    if (d < 0) all[j].before(sec); else all[j].after(sec);
    refresh();
    (btn.disabled ? textOf(sec) : btn).focus();
    announce(`Chunk moved to position ${j + 1}`);
    changed();
  }
  function removeChunk(sec) {
    const all = chunks();
    if (all.length < 2) return;
    const i = all.indexOf(sec);
    sec.remove();
    active = null;
    const next = chunks()[Math.max(0, i - 1)];
    setActive(next);
    textOf(next).focus();
    announce("Chunk removed");
    changed();
  }
  function addChunk(after = null, content = {}, focus = true) {
    if (chunks().length >= MAX_CHUNKS) return null;
    const sec = makeChunk(content);
    if (after) after.after(sec); else chunksBox.append(sec);
    if (focus) { setActive(sec); textOf(sec).focus(); }
    refresh();
    return sec;
  }
  addChunkBtn.addEventListener("click", () => { addChunk(); changed(); });

  function onTextKey(e) {
    if (e.target.closest(".cmp-att")) return;
    const mod = e.metaKey || e.ctrlKey;
    if (mod && !e.altKey && e.key.toLowerCase() === "k") { e.preventDefault(); openLink(); }
    if (mod && !e.altKey && e.key.toLowerCase() === "b") { e.preventDefault(); exec("bold"); }
    if (mod && !e.altKey && e.key.toLowerCase() === "i") { e.preventDefault(); exec("italic"); }
    if (e.key === "Escape") { toggleMenu(false); closeLink(false); }
  }

  // ---------- Attachments ----------
  const uid = () => Math.random().toString(36).slice(2, 10);
  function grow(t) { t.style.height = "auto"; t.style.height = t.scrollHeight + "px"; }
  function pickPicture() {
    const sec = active, file = h("input", { type: "file", accept: "image/jpeg,image/png,image/gif,image/webp" });
    file.addEventListener("change", () => { if (file.files[0]) addAttachment(sec, { type: "picture" }, true, file.files[0]); });
    file.click();
  }
  const isBlock = (n) => n.nodeType === 1 && /^(P|DIV|UL|OL|H[1-6]|BLOCKQUOTE|PRE)$/.test(n.nodeName);
  const has = (r) => !!r.toString().replace(/​/g, "").trim();
  // placeAtCursor puts the box where the writer's cursor is, splitting the paragraph there; no cursor puts it at the end.
  function placeAtCursor(t, box) {
    if (!range || !t.contains(range.startContainer) || range.startContainer.parentElement?.closest(".cmp-att")) return t.append(box);
    const mark = h("span");
    const r = range.cloneRange();
    r.collapse(true);
    r.insertNode(mark);
    let line = null; // loose inline nodes become a paragraph, so there is a block to split
    [...t.childNodes].forEach((n) => {
      if (isBlock(n)) { line = null; return; }
      line = line || t.insertBefore(h("p"), n);
      line.append(n);
    });
    let blk = mark;
    while (blk.parentNode !== t) blk = blk.parentNode;
    if (blk.nodeName !== "P" && !(blk.nodeName === "DIV" && !blk.classList.contains("cmp-att"))) { mark.remove(); return blk.after(box); }
    const head = document.createRange(), tail = document.createRange();
    head.setStart(blk, 0); head.setEndBefore(mark);
    tail.setStartAfter(mark); tail.setEnd(blk, blk.childNodes.length);
    if (has(tail)) blk.after(h("p", {}, tail.extractContents()));
    mark.remove();
    if (has(head)) blk.after(box); else blk.replaceWith(box);
  }
  // A box can't hold the cursor: keep a line after the last one to type on.
  const keepLine = (t) => { if (!t.lastChild || t.lastChild.classList?.contains("cmp-att")) t.append(h("p", {}, h("br"))); };
  function addAttachment(sec, a, focus, pickedFile) {
    a = { id: a.id || uid(), type: a.type, lang: a.lang || "", lang_auto: !!a.lang_auto || !a.lang, text: a.text || "", source: a.source || "", image_id: a.image_id || "", alt: a.alt || "", tex: a.tex || "" };
    const remove = (label) => h("button", { type: "button", class: "cmp-icon cmp-remove", "aria-label": "Remove " + label, title: "Remove " + label,
      onclick: (e) => {
        const box = e.currentTarget.closest(".cmp-att"), t = box.closest(".cmp-text");
        box.remove();
        t.focus();
        announce(label[0].toUpperCase() + label.slice(1) + " removed");
        changed();
      } }, icon(I.trash));
    let box, first;
    if (a.type === "code") {
      // Auto shows the detected language; a language the writer picks is never changed by detection.
      const label = h("span", { class: "cmp-lang" });
      const opts = [...PICK];
      if (a.lang && a.lang !== "text" && !opts.some((l) => l[0] === a.lang)) opts.push([a.lang, langLabel(a.lang)]);
      const sel = h("select", { class: "cmp-lang-sel", "aria-label": "Code language" }, h("option", { value: "" }),
        ...opts.map(([v, t]) => h("option", { value: v, text: t })), h("option", { value: "text", text: "Plain text" }));
      const ta = h("textarea", { class: "cmp-code", "aria-label": "Code", placeholder: "Paste your code", spellcheck: "false", wrap: "off", autocapitalize: "off", autocomplete: "off", rows: "2" });
      ta.value = a.text;
      const show = () => {
        const auto = box.dataset.auto === "1";
        if (auto) box.dataset.lang = detectLang(ta.value);
        const name = langLabel(box.dataset.lang);
        sel.options[0].textContent = auto && box.dataset.lang ? `Auto (${name})` : "Auto";
        sel.value = auto ? "" : box.dataset.lang;
        label.textContent = auto && !box.dataset.lang ? "Auto" : name;
      };
      sel.addEventListener("change", () => {
        box.dataset.auto = sel.value ? "" : "1";
        box.dataset.lang = sel.value;
        show();
        changed();
      });
      ta.addEventListener("input", () => {
        if (box.dataset.auto) show();
        ta.rows = Math.max(2, Math.min(16, ta.value.split("\n").length));
      });
      ta.rows = Math.max(2, Math.min(16, a.text.split("\n").length));
      box = h("div", { class: "cmp-att cmp-att-code", "data-lang": a.lang, "data-auto": a.lang_auto ? "1" : "" },
        h("div", { class: "cmp-att-head" }, h("label", { class: "cmp-lang-pick" }, label, icon(I.chev), sel), remove("code")), ta);
      show();
      first = ta;
    } else if (a.type === "quote") {
      const ta = h("textarea", { class: "cmp-quote", "aria-label": "Quote", placeholder: "Type or paste the quote", rows: "1" });
      ta.value = a.text;
      ta.addEventListener("input", () => grow(ta));
      const src = h("input", { class: "cmp-source", "aria-label": "Where is the quote from?", placeholder: "Who said it, or where it’s from", value: a.source });
      box = h("div", { class: "cmp-att cmp-att-quote" }, ta, h("div", { class: "cmp-source-row" }, h("span", { "aria-hidden": "true", text: "—" }), src, remove("quote")));
      requestAnimationFrame(() => grow(ta));
      first = ta;
    } else if (a.type === "formula") {
      const inp = h("input", { class: "cmp-tex", "aria-label": "Formula", placeholder: "Type a formula, like x^2", spellcheck: "false", autocapitalize: "off", autocomplete: "off", value: a.tex });
      const view = h("div", { class: "cmp-tex-view", "aria-hidden": "true" });
      const draw = () => {
        box.classList.toggle("is-empty", !inp.value.trim());
        if (!window.katex || !inp.value.trim()) { view.textContent = ""; return; }
        try { katex.render(inp.value, view, { throwOnError: false, displayMode: true, output: "html" }); } catch { view.textContent = inp.value; }
      };
      inp.addEventListener("input", draw);
      box = h("div", { class: "cmp-att cmp-att-formula" }, h("div", { class: "cmp-att-tools" }, inp, remove("formula")), view);
      if (window.katex) draw(); else addEventListener("load", draw, { once: true });
      first = inp;
    } else if (a.type === "diagram") {
      // Draws as you type; a line Mermaid can't read keeps the last drawing, faded, until it can.
      const ta = h("textarea", { class: "cmp-dia", "aria-label": "Diagram", placeholder: "Type a diagram, like A --> B", rows: "1", spellcheck: "false", wrap: "off", autocapitalize: "off", autocomplete: "off" });
      ta.value = a.text;
      const msg = h("p", { class: "cmp-dia-err", role: "status", hidden: true });
      const view = h("div", { class: "cmp-dia-view" });
      let n = 0, timer = 0;
      const draw = async () => {
        const src = ta.value, my = ++n;
        box.classList.toggle("is-empty", !src.trim());
        if (!src.trim()) { view.replaceChildren(); msg.hidden = true; box.classList.remove("is-stale"); return; }
        try {
          const fig = await drawDiagram(src);
          if (my !== n) return;
          view.replaceChildren(fig);
          msg.hidden = true;
          box.classList.remove("is-stale");
        } catch (e) {
          if (my !== n) return;
          const had = view.childElementCount > 0;
          msg.textContent = (e.line ? `Can’t draw line ${e.line} yet.` : "Can’t draw this yet.") + (had ? " The last drawing stays until it works." : "");
          msg.hidden = false;
          box.classList.toggle("is-stale", had);
        }
      };
      ta.addEventListener("input", () => { grow(ta); clearTimeout(timer); timer = setTimeout(draw, 300); });
      box = h("div", { class: "cmp-att cmp-att-diagram" }, h("div", { class: "cmp-att-tools" }, ta, remove("diagram")), msg, view);
      requestAnimationFrame(() => grow(ta));
      draw();
      first = ta;
    } else if (a.type === "picture") {
      const img = h("img", { alt: "", hidden: true });
      const bar = h("progress", { class: "cmp-progress", max: "100", value: "0", hidden: true, "aria-label": "Uploading picture" });
      const err = h("p", { class: "form-error cmp-pic-error", role: "alert", hidden: true });
      const retry = h("button", { type: "button", class: "btn-text", text: "Try again", hidden: true });
      // The remove and ALT buttons sit on the picture; ALT opens a small box to describe it.
      const alt = h("input", { class: "cmp-alt", "aria-label": "Alt text", placeholder: "Describe the picture", maxlength: String(MAX_ALT), value: a.alt });
      const tick = icon(svg('<path d="m4 12 6 6L20 6"/>', 10, 3.4));
      const altBtn = h("button", { type: "button", class: "cmp-alt-btn", "aria-expanded": "false" }, h("span", { class: "cmp-chip" }, tick, "ALT"));
      const done = h("button", { type: "button", class: "cmp-alt-done", text: "Done" });
      const pop = h("div", { class: "cmp-alt-pop", hidden: true }, alt, done);
      const mark = () => { const has = !!alt.value.trim(), l = has ? "Edit alt text" : "Add alt text"; tick.style.display = has ? "" : "none"; altBtn.setAttribute("aria-label", l); altBtn.title = l; };
      const openAlt = (on) => { pop.hidden = !on; altBtn.setAttribute("aria-expanded", String(on)); if (on) alt.focus({ preventScroll: true }); };
      altBtn.addEventListener("click", () => openAlt(pop.hidden));
      done.addEventListener("click", () => { openAlt(false); altBtn.focus(); });
      alt.addEventListener("keydown", (e) => { if (e.key !== "Enter" && e.key !== "Escape") return; e.preventDefault(); e.stopPropagation(); openAlt(false); altBtn.focus(); });
      alt.addEventListener("input", () => { img.alt = alt.value; mark(); });
      document.addEventListener("pointerdown", (e) => { if (!pop.hidden && !e.target.closest(".cmp-pic-alt")) openAlt(false); });
      const rm = remove("picture");
      rm.className = "cmp-pic-x";
      rm.replaceChildren(h("span", { class: "cmp-chip" }, icon(svg('<path d="M6 6l12 12M18 6 6 18"/>', 12, 2.6))));
      box = h("div", { class: "cmp-att cmp-att-picture", "data-image": a.image_id },
        h("div", { class: "cmp-pic" }, img, rm, h("div", { class: "cmp-pic-alt" }, altBtn, pop)), bar, h("div", { class: "cmp-pic-err-row" }, err, retry));
      mark();
      const show = (url) => { img.src = url; img.hidden = false; img.alt = alt.value; };
      if (a.image_id && D.images && D.images[a.image_id]) show(D.images[a.image_id]);
      let last = null;
      const upload = (f) => {
        last = f;
        err.hidden = retry.hidden = true;
        if (!/^image\/(jpeg|png|gif|webp)$/.test(f.type)) { err.textContent = "That file type isn’t supported. Use a JPEG, PNG, GIF or WebP image."; err.hidden = false; return; }
        if (f.size > 5 * 1024 * 1024) { err.textContent = "That picture is over 5 MB. Try a smaller one."; err.hidden = false; return; }
        const fd = new FormData();
        fd.append("image", f);
        const x = new XMLHttpRequest();
        x.open("POST", "/uploads");
        x.setRequestHeader("X-CSRF-Token", csrf);
        x.responseType = "json";
        bar.hidden = false;
        bar.value = 0;
        x.upload.onprogress = (e) => { if (e.lengthComputable) bar.value = Math.round((e.loaded / e.total) * 100); };
        x.onload = () => {
          bar.hidden = true;
          const r = x.response || {};
          if (x.status === 200 && r.id) { box.dataset.image = r.id; show(r.url); announce("Picture uploaded"); changed(); return; }
          err.textContent = r.error || "Upload failed.";
          err.hidden = false;
          retry.hidden = x.status !== 0 && x.status < 500;
        };
        x.onerror = () => { bar.hidden = true; err.textContent = "Upload failed. Check your connection."; err.hidden = retry.hidden = false; };
        x.send(fd);
      };
      retry.addEventListener("click", () => last && upload(last));
      if (pickedFile) upload(pickedFile);
      first = null; // the box opens on the picture, not in the alt text
    } else return;
    box.dataset.type = a.type;
    box.dataset.id = a.id;
    box.contentEditable = "false";
    const t = textOf(sec);
    if (focus) placeAtCursor(t, box); else t.append(box);
    if (t.isConnected) keepLine(t); // a chunk being built gets its line from makeChunk, after its last block
    if (focus) first?.focus();
    refresh();
    return box;
  }

  // ---------- Content, lengths, Post button ----------
  function content() {
    const step = $("#cmp-step-sel")?.value;
    return { v: 1, title: titleBox ? titleBox.value.trim() : "", ...(step ? { step_id: step } : {}), chunks: chunks().map((sec) => ({ id: sec.dataset.id, blocks: blocksOf(textOf(sec)) })) };
  }
  // blocksOf reads the text box top to bottom: the text between boxes, and each box.
  function blocksOf(t) {
    const out = [];
    let part = h("div");
    const flush = () => { const md = toMD(part); if (md.trim()) out.push({ type: "text", md }); part = h("div"); };
    t.childNodes.forEach((n) => {
      if (n.nodeType === 1 && n.classList.contains("cmp-att")) { flush(); out.push(attOf(n)); } else part.append(n.cloneNode(true));
    });
    flush();
    return out;
  }
  function attOf(b) {
    const t = b.dataset.type, a = { id: b.dataset.id, type: t };
    if (t === "code") { a.lang = b.dataset.lang || ""; a.text = $(".cmp-code", b).value; if (b.dataset.auto) a.lang_auto = true; }
    if (t === "quote") { a.text = $(".cmp-quote", b).value; a.source = $(".cmp-source", b).value; }
    if (t === "formula") a.tex = $(".cmp-tex", b).value;
    if (t === "diagram") a.text = $(".cmp-dia", b).value;
    if (t === "picture") { a.image_id = b.dataset.image || ""; a.alt = $(".cmp-alt", b).value; }
    return a;
  }
  const visible = (s) => [...(s || "").replace(/\n/g, "")].length;
  function lengthOf(sec) {
    let n = visible(textIn(textOf(sec)).replace(/​/g, ""));
    $$(".cmp-code,.cmp-quote,.cmp-source,.cmp-tex,.cmp-dia", sec).forEach((f) => (n += visible(f.value)));
    return n;
  }
  const hasContent = (c) => c.chunks.some((ch) => ch.blocks.some((b) => (b.md || b.text || b.source || b.tex || b.image_id || "").trim()));
  const hasAny = (c) => !!c.title || hasContent(c); // a title alone is worth keeping as a draft, not posting
  function refresh() {
    const all = chunks(), multi = all.length > 1;
    let over = false;
    all.forEach((sec, i) => {
      const t = textOf(sec);
      sec.classList.toggle("multi", multi);
      sec.classList.toggle("is-active", sec === active);
      sec.setAttribute("aria-label", `Chunk ${i + 1}`);
      t.setAttribute("aria-label", `Chunk ${i + 1}`);
      t.dataset.ph = i === 0 ? "What did you learn or build today?" : "The detail, the source, or the mistake";
      t.dataset.empty = isEmptyText(t) && !$(".cmp-att", t) ? "1" : "0";
      const left = MAX_LEN - lengthOf(sec), count = $(".cmp-count", sec);
      count.textContent = left < 0 ? `${-left} over the limit` : left <= SHOW_LEFT ? `${left} left` : "";
      count.classList.toggle("over", left < 0);
      if (left < 0) over = true;
      if (sec === active) { upBtn.disabled = i === 0; downBtn.disabled = i === all.length - 1; }
    });
    ctrls.hidden = !multi;
    if (titleLeft) { const n = 100 - [...titleBox.value].length; titleLeft.textContent = n <= 20 ? `${n} left` : ""; }
    addChunkBtn.disabled = all.length >= MAX_CHUNKS;
    const c = content();
    const can = hasContent(c) && !over && !waiting && (editingPost || (trackID() && !D.limit_msg));
    $$("[data-post]").forEach((b) => { b.disabled = !can; });
    return c;
  }

  // ---------- Paste ----------
  let splitBar = null;
  function onPaste(e) {
    if (e.target.closest?.(".cmp-att")) return;
    const text = (e.clipboardData && e.clipboardData.getData("text/plain") || "").replace(/\r\n?/g, "\n");
    e.preventDefault();
    if (!text) return;
    const sec = e.currentTarget.closest(".cmp-chunk"), t = textOf(sec);
    const wasEmpty = isEmptyText(t) && !$(".cmp-att", sec);
    const parts = splitFences(text);
    let cur = sec, first = true;
    for (const p of parts) {
      if (p.type === "code") {
        addAttachment(cur, p.lang === "mermaid" ? { type: "diagram", text: p.text } : { type: "code", lang: p.lang, text: p.text }, false);
        first = false;
        continue;
      }
      if (!p.text.trim()) continue;
      if (first) insertMD(p.text);
      else {
        const next = addChunk(cur, { blocks: [{ type: "text", md: p.text }] }, false);
        if (next) cur = next;
        else textOf(cur).insertAdjacentHTML("beforeend", blocksHTML(p.text)); // no room for another chunk: keep the text here
      }
      first = false;
    }
    changed();
    const paras = text.split(/\n\s*\n/).map((p) => p.trim()).filter(Boolean);
    if (wasEmpty && parts.length === 1 && text.length >= 400 && paras.length > 1) offerSplit(sec, paras);
  }
  function insertMD(md) {
    const html = blocksHTML(md);
    if (/^<p>[^]*<\/p>$/.test(html) && !html.slice(3).includes("<p>") && !/[<&]/.test(html.slice(3, -4).replace(/<br>/g, ""))) {
      document.execCommand("insertText", false, md.replace(/^\n+|\n+$/g, ""));
    } else document.execCommand("insertHTML", false, html);
  }
  function offerSplit(sec, paras) {
    splitBar?.remove();
    const room = MAX_CHUNKS - chunks().length + 1, n = Math.min(paras.length, room);
    if (n < 2) return;
    const done = () => { splitBar.remove(); splitBar = null; textOf(sec).focus(); };
    splitBar = h("div", { class: "cmp-split", role: "status" },
      h("span", { text: `That’s a long note. Split it into ${n} chunks?` }),
      h("button", { type: "button", class: "btn btn-primary", text: "Split", onclick: () => {
        const groups = paras.slice(0, n - 1).map((p) => [p]).concat([paras.slice(n - 1)]);
        const atts = $$(".cmp-att", sec);
        atts.forEach((x) => x.remove());
        textOf(sec).innerHTML = blocksHTML(groups[0].join("\n\n"));
        let cur = sec;
        groups.slice(1).forEach((g) => { cur = addChunk(cur, { blocks: [{ type: "text", md: g.join("\n\n") }] }, false) || cur; });
        textOf(cur).append(...atts);
        keepLine(textOf(cur));
        done();
        changed();
      } }),
      h("button", { type: "button", class: "btn-text", text: "Keep as one", onclick: done }));
    sec.after(splitBar);
    splitBar.querySelector("button").focus();
  }

  // ---------- Autosave, local copy, conflicts ----------
  const snapshot = () => JSON.stringify({ track_id: trackID(), content: content() });
  const setStatus = (t, cls = "") => $$("[data-status]").forEach((s) => { s.textContent = t; s.classList.toggle("error", cls === "error"); });
  function storeLocal(snap) {
    if (!draftId) return;
    try { localStorage.setItem(LKEY(draftId), JSON.stringify({ ...JSON.parse(snap), revision, at: Date.now() })); } catch { /* full or private mode */ }
  }
  const B32 = "0123456789ABCDEFGHJKMNPQRSTVWXYZ";
  function ulid() {
    let t = Date.now(), s = "";
    for (let i = 0; i < 10; i++) { s = B32[t % 32] + s; t = Math.floor(t / 32); }
    crypto.getRandomValues(new Uint8Array(16)).forEach((b) => (s += B32[b % 32]));
    return s;
  }

  function changed() {
    const c = refresh();
    if (editingPost) { dirtyLeave = true; return; }
    if (!draftId && !hasAny(c)) return; // a draft starts with the first real content
    if (!draftId) draftId = ulid();
    dirtyLeave = true;
    const snap = snapshot();
    storeLocal(snap);
    if (stopped) return;
    clearTimeout(saveTimer);
    const now = Date.now();
    if (!firstChange) firstChange = now;
    if (now - firstChange >= 5000) save();
    else saveTimer = setTimeout(save, 800);
  }
  form.addEventListener("input", (e) => { if (!e.target.closest(".cmp-toolbar")) changed(); });
  trackSel?.addEventListener("change", async () => {
    if (trackSel.value === "new") {
      if (draftId) await flush();
      location.href = "/tracks/new?next=" + encodeURIComponent(draftId ? "/write?draft=" + draftId : "/write");
      return;
    }
    changed();
  });
  // The track change swaps in that track's step picker (htmx); save again with its step.
  document.addEventListener("htmx:afterSettle", (e) => { if (e.detail.pathInfo?.requestPath?.startsWith("/write/steps")) changed(); });

  async function save(keepalive = false) {
    clearTimeout(saveTimer);
    if (!draftId || editingPost || waiting) return true;
    if (inflight) { again = true; return inflight; }
    const snap = snapshot();
    if (snap === lastSaved) return true;
    firstChange = 0;
    setStatus("Saving…");
    const body = { base_revision: revision, track_id: trackID() || null, content: JSON.parse(snap).content };
    inflight = (async () => {
      const r = await api("PUT", `/drafts/${draftId}`, body, { keepalive: keepalive && snap.length < 60000 });
      inflight = null;
      return handleSave(r, snap);
    })();
    const ok = await inflight;
    if (again) { again = false; return save(); }
    return ok;
  }
  function handleSave(r, snap) {
    if (r.ok) {
      revision = r.data.revision;
      lastSaved = snap;
      retryN = 0;
      if (snapshot() === snap) { clearLocal(); dirtyLeave = false; }
      setStatus("Draft saved");
      if (!location.search.includes(draftId)) history.replaceState(history.state, "", "/write?draft=" + draftId);
      return true;
    }
    if (r.status === 409) { // changed on another device: this text becomes a new draft, nothing is overwritten
      clearLocal();
      draftId = ulid();
      revision = 0;
      lastSaved = "";
      showError("This draft was also changed somewhere else. We kept both.");
      announce("This draft was also changed somewhere else. We kept both.");
      storeLocal(snap);
      setTimeout(save, 0);
      return false;
    }
    if (r.status === 410 || r.status === 404) { stopped = "gone"; deletedElsewhere(); return false; }
    if (r.status === 401) {
      stopped = "auth";
      setStatus("", "");
      showError("Sign in again to save.", { href: "/login?next=" + encodeURIComponent("/write?draft=" + draftId), text: "Sign in" });
      return false;
    }
    if (r.status === 422 || r.status === 413 || r.status === 403) { // too many drafts, too big: keep it on this device
      setStatus("Not saved", "error");
      showError(r.data.error || "This draft couldn’t be saved.");
      return false;
    }
    const wait = [2, 5, 15][retryN] || 30;
    retryN++;
    if (retryN === 1) announce("Not saved. Retrying…");
    setStatus("Not saved. Retrying…", "error");
    clearTimeout(retryTimer);
    retryTimer = setTimeout(() => { lastSaved = ""; save(); }, wait * 1000);
    return false;
  }
  async function flush() {
    if (inflight) await inflight;
    return save();
  }
  addEventListener("online", () => { if (retryN) { clearTimeout(retryTimer); save(); } });
  const leaving = () => { if (!waiting && draftId && snapshot() !== lastSaved && !stopped) save(true); };
  addEventListener("pagehide", leaving);
  document.addEventListener("visibilitychange", () => { if (document.visibilityState === "hidden") leaving(); });
  // A closed tab, reload or crash keeps the autosaved draft without asking; an edit to a posted kuki has no draft, so the browser asks.
  addEventListener("beforeunload", (e) => {
    if (!editingPost || !dirtyLeave || waiting) return;
    e.preventDefault();
    e.returnValue = "";
  });

  // A copy left on this device by an earlier visit that never reached the server: send it now.
  function flushOrphans() {
    if (editingPost) return;
    for (const k of Object.keys(localStorage)) {
      if (!k.startsWith(`kk-draft:${D.uid}:`)) continue;
      const id = k.split(":")[2];
      if (id === draftId) continue;
      let v;
      try { v = JSON.parse(localStorage.getItem(k)); } catch { continue; }
      if (!v || !v.content) { localStorage.removeItem(k); continue; }
      const send = (target, rev) => api("PUT", `/drafts/${target}`, { base_revision: rev, track_id: v.track_id || null, content: v.content }).then((r) => {
        if (r.ok || r.status === 410) localStorage.removeItem(k);
        else if (r.status === 409) return send(ulid(), 0);
      }).catch(() => {});
      send(id, v.revision || 0);
    }
  }

  // ---------- Dialogs ----------
  let backTo = null;
  function dialog({ title, text, buttons, onclose }) {
    backTo = document.activeElement;
    const back = h("div", { class: "cmp-dialog-back" });
    const close = () => { back.remove(); onclose?.(); backTo?.focus(); };
    const btns = buttons.map((b) => h(b.href ? "a" : "button", { type: b.href ? null : "button", href: b.href || null, class: "cmp-dlg-btn " + (b.class || ""), text: b.text,
      onclick: async (e) => { if (b.run) { e.preventDefault(); await b.run(close); } else if (!b.href) close(); } }));
    const box = h("section", { class: "cmp-dialog", role: "alertdialog", "aria-modal": "true", "aria-labelledby": "cmp-dlg-h", "aria-describedby": "cmp-dlg-p" },
      h("h2", { id: "cmp-dlg-h", text: title }), h("p", { id: "cmp-dlg-p", text }), h("div", { class: "cmp-dlg-err", role: "alert" }), ...btns);
    back.append(box);
    back.addEventListener("click", (e) => { if (e.target === back) close(); });
    box.addEventListener("keydown", (e) => {
      if (e.key === "Escape") { e.preventDefault(); close(); }
      if (e.key !== "Tab") return;
      const items = $$("a,button", box), at = items.indexOf(document.activeElement);
      e.preventDefault();
      items[(at + (e.shiftKey ? items.length - 1 : 1)) % items.length].focus();
    });
    document.body.append(back);
    btns[0].focus();
    return { close, err: (t) => ($(".cmp-dlg-err", box).textContent = t) };
  }
  function deletedElsewhere() {
    const d = dialog({ title: "This draft was deleted on another device.", text: "Keep what you have here as a new draft, or close it.", buttons: [
      { text: "Keep as a new draft", class: "primary", run: async (close) => { clearLocal(); draftId = ulid(); revision = 0; lastSaved = ""; stopped = ""; close(); await save(); } },
      { text: "Close", run: async () => { clearLocal(); dirtyLeave = false; location.href = "/"; } },
    ] });
    return d;
  }
  // Close, a link inside the app and Back ask once when there's something written; go(url) then continues there.
  let asking = false;
  function askLeave(url) {
    const go = (to) => {
      asking = false;
      dirtyLeave = false;
      if (to !== "back") return void (location.href = to);
      if (history.length > 2) history.go(-2); // past our extra entry
      else location.href = "/"; // the editor was the tab's first page
    };
    if (waiting || stopped === "auth") return go(url); // after Post nothing is asked; signed out, the copy stays on this device
    if (editingPost) {
      if (!dirtyLeave) return go(url);
      asking = true;
      return dialog({ title: "Discard changes?", text: "Your edits to this kuki will be lost.", onclose: () => (asking = false), buttons: [
        { text: "Discard changes", class: "danger", run: async () => go(url) },
        { text: "Keep editing" },
      ] });
    }
    if (!draftId && !hasAny(content())) return go(url); // nothing written: just go
    asking = true;
    const d = dialog({ title: "Keep this as a draft?", text: "You can finish it later, on any device. If you discard it, it’s gone for good.", onclose: () => (asking = false), buttons: [
      { text: "Keep draft", class: "primary", run: async () => {
        if (!hasAny(content()) && draftId && !lastSaved) { clearLocal(); return go(url); }
        if (stopped === "auth") return d.err("Sign in again to save. Your text is kept on this device.");
        if (!(await flush())) return d.err("Not saved. Check your connection and try again.");
        go(url);
      } },
      { text: "Discard", class: "danger", run: async () => {
        clearTimeout(saveTimer);
        clearTimeout(retryTimer);
        stopped = "discarded";
        if (inflight) await inflight;
        if (draftId && (lastSaved || revision)) {
          const r = await api("POST", `/drafts/${draftId}/discard`);
          if (!r.ok && r.status !== 404 && r.status !== 410) { stopped = ""; return d.err("Couldn’t discard. Try again."); }
        }
        clearLocal();
        go(url);
      } },
      { text: "Continue writing" },
    ] });
  }
  // Links anywhere on the page (Close, logo, Feed, Explore, profile, notifications); new tabs and other sites go as usual.
  document.addEventListener("click", (e) => {
    const a = e.target.closest("a[href]");
    if (!a || e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    if (a.target && a.target !== "_self" || a.hasAttribute("download") || a.closest(".cmp-dialog, .cmp-text")) return;
    const url = new URL(a.href, location.href);
    if (url.origin !== location.origin || url.pathname === location.pathname && url.search === location.search && url.hash) return;
    e.preventDefault();
    e.stopImmediatePropagation(); // before htmx
    askLeave(url.href);
  }, true);
  // Back: an extra history entry catches it, then the dialog leaves to where Back was going.
  if (!history.state?.cmp) history.pushState({ cmp: 1 }, "", location.href); // a reload is already on it
  addEventListener("popstate", () => {
    if (asking) return;
    const here = location.href;
    history.pushState({ cmp: 1 }, "", here);
    askLeave("back");
  });
  // ---------- Post, and Save changes when editing ----------
  function readOnly(on) {
    waiting = on;
    $$(".cmp-text", chunksBox).forEach((t) => (t.contentEditable = on ? "false" : "true"));
    $$("input,textarea,select,button", body).forEach((x) => { x.disabled = on; });
    if (trackSel) trackSel.disabled = on;
    if (titleBox) titleBox.readOnly = on;
    toolbar.hidden = on;
    if (!on) refresh();
  }
  $$("[data-post]").forEach((b) => b.addEventListener("click", async (e) => {
    e.preventDefault();
    if (b.disabled) return;
    showError("");
    if (editingPost) {
      b.disabled = true;
      const r = await api("POST", `/p/${D.post_id}/edit`, { content: content() });
      if (r.ok) { dirtyLeave = false; location.href = r.data.post_url; return; }
      b.disabled = false;
      return showError(r.data.error || "Couldn’t save. Try again.");
    }
    if (!draftId) draftId = ulid();
    $$("[data-post]").forEach((x) => (x.disabled = true));
    const ok = await flush();
    if (!ok) { refresh(); return showError("Not saved yet, so not posted. Try again."); }
    const r = await api("POST", `/drafts/${draftId}/post`, { revision });
    if (!r.ok) {
      refresh();
      return showError(r.data.error || "Couldn’t post. Try again.");
    }
    readOnly(true);
    showDone(r.data.post_url);
    announce("Posted.");
  }));

  // Phones: keep the toolbar above the on-screen keyboard.
  const vv = window.visualViewport;
  if (vv) {
    const fit = () => form.style.setProperty("--kb", `${Math.max(0, innerHeight - vv.height - vv.offsetTop)}px`);
    vv.addEventListener("resize", fit);
    vv.addEventListener("scroll", fit);
  }

  // ---------- Start ----------
  const local = (() => { try { return draftId && JSON.parse(localStorage.getItem(LKEY(draftId)) || "null"); } catch { return null; } })();
  const start = local && local.content ? local.content : D.content;
  start.chunks.forEach((c, i) => chunksBox.append(makeChunk(c, local ? [] : (D.html || [])[i])));
  if (!chunks().length) chunksBox.append(makeChunk({}));
  if (titleBox && local) titleBox.value = local.content.title || "";
  fitTitle();
  if (local && trackSel && local.track_id && [...trackSel.options].some((o) => o.value === local.track_id)) trackSel.value = local.track_id;
  const stepSel = $("#cmp-step-sel");
  if (local && stepSel && [...stepSel.options].some((o) => o.value === (local.content.step_id || ""))) stepSel.value = local.content.step_id || "";
  setActive(chunks()[0]);
  lastSaved = local ? "" : snapshot();
  if (local) { revision = local.revision || revision; changed(); save(); }
  if (D.error) announce(D.error);
  if (!editingPost && D.status === "editing" && D.draft_id && !local) setStatus("Draft saved");
  flushOrphans();
  refresh();
  if (!D.draft_id && !editingPost) (titleBox || textOf(chunks()[0])).focus();
})();
