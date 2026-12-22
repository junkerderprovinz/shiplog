/* A container's template in its window: the links to the file and its history,
 * and how it compares with the one Community Applications lists: a note on what
 * that one adds and what only the installed copy has, or a line that there is
 * no difference. ShipLog changes nothing; Unraid's own edit takes the new
 * options. */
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
    const line = { same: 'tplSame', none: 'tplNone' }[d.result];
    if (line) return `<div class="sl-tpl-line">${esc(T(line))}</div>`;
    const added = list(T('tplAdded'), d.added);
    const gone = list(T('tplGone'), d.gone);
    if (!added && !gone) return '';
    return `<div class="sl-unmaint-note sl-newer-note sl-tpl-note"><h4>${esc(T('tplTitle'))}</h4>` +
      `<div>${esc(T('tplLead'))}</div>${added}${gone}</div>`;
  }

  // buttons is the pair of links, hidden until show() has their addresses. They
  // are in the window from the start because TowerTorch colours a window's
  // buttons when it opens. button renders one link from its address, words,
  // title and glyph.
  function buttons(T, button) {
    const title = (words) => `${T('tpl')}: ${words}`;
    return '<span class="sl-tpl-links" hidden>' +
      button('', T('tpl'), title(T('tplView')), 'FileText') +
      button('', T('tplHistory'), title(T('tplHistory')), 'Clock') + '</span>';
  }

  function show(links, d) {
    if (!d.view) return;
    const [view, history] = links.querySelectorAll('a');
    view.href = d.view;
    if (d.history) history.href = d.history;
    else history.remove();
    links.hidden = false;
  }

  return { html: html, buttons: buttons, show: show };
});
