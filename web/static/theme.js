// Runs before the first paint, so the page never flashes in the wrong colours.
(() => {
  let t; try { t = JSON.parse(localStorage.getItem('quarterdeck.theme')); } catch { /* the system decides */ }
  document.documentElement.dataset.theme = t || (matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark');
})();
