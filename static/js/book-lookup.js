// Start a read: when the ISBN field holds a whole ISBN, ask Open Library (through /reads/new/isbn) and fill
// the fields that are still empty. It never replaces what the host typed. Without JavaScript the ISBN
// is only sent with the form, and the server takes the cover from it.
(() => {
  const form = document.querySelector("[data-lookup]");
  if (!form) return;
  const isbn = form.querySelector("[name=isbn]");
  const ok = form.querySelector("[data-lookup-ok]");
  const text = form.querySelector("[data-lookup-text]");
  const img = form.querySelector("[data-cover-img]");
  const drawn = img.previousElementSibling;
  const hint = form.querySelector("[data-cover-hint]");
  const upload = form.querySelector("[data-cover-input]");
  const btn = form.querySelector("[data-lookup-btn]");
  let last = "", seq = 0, timer;

  const norm = (v) => v.replace(/[\s-]/g, "").toUpperCase();
  const fill = (name, v) => {
    const el = form.querySelector(`[name=${name}]`);
    if (v && !el.value.trim()) el.value = v;
  };
  function showCover(src, words) {
    img.src = src;
    img.hidden = false;
    drawn.hidden = true;
    hint.textContent = words;
  }

  async function lookup() {
    const v = norm(isbn.value);
    if (!/^(\d{9}[\dX]|\d{13})$/.test(v) || v === last) return;
    last = v;
    const mine = ++seq;
    ok.hidden = true;
    text.textContent = "Looking it up on Open Library…";
    let b;
    try {
      const res = await fetch("/reads/new/isbn/" + v, { headers: { Accept: "application/json" } });
      b = await res.json();
    } catch {
      b = { status: "Open Library didn’t answer, so fill in the book below. You can paste the ISBN again later." };
      last = "";
    }
    if (mine !== seq) return; // a newer ISBN was typed
    ok.hidden = !b.found;
    text.textContent = b.status;
    if (!b.found) return;
    fill("book", b.title);
    fill("authors", b.authors);
    const rows = form.querySelector("[data-rows]");
    const empty = ![...rows.querySelectorAll("[name=title]")].some((el) => el.value.trim());
    if (empty && b.chapters?.length) {
      rows.replaceChildren();
      const tpl = document.getElementById("bc-row-tpl");
      for (const t of b.chapters.slice(0, 40)) {
        const li = tpl.content.firstElementChild.cloneNode(true);
        li.querySelectorAll("[data-handle], [data-del]").forEach((el) => (el.hidden = false));
        li.querySelector("[name=title]").value = t;
        rows.append(li);
      }
      rows.lastElementChild.querySelector("[name=title]").dispatchEvent(new Event("input", { bubbles: true })); // renumber
    }
    if (b.cover && !upload.files.length) showCover(b.cover, "Cover from Open Library. You can upload another one.");
  }

  isbn.addEventListener("input", () => { clearTimeout(timer); timer = setTimeout(lookup, 300); });
  btn.hidden = false;
  btn.addEventListener("click", () => { last = ""; lookup(); }); // asks again, e.g. after Open Library didn’t answer
  upload.addEventListener("change", () => {
    if (upload.files.length) showCover(URL.createObjectURL(upload.files[0]), "Your cover. It replaces any other.");
  });
  lookup(); // the form came back with an ISBN after an error
})();
