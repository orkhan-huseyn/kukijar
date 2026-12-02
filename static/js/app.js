// Small progressive enhancements; every page works without this file.
document.addEventListener("DOMContentLoaded", () => {
  // <button data-countdown="60" data-label="Resend link"> stays disabled until the countdown ends.
  document.querySelectorAll("[data-countdown]").forEach((btn) => {
    let left = Number(btn.dataset.countdown);
    const label = btn.dataset.label;
    const tick = () => {
      btn.disabled = left > 0;
      btn.textContent = left > 0 ? `${label} in ${left}s` : label;
      left--;
      if (left >= -1) setTimeout(tick, 1000);
    };
    tick();
  });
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

// Post content: copy buttons on code blocks and KaTeX math, on load and after htmx swaps.
function enhance(root) {
  root.querySelectorAll(".code:not([data-ready])").forEach((block) => {
    block.dataset.ready = "1";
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
}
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

// Follow picker: click outside or Esc closes it.
document.addEventListener("click", (e) => {
  document.querySelectorAll("details.follow-picker[open]").forEach((d) => {
    if (!d.contains(e.target)) d.open = false;
  });
});
document.addEventListener("keydown", (e) => {
  const d = e.key === "Escape" && e.target.closest("details.follow-picker[open]");
  if (!d) return;
  d.open = false;
  d.querySelector("summary").focus();
});

// Edit profile: keep the preview in step with the name and color fields.
document.addEventListener("input", (e) => {
  const form = e.target.closest("[data-profile-form]");
  if (!form) return;
  const name = form.elements.display_name.value.trim().replace(/\s+/g, " ");
  const initials = name.split(" ").filter(Boolean).slice(0, 2).map((w) => w[0].toUpperCase()).join("") || "?";
  const avatar = form.querySelector("[data-preview-avatar]");
  if (!avatar.querySelector("img")) avatar.textContent = initials;
  avatar.className = "avatar avatar-sm c-" + (form.elements.color.value || "violet");
  form.querySelector("[data-preview-name]").textContent = name || "Your name";
});

// Profile photo: upload as soon as a file is picked, then reload to show it everywhere.
document.addEventListener("change", async (e) => {
  const input = e.target.closest("[data-photo-input]");
  const file = input && input.files[0];
  if (!file) return;
  const help = document.getElementById("photo-help");
  const fail = (msg) => { help.textContent = msg; help.classList.add("form-error"); input.value = ""; };
  if (!/^image\/(jpeg|png|webp)$/.test(file.type)) return fail("That file type isn’t supported. Use a JPEG, PNG or WebP image.");
  if (file.size > 5 * 1024 * 1024) return fail("That image is over 5 MB. Try a smaller one.");
  help.classList.remove("form-error");
  help.textContent = "Uploading…";
  const body = new FormData();
  body.append("photo", file);
  const csrf = JSON.parse(document.body.getAttribute("hx-headers") || "{}")["X-CSRF-Token"];
  try {
    const res = await fetch("/settings/photo", { method: "POST", body, headers: { "X-CSRF-Token": csrf } });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) return fail(data.error || "Upload failed. Try again.");
    location.assign("/settings?saved=1");
  } catch {
    fail("Upload failed. Check your connection and try again.");
  }
});
