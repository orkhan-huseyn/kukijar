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
document.addEventListener("keydown", (e) => {
  const tray = e.key === "Escape" && e.target.closest("details.react[open]");
  if (!tray) return;
  tray.open = false;
  tray.querySelector("summary").focus();
});
document.addEventListener("keydown", (e) => {
  if (e.key !== "Enter" || e.target.name !== "reason") return;
  e.preventDefault(); // implicit submit would pick the tray's first button
  e.target.closest("[data-slop-reason]").querySelector("button").click();
});
