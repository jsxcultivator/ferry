// Runs synchronously before paint (classic script in <head>) to avoid a
// light->dark flash. CSP forbids inline scripts, so this lives as a file.
(function () {
  try {
    var stored = localStorage.getItem('ferry-theme');
    var theme = stored === 'light' || stored === 'dark' || stored === 'system' ? stored : 'light';
    var resolved = theme;
    if (theme === 'system') {
      resolved = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
    }
    var root = document.documentElement;
    root.classList.toggle('dark', resolved === 'dark');
    root.style.colorScheme = resolved;
  } catch (e) {
    /* localStorage may be unavailable; default to light */
  }
})();
