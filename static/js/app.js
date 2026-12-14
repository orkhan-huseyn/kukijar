// Small progressive enhancements; every page works without this file.

// The daily kuki allowance resets at the viewer's midnight; without this cookie it's UTC's.
try {
  const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
  if (tz) document.cookie = `tz=${tz}; path=/; max-age=31536000; samesite=lax`;
} catch {}

// Cookie notice: shown until the reader clicks "OK, got it" once in this browser.
try {
  const notice = document.querySelector(".cookies");
  if (notice && !localStorage.getItem("kk-cookies-ok")) notice.hidden = false;
} catch {}
document.addEventListener("click", (e) => {
  if (!e.target.closest("[data-cookies-ok]")) return;
  e.target.closest(".cookies").hidden = true;
  try { localStorage.setItem("kk-cookies-ok", "1"); } catch {}
});

// Welcome page: live preview of name, handle and color.
document.addEventListener("input", (e) => {
  const form = e.target.closest(".welcome");
  if (!form) return;
  const set = (k, v) => form.querySelector(`[data-preview="${k}"]`).textContent = v;
  if (e.target.name === "display_name") {
    const words = e.target.value.trim().split(/\s+/).filter(Boolean);
    set("name", e.target.value);
    set("initials", words.slice(0, 2).map((w) => w[0].toUpperCase()).join("") || "?");
  }
  if (e.target.name === "handle") set("handle", "@" + e.target.value.replace(/^@/, "").toLowerCase());
  if (e.target.name === "color") form.querySelector('[data-preview="initials"]').className = "avatar avatar-lg c-" + e.target.value;
});

// Post content: copy buttons on code blocks, KaTeX math and the share menu, on load and after htmx swaps.
function enhance(root) {
  // Copy link and the phone's share sheet need JS, so they appear only where they work.
  root.querySelectorAll("[data-copy]").forEach((b) => (b.hidden = !navigator.clipboard));
  root.querySelectorAll("[data-native-share]").forEach((b) => (b.hidden = !navigator.share));
  root.querySelectorAll(".code:not([data-ready])").forEach((block) => {
    block.dataset.ready = "1";
    // Code without a language in kukis posted before the fix was saved without <pre><code>.
    if (!block.querySelector("pre")) {
      const pre = document.createElement("pre");
      const code = pre.appendChild(document.createElement("code"));
      code.append(...block.childNodes);
      block.append(pre);
    }
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "copy";
    btn.textContent = "copy";
    btn.setAttribute("aria-label", "Copy code");
    btn.addEventListener("click", async () => {
      await navigator.clipboard.writeText(block.querySelector("pre").innerText);
      btn.textContent = "copied";
      setTimeout(() => (btn.textContent = "copy"), 1500);
    });
    block.appendChild(btn);
  });
  if (window.renderMathInElement) {
    renderMathInElement(root, {
      delimiters: [{ left: "\\[", right: "\\]", display: true }, { left: "\\(", right: "\\)", display: false }],
      output: "htmlAndMathml",
      throwOnError: false,
    });
  }
  // A diagram that can't be drawn stays as its source, readable like code.
  root.querySelectorAll('.code[data-lang="mermaid"]:not([data-drawn])').forEach((block) => {
    block.dataset.drawn = "1";
    drawDiagram(block.querySelector("pre").textContent).then((svg) => block.replaceWith(svg), () => {});
  });
}

// Diagrams are Mermaid source. Mermaid is big, so it loads the first time a page draws one.
const mermaidURL = document.currentScript.src.replace("/js/app.js", "/mermaid/mermaid.min.js");
let mermaidLoad = null, diagramN = 0;
// drawDiagram resolves to a figure holding the drawing, or rejects with { line } (1-based, when Mermaid says).
window.drawDiagram = async (src) => {
  mermaidLoad ||= new Promise((ok, fail) => {
    const s = document.createElement("script");
    s.src = mermaidURL;
    s.onload = ok;
    s.onerror = () => { mermaidLoad = null; fail({}); };
    document.head.append(s);
  });
  await mermaidLoad;
  const css = getComputedStyle(document.documentElement), v = (k) => css.getPropertyValue(k).trim();
  mermaid.initialize({ startOnLoad: false, securityLevel: "strict", suppressErrorRendering: true, theme: "base", fontFamily: v("--sans"),
    themeVariables: { background: v("--bg-card"), primaryColor: v("--bg-card"), primaryBorderColor: v("--border-dashed"), primaryTextColor: v("--text"),
      secondaryColor: v("--bg-soft"), tertiaryColor: v("--bg-subtle"), lineColor: v("--text-faint"), textColor: v("--text"),
      edgeLabelBackground: v("--bg-card"), fontSize: "13px" } });
  // "A --> B" alone is a flowchart, as the composer's placeholder promises.
  let head = 0;
  try { mermaid.detectType(src); } catch { src = "flowchart TD\n" + src; head = 1; }
  let svg;
  try { ({ svg } = await mermaid.render("kd" + ++diagramN, src)); } catch (e) {
    const line = e?.hash?.loc?.first_line ?? +(/line (\d+)/i.exec(e?.message || "")?.[1] || 0);
    throw { line: line > head ? line - head : 0 };
  }
  const fig = document.createElement("figure");
  fig.className = "diagram";
  fig.innerHTML = svg; // securityLevel "strict" has Mermaid sanitize labels
  const labels = [...new Set([...fig.querySelectorAll(".nodeLabel, .edgeLabel")].map((n) => n.textContent.trim()).filter(Boolean))];
  fig.setAttribute("role", "img");
  fig.setAttribute("aria-label", labels.length ? "Diagram: " + labels.join(", ") : "Diagram");
  return fig;
};
document.addEventListener("DOMContentLoaded", () => enhance(document.body));
document.addEventListener("htmx:afterSwap", (e) => enhance(e.target));

// Reaction tray: Slop asks for a reason first; Esc closes the tray and returns focus.
document.addEventListener("click", (e) => {
  const slop = e.target.closest("[data-slop]");
  if (!slop || slop.value === "remove") return;
  e.preventDefault();
  const row = slop.closest("form").querySelector("[data-slop-reason]");
  row.hidden = false;
  row.querySelector("input").focus();
});
function closeTray(tray) {
  if (!tray.open || tray.classList.contains("closing")) return;
  const done = () => { tray.classList.remove("closing"); tray.open = false; };
  if (matchMedia("(prefers-reduced-motion: reduce)").matches) return done();
  tray.classList.add("closing");
  tray.querySelector(".tray").addEventListener("animationend", done, { once: true });
}
document.addEventListener("keydown", (e) => {
  const tray = e.key === "Escape" && e.target.closest("details.react[open]");
  if (!tray) return;
  closeTray(tray);
  tray.querySelector("summary").focus();
});
// Click outside a tray closes it; clicking its own button again closes it with the same animation.
document.addEventListener("click", (e) => {
  document.querySelectorAll("details.react[open]").forEach((tray) => {
    const own = tray.contains(e.target);
    if (own && !e.target.closest("summary")) return;
    if (own) e.preventDefault();
    closeTray(tray);
  });
});
document.addEventListener("keydown", (e) => {
  if (e.key !== "Enter" || e.target.name !== "reason") return;
  e.preventDefault(); // implicit submit would pick the tray's first button
  e.target.closest("[data-slop-reason]").querySelector("button").click();
});

// Follow picker, share and status menus: click outside (or the sheet backdrop) or Esc closes them.
const popovers = "details.follow-picker[open], details.share[open], details.status-menu[open], details.notes-sheet[open], details.followers[open], details.reactors[open]";
document.addEventListener("click", (e) => {
  document.querySelectorAll(popovers).forEach((d) => {
    if (!d.contains(e.target) || e.target.closest(".sheet-backdrop")) d.open = false;
  });
  // Notification settings "Done" and the followers list's close links: without JS they reload the
  // page, which closes the sheet too.
  const done = e.target.closest(".notes-done, .sheet-close");
  if (done) {
    e.preventDefault();
    done.closest("details").open = false;
  }
});
document.addEventListener("keydown", (e) => {
  const d = e.key === "Escape" && e.target.closest(popovers);
  if (!d) return;
  d.open = false;
  d.querySelector("summary").focus();
});

// Edit profile: live preview of name, color and photo, plus Cancel and the unsaved-changes state.
// Without JS the form still posts everything, photo included.
(() => {
  const form = document.querySelector("[data-profile-form]");
  if (!form) return;
  const $ = (sel) => form.querySelector(sel);
  const avatars = form.querySelectorAll("[data-preview-avatar]");
  const photoInput = $("[data-photo-input]");
  const remove = $("[data-remove-photo]");
  const help = form.querySelector("#photo-help");
  const saved = [...avatars].map((a) => a.innerHTML); // server-rendered state, for Cancel
  const initial = new URLSearchParams(new FormData(form)).toString();
  const savedLabel = $("[data-upload-label]").textContent;
  const hadPhoto = !!avatars[0].querySelector("img");
  let objectURL = "";

  const initials = (name) => name.split(" ").filter(Boolean).slice(0, 2).map((w) => w[0].toUpperCase()).join("") || "?";
  const setHelp = (text, error) => { help.textContent = text; help.className = error ? "form-error" : "hint"; };

  function render() {
    const name = form.elements.display_name.value.trim().replace(/\s+/g, " ");
    const color = form.elements.color.value;
    const picked = photoInput.files[0];
    const photo = picked ? objectURL : (hadPhoto && !(remove && remove.checked));
    avatars.forEach((a, i) => {
      a.className = a.className.replace(/c-\w+/, "c-" + color);
      if (picked) a.innerHTML = `<img src="${objectURL}" alt="" width="400" height="400">`;
      else if (photo) a.innerHTML = saved[i];
      else a.textContent = initials(name);
    });
    $("[data-preview-name]").textContent = name || "Your name";
    $("[data-color-name]").textContent = color[0].toUpperCase() + color.slice(1);
    const colorHelp = $("[data-color-help]");
    if (colorHelp) colorHelp.textContent = form.dataset[photo ? "helpColorOn" : "helpColor"];
    $("[data-upload-label]").textContent = photo ? "Change photo" : savedLabel;

    const dirty = form.hasAttribute("data-unsaved") || !!picked || new URLSearchParams(new FormData(form)).toString().replace(/&?photo=[^&]*/, "") !== initial.replace(/&?photo=[^&]*/, "");
    $("[data-cancel]").hidden = !dirty;
    $("[data-save]").disabled = !dirty || !name;
    const status = $("[data-form-status]");
    if (dirty) { status.textContent = "You have unsaved changes"; status.className = "muted"; }
    else if (status.className === "muted") status.textContent = "";
  }

  photoInput.addEventListener("change", () => {
    const file = photoInput.files[0];
    if (objectURL) URL.revokeObjectURL(objectURL);
    objectURL = "";
    if (file && !/^image\/(jpeg|png|webp)$/.test(file.type)) {
      photoInput.value = "";
      setHelp("That file type isn’t supported. Use a JPEG, PNG or WebP image.", true);
    } else if (file && file.size > 5 * 1024 * 1024) {
      photoInput.value = "";
      setHelp("That image is over 5 MB. Try a smaller one.", true);
    } else if (file) {
      objectURL = URL.createObjectURL(file);
      if (remove) remove.checked = false;
      setHelp(form.dataset.helpPhotoOn, false);
    }
    render();
  });
  if (remove) remove.addEventListener("change", () => {
    setHelp(form.dataset[remove.checked ? "helpPhoto" : "helpPhotoOn"], false);
    render();
  });
  form.addEventListener("input", (e) => { if (e.target !== photoInput) render(); });
  form.addEventListener("reset", () => setTimeout(() => {
    if (objectURL) URL.revokeObjectURL(objectURL);
    objectURL = "";
    setHelp(form.dataset[hadPhoto ? "helpPhotoOn" : "helpPhoto"], false);
    render();
  }));
  render();
})();

// Appearance: a pick applies at once and saves in the background; without JS, Save posts the form.
(() => {
  const form = document.querySelector("[data-appearance]");
  if (!form) return;
  form.querySelector("[data-theme-save]").hidden = true;
  const help = form.querySelector("[data-theme-help]");
  const status = form.querySelector("[data-theme-status]");
  const csrf = JSON.parse(document.body.getAttribute("hx-headers") || "{}")["X-CSRF-Token"];
  form.addEventListener("change", async (e) => {
    const v = e.target.value;
    const h = document.documentElement;
    h.dataset.pick = v;
    h.dataset.theme = v === "system" ? (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light") : v;
    help.textContent = v === "system" ? form.dataset.help : form.dataset.helpOn;
    status.textContent = "";
    try {
      const res = await fetch(form.action, { method: "POST", body: new URLSearchParams(new FormData(form)), headers: { "X-CSRF-Token": csrf, "HX-Request": "true" }, redirect: "manual" });
      if (!res.ok) throw new Error(res.status);
      status.textContent = "✓ " + e.target.dataset.savedMsg;
    } catch { form.submit(); }
  });
})();

// Saved tab: unsaving leaves "Removed from saved · Undo" until the next page load.
document.addEventListener("submit", async (e) => {
  const form = e.target.closest("form[data-unsave]");
  if (!form) return;
  e.preventDefault();
  const card = form.closest("article");
  const csrf = JSON.parse(document.body.getAttribute("hx-headers") || "{}")["X-CSRF-Token"];
  const send = (on) => {
    const body = new URLSearchParams(new FormData(form));
    body.set("on", on);
    // HX-Request gets a 200 partial on success; a sign-in redirect or CSRF error counts as failure.
    return fetch(form.action, { method: "POST", body, headers: { "X-CSRF-Token": csrf, "HX-Request": "true" }, redirect: "manual" })
      .then((res) => { if (!res.ok) throw new Error(res.status); });
  };
  try { await send("0"); } catch { return form.submit(); }
  const row = document.createElement("div");
  row.className = "removed-row";
  row.setAttribute("role", "status");
  const text = document.createElement("span");
  text.textContent = "Removed from saved";
  const undo = document.createElement("button");
  undo.type = "button";
  undo.className = "link-btn";
  undo.textContent = "Undo";
  undo.addEventListener("click", async () => {
    try { await send("1"); } catch { text.textContent = "Couldn’t undo. Reload and save it again."; return; }
    row.remove();
    card.hidden = false;
    card.querySelector("button[aria-pressed]").focus();
  });
  row.append(text, undo);
  card.hidden = true;
  card.after(row);
  undo.focus();
});

// Signing out removes this browser's unsaved draft copies (editor.js keeps them per user).
document.addEventListener("submit", (e) => {
  if (!e.target.matches('form[action="/logout"]')) return;
  try { Object.keys(localStorage).filter((k) => k.startsWith("kk-draft:")).forEach((k) => localStorage.removeItem(k)); } catch { /* ignore */ }
});

// Drafts tab: deleting leaves "Draft deleted · Undo" in the card's place. Without JS the page reloads with the same.
document.addEventListener("submit", async (e) => {
  const form = e.target.closest("form[data-trash-draft]");
  if (!form) return;
  e.preventDefault();
  const row = form.closest(".draft-card");
  const csrf = JSON.parse(document.body.getAttribute("hx-headers") || "{}")["X-CSRF-Token"];
  const send = (url) => fetch(url, { method: "POST", headers: { "X-CSRF-Token": csrf, Accept: "application/json" } })
    .then((res) => { if (!res.ok) throw new Error(res.status); });
  const base = form.action.replace(/\/trash$/, "");
  try { await send(base + "/trash"); } catch { return form.submit(); }
  const gone = document.createElement("div");
  gone.className = "pcard pcard-gone";
  const text = document.createElement("span");
  text.setAttribute("role", "status");
  text.textContent = "Draft deleted";
  const undo = document.createElement("button");
  undo.type = "button";
  undo.className = "link-btn";
  undo.textContent = "Undo";
  undo.addEventListener("click", async () => {
    try { await send(base + "/restore"); } catch { text.textContent = "Couldn’t undo. Reload and try again."; return; }
    gone.remove();
    row.hidden = false;
    row.querySelector(".card-link").focus();
  });
  gone.append(text, undo);
  row.hidden = true;
  row.after(gone);
  undo.focus();
});

// Welcome: Shuffle picks another color at random. Hidden without JS.
document.querySelectorAll("[data-shuffle]").forEach((b) => (b.hidden = false));
document.addEventListener("click", (e) => {
  const button = e.target.closest("[data-shuffle]");
  if (!button) return;
  const others = [...button.closest("fieldset").querySelectorAll('input[name="color"]:not(:checked)')];
  const pick = others[Math.floor(Math.random() * others.length)];
  pick.checked = true;
  pick.dispatchEvent(new Event("input", { bubbles: true }));
});

// Share menu: Copy link and the phone's share sheet (shown by enhance).
document.addEventListener("click", async (e) => {
  const menu = e.target.closest("details.share");
  const item = menu && e.target.closest(".share-opt");
  if (!item) return;
  if (item.matches("[data-copy]")) {
    try {
      await navigator.clipboard.writeText(item.dataset.copy);
      toast("Link copied");
    } catch {
      toast("Couldn’t copy. Copy the address from the address bar instead.");
    }
  } else if (item.matches("[data-native-share]")) {
    try { await navigator.share({ url: item.dataset.nativeShare }); } catch {} // closing the sheet throws
  }
  menu.open = false;
  menu.querySelector("summary").focus();
});

// Delete kuki: the ⋯ menu's Delete opens a dialog; without JS the link goes to a page that asks.
document.addEventListener("click", (e) => {
  const link = e.target.closest("[data-delete-kuki]");
  const dlg = document.getElementById("kuki-delete-dlg");
  if (!link || !dlg) return;
  e.preventDefault();
  const cancel = dlg.querySelector("[data-cancel]");
  cancel.onclick = (ev) => { ev.preventDefault(); dlg.close(); };
  dlg.onclick = (ev) => { // a click on the backdrop, outside the box
    const r = dlg.getBoundingClientRect();
    if (ev.target === dlg && (ev.clientX < r.left || ev.clientX > r.right || ev.clientY < r.top || ev.clientY > r.bottom)) dlg.close();
  };
  dlg.onclose = () => link.closest("details").querySelector("summary").focus();
  dlg.showModal();
  cancel.focus();
});

// toast is a short status message at the bottom of the screen, like X's "Copied to clipboard".
function toast(message) {
  document.querySelector(".toast")?.remove();
  const t = document.createElement("div");
  t.className = "toast";
  t.setAttribute("role", "status");
  t.textContent = message;
  document.body.append(t);
  setTimeout(() => t.remove(), 2500);
}

// Copy buttons outside the share menu (invite links). Hidden without the clipboard API; the link stays selectable.
document.querySelectorAll("[data-copy-text]").forEach((b) => (b.hidden = !navigator.clipboard));
document.addEventListener("click", async (e) => {
  const b = e.target.closest("[data-copy-text]");
  if (!b) return;
  try {
    await navigator.clipboard.writeText(b.dataset.copyText);
    toast("Link copied");
  } catch {
    toast("Couldn’t copy. Select the link and copy it instead.");
  }
});

// Phone "Share link": the share sheet where there is one, else copy.
document.addEventListener("click", async (e) => {
  const b = e.target.closest("[data-share-link]");
  if (!b) return;
  const url = b.dataset.shareLink;
  if (navigator.share) {
    try { await navigator.share({ url }); } catch {} // closing the sheet throws
    return;
  }
  try {
    await navigator.clipboard.writeText(url);
    b.textContent = "✓ Link copied";
  } catch {
    toast("Couldn’t copy. Select the link and copy it instead.");
  }
});

// Followers list (track owner only): search as you type, filter chips and "Show more", all over the
// rows already on the page. Shows 20 matching rows at a time.
document.querySelectorAll("details.followers").forEach((d) => {
  const rows = [...d.querySelectorAll(".fl-row")];
  const q = d.querySelector("[data-fl-q]");
  const more = d.querySelector("[data-fl-more]");
  const none = d.querySelector("[data-fl-none]");
  const chips = d.querySelectorAll("[data-fl-scope]");
  let scope = "", shown = 20, timer;
  const render = () => {
    const term = q.value.trim().toLowerCase();
    const hits = rows.filter((r) => (!scope || (r.dataset.all === "true") === (scope === "all")) && (!term || r.dataset.q.includes(term)));
    rows.forEach((r) => { r.hidden = true; });
    hits.slice(0, shown).forEach((r) => { r.hidden = false; });
    more.hidden = hits.length <= shown;
    if (none) {
      none.hidden = hits.length > 0;
      none.textContent = term ? `No followers match “${q.value.trim()}”.` : "No followers here.";
    }
  };
  q.addEventListener("input", () => { clearTimeout(timer); timer = setTimeout(() => { shown = 20; render(); }, 200); });
  q.addEventListener("keydown", (e) => { if (e.key === "Enter") e.preventDefault(); });
  chips.forEach((c) => c.addEventListener("click", () => {
    scope = c.dataset.flScope;
    chips.forEach((x) => x.setAttribute("aria-pressed", String(x === c)));
    shown = 20;
    render();
  }));
  more.addEventListener("click", () => { shown += 20; render(); });
  render();
});

// Who reacted (kuki author only): the tabs filter the rows already on the page.
// Delegated, so cards the feed loads while scrolling work too.
document.addEventListener("click", (e) => {
  const t = e.target.closest("details.reactors [data-rx-kind]");
  if (!t) return;
  const d = t.closest("details.reactors");
  d.querySelectorAll("[data-rx-kind]").forEach((x) => x.setAttribute("aria-selected", String(x === t)));
  d.querySelectorAll("[data-rx]").forEach((r) => { r.hidden = !!t.dataset.rxKind && r.dataset.rx !== t.dataset.rxKind; });
});

// Roadmap: a #step-N link opens that step. The current step is open without this.
(() => {
  const open = () => {
    const d = location.hash.startsWith("#step-") && document.getElementById(location.hash.slice(1));
    if (d instanceof HTMLDetailsElement) d.open = true;
  };
  open();
  addEventListener("hashchange", open);
})();

// Roadmap checks swap the whole steps list: keep the same steps open and focus on the same checkbox.
let roadmapState = null;
document.addEventListener("htmx:beforeSwap", (e) => {
  if (e.detail.target.id !== "roadmap") return;
  roadmapState = { open: [...e.detail.target.querySelectorAll("details[open]")].map((d) => d.id), focus: document.activeElement?.id };
});
document.addEventListener("htmx:afterSettle", () => {
  const list = document.getElementById("roadmap");
  if (!roadmapState || !list) return;
  list.querySelectorAll("details").forEach((d) => (d.open = roadmapState.open.includes(d.id)));
  if (roadmapState.focus) document.getElementById(roadmapState.focus)?.focus();
  roadmapState = null;
});

// Book clubs: a link with data-dialog opens that <dialog>; without JS it goes to a page that asks.
// Its other data-* values fill the dialog's [data-slot] spans, and its href becomes the form's target.
// A dialog with data-show opens itself as a modal: the join link, or the join form back with an error.
// The server also marks it open, so the form shows without JavaScript.
document.addEventListener("click", (e) => {
  const cancel = e.target.closest("dialog [data-cancel]");
  if (cancel) {
    e.preventDefault();
    cancel.closest("dialog").close();
    return;
  }
  const link = e.target.closest("[data-dialog]");
  const dlg = link && document.getElementById(link.dataset.dialog);
  if (!dlg) return;
  e.preventDefault();
  for (const [k, v] of Object.entries(link.dataset)) {
    dlg.querySelectorAll(`[data-slot="${k}"]`).forEach((el) => (el.textContent = v));
  }
  const form = dlg.querySelector("[data-slot-action]");
  if (form) {
    form.action = link.href;
    form.setAttribute("hx-post", link.href);
    htmx.process(form);
  }
  dlg.onclose = () => link.isConnected && link.focus();
  dlg.showModal();
});
function showDialogs() {
  document.querySelectorAll("dialog[data-show]").forEach((d) => {
    if (d.matches(":modal")) return;
    d.close();
    d.showModal();
  });
}
showDialogs();
document.addEventListener("htmx:afterSettle", showDialogs);
