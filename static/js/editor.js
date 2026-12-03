// Composer enhancements. Without this file the form still works through server-side buttons.
(() => {
  const form = document.querySelector(".composer");
  if (!form) return;
  form.classList.add("js");

  // Only the chunk being edited is full strength and shows the toolbar.
  form.addEventListener("focusin", (e) => {
    const chunk = e.target.closest(".chunk");
    if (!chunk) return;
    form.querySelectorAll(".chunk").forEach((c) => c.classList.toggle("active", c === chunk));
  });

  // Phones pin the toolbar to the bottom; lift it above the on-screen keyboard (iOS overlays it).
  const vv = window.visualViewport;
  if (vv) {
    const fit = () => form.style.setProperty("--kb", `${Math.max(0, innerHeight - vv.height - vv.offsetTop)}px`);
    vv.addEventListener("resize", fit);
    vv.addEventListener("scroll", fit);
  }

  form.addEventListener("input", (e) => {
    if (e.target.name !== "chunk") return;
    // Same rule as the server: image links don't count toward the 1,000 characters.
    const n = [...e.target.value.replace(/!\[[^\]]*\]\([^)]*\)/g, "")].length;
    const count = e.target.closest(".chunk").querySelector("[data-count]");
    count.dataset.n = n; // CSS draws the text: changing text here would split native undo into single letters
    count.classList.toggle("over", n > 1000);
  });

  const track = form.querySelector("#track");
  track?.addEventListener("change", () => {
    if (track.value === "new") {
      location.href = "/tracks/new?next=/write";
      return;
    }
    const topic = track.selectedOptions[0].dataset.topic;
    form.querySelector("[data-topic-label]").textContent = topic ? `Topic: ${topic}` : "";
  });

  // Write / Preview tabs: Preview fetches via htmx, Write just switches back.
  const show = (tab) => {
    form.querySelectorAll("[data-pane]").forEach((p) => (p.hidden = p.dataset.pane !== tab));
    form.querySelectorAll("[data-tab]").forEach((b) => b.setAttribute("aria-selected", b.dataset.tab === tab));
  };
  form.querySelector('[data-tab="write"]').addEventListener("click", (e) => {
    e.preventDefault();
    show("write");
  });
  document.body.addEventListener("htmx:afterSwap", (e) => {
    if (e.target.id === "preview") show("preview");
  });

  // Toolbar: wrap the selection or insert a snippet. Users never need to know it's Markdown.
  const ops = {
    bold: ["**", "**", "bold text"],
    italic: ["_", "_", "italic text"],
    code: ["`", "`", "code"],
    codeblock: ["\n```\n", "\n```\n", "code"],
    math: ["$", "$", "x^2"],
    quote: ["\n> ", "\n>\n> — Source\n", "Quote"],
    link: ["[", "](https://)", "link text"],
    list: ["\n- ", "\n- \n", "item"],
  };
  // execCommand keeps Ctrl+Z working; setRangeText bypasses the undo history.
  const insert = (ta, text, s, e) => {
    ta.focus();
    ta.setSelectionRange(s, e);
    if (document.execCommand("insertText", false, text)) return; // fires input itself
    ta.setRangeText(text, s, e, "end");
    ta.dispatchEvent(new Event("input", { bubbles: true }));
  };
  const apply = (ta, op) => {
    const [before, after, sample] = ops[op];
    const { selectionStart: s, selectionEnd: e, value } = ta;
    const picked = value.slice(s, e) || sample;
    insert(ta, before + picked + after, s, e);
    ta.setSelectionRange(s + before.length, s + before.length + picked.length);
  };
  // Images upload right away; the chunk gets ![description](url) with the description selected to edit.
  const picker = document.querySelector("[data-image-input]");
  let target = null;
  const csrf = JSON.parse(document.body.getAttribute("hx-headers") || "{}")["X-CSRF-Token"];
  picker.addEventListener("change", async () => {
    const file = picker.files[0];
    picker.value = "";
    if (!file || !target) return;
    const body = new FormData();
    body.append("image", file);
    const res = await fetch("/uploads", { method: "POST", body, headers: { "X-CSRF-Token": csrf } });
    const data = await res.json().catch(() => ({ error: "Upload failed. Try again." }));
    if (!res.ok) {
      alert(data.error);
      return;
    }
    const alt = "Describe the image";
    const { selectionStart: s } = target;
    insert(target, `\n![${alt}](${data.URL})\n`, s, target.selectionEnd);
    target.setSelectionRange(s + 3, s + 3 + alt.length);
  });

  // Add / move / delete chunks in place, so typing, focus and undo history survive.
  const list = form.querySelector(".composer-chunks");
  const MAX = 10; // posts.MaxChunks
  const renumber = () => {
    const chunks = [...list.querySelectorAll(".chunk")];
    const n = chunks.length;
    chunks.forEach((c, i) => {
      const ta = c.querySelector("textarea");
      ta.id = `chunk-${i}`;
      ta.placeholder = i === 0 ? "What did you learn?" : "Add more: the detail, the source, or the mistake";
      const label = c.querySelector("label");
      label.htmlFor = ta.id;
      label.textContent = `Chunk ${i + 1}`;
      c.querySelector(".thread-line").hidden = i === n - 1;
      const btn = (op) => c.querySelector(`[data-op="${op}"]`);
      ["up", "down", "del"].forEach((op) => {
        btn(op).hidden = n === 1;
        btn(op).value = `${op}-${i}`;
      });
      btn("up").disabled = i === 0;
      btn("down").disabled = i === n - 1;
      btn("up").setAttribute("aria-label", `Move chunk ${i + 1} up`);
      btn("down").setAttribute("aria-label", `Move chunk ${i + 1} down`);
      btn("del").setAttribute("aria-label", `Delete chunk ${i + 1}`);
      btn("add").hidden = i !== n - 1 || n >= MAX;
    });
  };
  const chunkOp = (btn) => {
    const chunk = btn.closest(".chunk");
    const op = btn.dataset.op;
    let focus = chunk.querySelector("textarea");
    if (op === "add") {
      const fresh = chunk.cloneNode(true);
      const ta = fresh.querySelector("textarea");
      ta.value = "";
      ta.rows = 4;
      fresh.querySelector("[data-count]").dataset.n = 0;
      fresh.querySelector("[data-count]").classList.remove("over");
      chunk.after(fresh);
      focus = ta;
    } else if (op === "up") chunk.previousElementSibling?.before(chunk);
    else if (op === "down") chunk.nextElementSibling?.after(chunk);
    else if (op === "del") {
      const ta = focus;
      if (ta.value.trim() && !confirm("Delete this chunk?")) return;
      focus = (chunk.previousElementSibling || chunk.nextElementSibling).querySelector("textarea");
      chunk.remove();
    }
    renumber();
    focus.focus();
  };

  form.addEventListener("click", (e) => {
    const op = e.target.closest("[data-op]");
    if (op) {
      e.preventDefault();
      chunkOp(op);
      return;
    }
    const btn = e.target.closest("[data-md]");
    if (!btn) return;
    const ta = btn.closest(".chunk").querySelector("textarea");
    if (btn.dataset.md === "image") {
      target = ta;
      picker.click();
      return;
    }
    apply(ta, btn.dataset.md);
  });
  form.addEventListener("keydown", (e) => {
    if (e.target.name !== "chunk" || !(e.ctrlKey || e.metaKey)) return;
    const op = { b: "bold", i: "italic", k: "link" }[e.key.toLowerCase()];
    if (op) {
      e.preventDefault();
      apply(e.target, op);
    }
  });
})();
