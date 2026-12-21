/* The note in a container's window when Community Applications lists a newer
 * template than the one installed: what it adds and what only the installed
 * copy has. ShipLog changes nothing; Unraid's own edit takes the new options. */
(function (root, factory) {
  if (typeof module === 'object' && module.exports) module.exports = factory();
  else root.ShipLogTemplateDrift = factory();
})(this, function () {
  'use strict';

  function esc(s) {
    return String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  }

  function list(title, opts) {
    if (!opts || !opts.length) return '';
    const rows = opts.map((o) => `<li>${o.name && o.name !== o.target ? esc(o.name) + ' ' : ''}<code>${esc(o.target)}</code></li>`).join('');
    return `<div class="sl-tpl-side"><div class="sl-tpl-head">${esc(title)}</div><ul>${rows}</ul></div>`;
  }

  // d is what /api/template/{name} answers; T gives the words by key.
  function html(d, T) {
    if (!d) return '';
    const added = list(T('tplAdded'), d.added);
    const gone = list(T('tplGone'), d.gone);
    if (!added && !gone) return '';
    return `<div class="sl-unmaint-note sl-newer-note sl-tpl-note"><h4>${esc(T('tplTitle'))}</h4>` +
      `<div>${esc(T('tplLead'))}</div>${added}${gone}</div>`;
  }

  return { html: html };
});
