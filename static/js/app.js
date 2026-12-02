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
