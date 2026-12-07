// Loads PostHog (web + product analytics, browser errors) when the page carries <meta name="posthog">.
(() => {
  const meta = document.querySelector('meta[name="posthog"]');
  if (!meta) return;
  const host = meta.dataset.host;
  // PostHog's snippet stub, unminified: array.js reads _i and replaces window.posthog with the real client.
  window.posthog = Object.assign([], {
    __SV: 1,
    _i: [[meta.content, {
      api_host: host,
      defaults: "2026-08-30",
      cookieless_mode: "always", // no cookies or banner; needs cookieless mode on in PostHog project settings
      disable_session_recording: true,
      capture_exceptions: true,
    }, "posthog"]],
  });
  const s = document.createElement("script");
  s.async = true;
  s.crossOrigin = "anonymous";
  s.src = host.replace(".i.posthog.com", "-assets.i.posthog.com") + "/static/array.js";
  // A prerendered page may never be opened: load (and count the pageview) only once it's shown.
  if (document.prerendering) document.addEventListener("prerenderingchange", () => document.head.appendChild(s), { once: true });
  else document.head.appendChild(s);
})();
