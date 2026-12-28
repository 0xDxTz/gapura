// Runs before first paint so a stored theme never flashes. A file, not an
// inline script, so the panel can keep a strict Content-Security-Policy.
;(function () {
  try {
    var t = localStorage.getItem('gapura.theme')
    if (t === 'light' || t === 'dark') document.documentElement.dataset.theme = t
  } catch (e) {}
})()
