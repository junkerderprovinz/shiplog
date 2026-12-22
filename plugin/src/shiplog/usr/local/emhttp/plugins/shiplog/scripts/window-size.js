/* The size of the changelog window, kept from one container to the next. */
(function (root, factory) {
  if (typeof module === 'object' && module.exports) module.exports = factory();
  else root.ShipLogWindowSize = factory();
})(this, function () {
  'use strict';

  // Under shiplog.bubbleSize browsers still hold sizes that nobody chose.
  const KEY = 'shiplog.windowSize';

  // A browser writes the size into the style attribute when the window is
  // dragged, and leaves the attribute alone when only the content grows.
  function hold(b, store, Observer) {
    const s = JSON.parse(store.getItem(KEY) || 'null');
    if (s) { b.style.width = s.width; b.style.height = s.height; }
    let { width, height } = b.style;
    const ro = new Observer(() => {
      if (b.style.width === width && b.style.height === height) return;
      ({ width, height } = b.style);
      store.setItem(KEY, JSON.stringify({ width, height }));
    });
    ro.observe(b);
    return ro;
  }

  return { hold };
});
