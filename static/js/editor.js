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

  form.addEventListener("input", (e) => {
    if (e.target.name !== "chunk") return;
    // Same rule as the server: image links don't count toward the 1,000 characters.
    const n = [...e.target.value.replace(/!\[[^\]]*\]\([^)]*\)/g, "")].length;
    const count = e.target.closest(".chunk").querySelector("[data-count]");
    count.textContent = `${n}/1000`;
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
  const apply = (ta, op) => {
    const [before, after, sample] = ops[op];
    const { selectionStart: s, selectionEnd: e, value } = ta;
    const picked = value.slice(s, e) || sample;
    ta.setRangeText(before + picked + after, s, e, "end");
    ta.setSelectionRange(s + before.length, s + before.length + picked.length);
    ta.focus();
    ta.dispatchEvent(new Event("input", { bubbles: true }));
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
    target.setRangeText(`\n![${alt}](${data.URL})\n`, s, target.selectionEnd, "end");
    target.setSelectionRange(s + 3, s + 3 + alt.length);
    target.focus();
    target.dispatchEvent(new Event("input", { bubbles: true }));
  });

  form.addEventListener("click", (e) => {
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
