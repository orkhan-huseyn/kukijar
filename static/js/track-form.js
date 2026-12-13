// New track: the link follows the title, topics become chips with suggestions, and the preview updates live.
// Start a read uses the topic chips only: it has no slug, description or preview.
(() => {
  const form = document.querySelector("[data-topicbox]")?.closest("form");
  if (!form) return;
  const { title, slug, description, topics: hidden } = form.elements;
  const q = document.getElementById("topic-q");
  const box = form.querySelector("[data-topicbox]");
  const sugg = form.querySelector("[data-sugg]");
  const suggLabel = form.querySelector("[data-sugg-label]");
  const help = document.getElementById("topic-help");
  const helpText = help.textContent;
  const pv = (k) => document.querySelector(`[data-pv-${k}]`) || document.createElement("span");
  const known = JSON.parse(document.getElementById("known-topics")?.textContent || "null") || [];
  const el = (tag, cls, text) => Object.assign(document.createElement(tag), cls ? { className: cls } : {}, text ? { textContent: text } : {});
  const plus = '<svg aria-hidden="true" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M12 5v14M5 12h14"></path></svg>';
  const cross = '<svg aria-hidden="true" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M6 6l12 12M18 6L6 18"></path></svg>';

  if (slug) {
  // Same rule as tracks.Slugify on the server.
  const slugify = (s) => s.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 60).replace(/-+$/, "");
  const check = () => slug.dispatchEvent(new Event("input", { bubbles: true }));
  let fromTitle = slugify(title.value);

  title.addEventListener("input", () => {
    const next = slugify(title.value);
    if (!slug.readOnly && slug.value === fromTitle && next !== fromTitle) { slug.value = next; check(); }
    fromTitle = next;
    const t = title.value.trim();
    pv("title").textContent = t || "Your track’s name";
    pv("title").classList.toggle("is-empty", !t);
  });
  slug.addEventListener("input", () => {
    const v = slug.value.toLowerCase().replace(/\s+/g, "-");
    if (v !== slug.value) slug.value = v;
  });
  if (!slug.value && fromTitle) { slug.value = fromTitle; check(); }

  description.addEventListener("input", () => {
    form.querySelector("[data-count]").textContent = `${[...description.value].length}/200`;
    pv("desc").textContent = description.value.trim();
    pv("desc").hidden = !description.value.trim();
  });
  }

  let chosen = hidden.value.split(",").map((t) => t.trim()).filter(Boolean);
  const add = (name) => {
    name = name.replace(/,/g, " ").trim().replace(/\s+/g, " ");
    if (name && chosen.length < 3 && !chosen.some((t) => t.toLowerCase() === name.toLowerCase())) chosen.push(name);
    q.value = "";
    render();
    q.hidden || q.focus();
  };

  function render() {
    hidden.value = chosen.join(",");
    box.querySelectorAll(".nt-chip").forEach((c) => c.remove());
    pv("topics").replaceChildren();
    for (const t of chosen) {
      const chip = el("span", "nt-chip", t);
      const x = el("button", "nt-chip-x");
      x.type = "button";
      x.setAttribute("aria-label", `Remove topic ${t}`);
      x.innerHTML = cross;
      x.addEventListener("click", () => { chosen = chosen.filter((n) => n !== t); render(); q.focus(); });
      chip.append(x);
      box.insertBefore(chip, q);
      pv("topics").append(Object.assign(el("span", "topic-chip", t), { title: t }));
    }
    const full = chosen.length >= 3;
    q.hidden = full;
    const phone = matchMedia("(max-width: 760px)").matches;
    q.placeholder = chosen.length ? (phone ? "Add another" : "Add another topic") : (phone ? "Search topics" : "Search topics, e.g. Paleography");

    const query = q.value.trim().replace(/\s+/g, " ");
    const ql = query.toLowerCase();
    let list = [];
    if (!full) {
      list = known
        .filter((k) => !chosen.includes(k.Name) && (!ql || k.Name.toLowerCase().includes(ql)))
        .slice(0, ql ? 4 : 3)
        .map((k) => ({ name: k.Name, meta: `${k.Learners} learning` }));
      const exact = [...known.map((k) => k.Name), ...chosen].some((n) => n.toLowerCase() === ql);
      if (ql.length >= 2 && !exact) list.push({ name: query, label: `Add “${query}” as a new topic`, short: `New topic “${query}”`, meta: "new topic" });
    }
    sugg.querySelectorAll("button").forEach((b) => b.remove());
    for (const s of list) {
      const b = el("button", "nt-sugg-btn");
      b.type = "button";
      b.innerHTML = plus;
      const text = el("span", "nt-sugg-text");
      if (s.label) text.append(el("span", "d-only", s.label), el("span", "m-only", s.short));
      else text.textContent = s.name;
      b.append(text, el("span", "nt-sugg-meta d-only", s.meta));
      b.addEventListener("click", () => add(s.name));
      sugg.append(b);
    }
    sugg.hidden = !list.length;
    suggLabel.textContent = ql ? "Matching topics" : "Suggested";
    if (!help.classList.contains("form-error")) {
      help.textContent = full
        ? "That’s 3, the most a track can have. Remove one to pick another."
        : helpText;
    }
  }

  q.addEventListener("input", render);
  q.addEventListener("keydown", (e) => {
    if ((e.key === "Enter" || e.key === ",") && q.value.trim()) { e.preventDefault(); add(q.value); }
    else if (e.key === "Enter") e.preventDefault();
    else if (e.key === "Backspace" && !q.value && chosen.length) { chosen.pop(); render(); }
  });
  // A topic typed but not picked still counts.
  form.addEventListener("submit", () => { if (q.value.trim()) add(q.value); });
  render();
})();
