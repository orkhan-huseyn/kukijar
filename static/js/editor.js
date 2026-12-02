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
    const n = [...e.target.value].length;
    e.target.closest(".chunk").querySelector("[data-count]").textContent = `${n}/1000`;
  });

  const track = form.querySelector("#track");
  track.addEventListener("change", () => {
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
  form.addEventListener("click", (e) => {
    const btn = e.target.closest("[data-md]");
    if (btn) apply(btn.closest(".chunk").querySelector("textarea"), btn.dataset.md);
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
