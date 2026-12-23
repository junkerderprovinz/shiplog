/* A container's template in its window: the links to the file and its history,
 * and how it compares with the one Community Applications lists: a note with
 * both side by side, or a line that there is no difference. ShipLog changes
 * nothing; Unraid's own edit takes the new options. */
(function (root, factory) {
  if (typeof module === 'object' && module.exports) module.exports = factory();
  else root.ShipLogTemplateDrift = factory();
})(this, function () {
  'use strict';

  function esc(s) {
    return String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  }

  function cell(o) {
    return `<td>${o.name && o.name !== o.target ? esc(o.name) + ' ' : ''}<code>${esc(o.target)}</code></td>`;
  }

  function table(rows, T) {
    return `<table class="sl-tpl-cmp"><thead><tr><th scope="col">${esc(T('tplMine'))}</th><th scope="col">${esc(T('tplCa'))}</th></tr></thead>` +
      `<tbody>${rows.map((r) => `<tr>${r}</tr>`).join('')}</tbody></table>`;
  }

  // What the button at the note does to the pill in the container's row, or
  // null for a container the pill never marked.
  function hint(st) {
    if (st.template_new) return { method: 'PUT', words: 'tplHide', title: 'tplHideHint', glyph: 'EyeOff' };
    if (st.template_hidden) return { method: 'DELETE', words: 'tplShow', title: 'tplShowHint', glyph: 'Eye' };
    return null;
  }

  // d is the template of a container in /api/containers; T gives the words by
  // key, and control is the markup of the button for the hint.
  function html(d, T, control) {
    if (!d) return '';
    const line = { same: 'tplSame', none: 'tplNone' }[d.result];
    if (line) return `<div class="sl-tpl-line">${esc(T(line))}</div>`;
    const miss = `<td class="sl-tpl-miss">${esc(T('tplMissing'))}</td>`;
    const rows = (d.added || []).map((o) => miss + cell(o)).concat((d.gone || []).map((o) => cell(o) + miss));
    if (!rows.length) return '';
    const same = (d.same || []).map((o) => cell(o) + cell(o));
    const shared = same.length ? `<details class="sl-tpl-same"><summary>${esc(T('tplEqual'))} ${same.length}</summary>${table(same, T)}</details>` : '';
    return `<div class="sl-unmaint-note sl-newer-note sl-tpl-note"><h4>${esc(T('tplTitle'))}</h4>` +
      `<div class="sl-tpl-lead"><span>${esc(T('tplLead'))}</span>${control || ''}</div>${table(rows, T)}${shared}</div>`;
  }

  // button renders one link from its address, words, title and glyph.
  function buttons(d, T, button) {
    if (!d || !d.view) return '';
    const title = (words) => `${T('tpl')}: ${words}`;
    return button(d.view, T('tpl'), title(T('tplView')), 'FileText') +
      (d.history ? button(d.history, T('tplHistory'), title(T('tplHistory')), 'Clock') : '');
  }

  return { html: html, buttons: buttons, hint: hint };
});
