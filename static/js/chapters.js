// Book club chapter rows (host tools and Start a read). The page works as a plain form; this adds Add,
// Delete, drag and arrow-key reorder, and keeps the numbers, dates and counter right. Open chapters
// (.is-open) stay where they are. Rows post as parallel id/title fields, in page order.
(() => {
  const form = document.querySelector("[data-chapters]");
  if (!form) return;
  const rows = form.querySelector("[data-rows]");
  const tpl = document.getElementById("bc-row-tpl");
  const addBtn = form.querySelector("[data-add]");
  const MAX = 40;
  const months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
  const all = () => [...rows.children];
  const movable = (li) => li && !li.classList.contains("is-open");

  form.classList.add("js");
  form.querySelectorAll("[data-handle], [data-del]").forEach((b) => (b.hidden = false));
  if (addBtn) addBtn.hidden = false;
  // The empty row is for browsers without JavaScript; Add makes rows here.
  all().forEach((li) => { if (!li.querySelector("[name=id]").value && !li.querySelector("[name=title]").value) li.remove(); });

  // The schedule comes from the form (host tools) or from its fields (Start a read).
  function schedule() {
    const start = form.dataset.start || form.querySelector("[name=starts_on]")?.value;
    const pace = Number(form.dataset.pace || form.querySelector("[name=pace_days]:checked")?.value || 7);
    return { start: start ? new Date(start + "T00:00:00Z") : null, pace };
  }
  const opens = (s, n) => new Date(s.start.getTime() + (n - 1) * s.pace * 86400000);
  const fmt = (d) => `${months[d.getUTCMonth()]} ${d.getUTCDate()}`;

  function renumber() {
    const list = all(), s = schedule();
    list.forEach((li, i) => {
      const n = i + 1, name = li.querySelector("[name=title]").value.trim() || "untitled";
      li.querySelector("[data-n]").textContent = n;
      li.querySelector("[name=title]").setAttribute("aria-label", `Chapter ${n} title`);
      li.querySelector("[data-handle]")?.setAttribute("aria-label", `Move chapter ${n}, ${name}. Drag, or use the arrow keys`);
      li.querySelector("[data-del]")?.setAttribute("aria-label", `Delete chapter ${n}, ${name}`);
      const meta = li.querySelector("[data-meta]");
      if (meta && movable(li) && form.dataset.start) meta.textContent = "Opens " + fmt(opens(s, n));
    });
    const count = form.querySelector("[data-count-line]");
    if (count) count.textContent = `${list.length} ${list.length === 1 ? "chapter" : "chapters"} · up to ${MAX}`;
    const line = form.querySelector("[data-schedule-line]");
    if (line && s.start && list.length) {
      const ends = `chapter ${list.length} opens ${fmt(opens(s, list.length))}. The read ends ${fmt(opens(s, list.length + 1))}.`;
      line.textContent = form.dataset.start ? ends[0].toUpperCase() + ends.slice(1) // host tools: the start is fixed
        : `${s.pace === 7 ? "One chapter a week." : "One chapter every 2 weeks."} Chapter 1 opens ${fmt(s.start)} and ${ends}`;
    }
    if (addBtn) addBtn.hidden = list.length >= MAX;
  }

  function move(li, to) { // to: the row li goes before, or null for the end
    if (to === li) return;
    rows.insertBefore(li, to);
    renumber();
  }

  addBtn?.addEventListener("click", () => {
    const li = tpl.content.firstElementChild.cloneNode(true);
    li.querySelectorAll("[data-handle], [data-del]").forEach((b) => (b.hidden = false));
    rows.append(li);
    renumber();
    li.querySelector("[name=title]").focus();
  });

  rows.addEventListener("click", (e) => {
    const del = e.target.closest("[data-del]");
    if (!del) return;
    const li = del.closest("li"), next = li.nextElementSibling || li.previousElementSibling;
    li.remove();
    renumber();
    (next?.querySelector("[name=title]") || addBtn)?.focus();
  });

  rows.addEventListener("keydown", (e) => {
    const h = e.target.closest("[data-handle]");
    if (!h || (e.key !== "ArrowUp" && e.key !== "ArrowDown")) return;
    e.preventDefault();
    const li = h.closest("li");
    if (e.key === "ArrowUp" && movable(li.previousElementSibling)) move(li, li.previousElementSibling);
    if (e.key === "ArrowDown" && li.nextElementSibling) move(li, li.nextElementSibling.nextElementSibling);
    h.focus();
  });

  rows.addEventListener("pointerdown", (e) => {
    const h = e.target.closest("[data-handle]");
    if (!h) return;
    e.preventDefault();
    const li = h.closest("li");
    li.classList.add("is-dragging");
    const onMove = (ev) => {
      const over = document.elementFromPoint(ev.clientX, ev.clientY)?.closest("[data-rows] > li");
      if (!over || over === li || !movable(over)) return;
      const r = over.getBoundingClientRect();
      move(li, ev.clientY < r.top + r.height / 2 ? over : over.nextElementSibling);
    };
    const onUp = () => {
      li.classList.remove("is-dragging");
      removeEventListener("pointermove", onMove);
      removeEventListener("pointerup", onUp);
      h.focus();
    };
    addEventListener("pointermove", onMove);
    addEventListener("pointerup", onUp);
  });

  rows.addEventListener("input", (e) => { if (e.target.name === "title") renumber(); });
  form.addEventListener("change", (e) => { if (e.target.name === "starts_on" || e.target.name === "pace_days") renumber(); });
  const asked = form.querySelector("[data-counted]");
  asked?.addEventListener("input", () => { form.querySelector("[data-count]").textContent = `${[...asked.value].length} / ${asked.maxLength}`; });
  renumber();
})();
