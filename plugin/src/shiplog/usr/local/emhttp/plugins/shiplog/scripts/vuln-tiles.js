/* The known vulnerabilities in a container's window as tiles: one per count in
 * the folded section, one per vulnerability once it is open. */
(function (root, factory) {
  if (typeof module === 'object' && module.exports) module.exports = factory();
  else root.ShipLogVulnTiles = factory();
})(this, function () {
  'use strict';

  function esc(s) {
    return String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  }

  // Critical and high count what has a fix, as the chip in the row does, so
  // the two never disagree.
  function counts(v, T, update) {
    const noFixCrit = v.no_fix_critical || 0, noFixHigh = v.no_fix_high || 0;
    return [
      ['expl', v.exploited, 'vulnExplTag'],
      ['crit', (v.critical || 0) - noFixCrit, 'vulnCritTag'],
      ['high', (v.high || 0) - noFixHigh, 'vulnHighTag'],
      ['nofix', noFixCrit + noFixHigh, 'vulnNoFixTag'],
      ['closed', update && v.newest_known ? (v.fixed_critical || 0) + (v.fixed_high || 0) : 0, 'vulnFixed'],
    ].filter(([, n]) => n > 0)
      .map(([kind, n, word]) => `<span class="sl-vn sl-vn-${kind}"><b>${n}</b>${esc(T(word))}</span>`).join('');
  }

  // The colour is the rating, the sign says how the fix stands.
  function tile(it, T, update, glyphs) {
    const rating = it.severity === 'critical' ? 'crit' : 'high';
    const closed = it.fixed && update;
    const [sign, says] = it.exploited ? ['Warning', 'vulnExplHint'] : closed ? ['Check', 'vulnFixed']
      : it.no_fix ? ['Clock', 'vulnNoFixTag'] : ['Update', 'vulnFixTag'];
    const tags = [];
    if (it.exploited) tags.push(`<span class="sl-vg sl-vg-expl" title="${esc(T('vulnExplHint'))}">${esc(T('vulnExplTag'))}</span>`);
    tags.push(`<span class="sl-vg sl-vg-${rating}">${esc(T(rating === 'crit' ? 'vulnCritTag' : 'vulnHighTag'))}</span>`);
    if (closed) tags.push(`<span class="sl-vg sl-vg-closed">${esc(T('vulnFixed'))}</span>`);
    if (it.no_fix) tags.push(`<span class="sl-vg sl-vg-nofix">${esc(T('vulnNoFixTag'))}</span>`);
    return `<li class="sl-vt sl-vt-${it.exploited ? 'expl' : rating}"><span class="sl-vw" title="${esc(T(says))}">${glyphs[sign]}</span>` +
      `<span class="sl-vt-name"><code>${esc(it.id)}</code><span class="sl-vt-pkg">${esc(it.package)}</span></span>` +
      `<span class="sl-vt-tags">${tags.join('')}</span></li>`;
  }

  function list(items, T, update, glyphs) {
    return items.length ? `<ul class="sl-vts">${items.map((it) => tile(it, T, update, glyphs)).join('')}</ul>` : '';
  }

  function base(v, T) {
    const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(v.base_ended || '');
    if (!m) return '';
    const day = `${m[3]}.${m[2]}.${m[1]}`;
    return `<span class="sl-vbase">${esc(T('vulnBaseEnded').replace('%b', () => v.base).replace('%d', () => day))}</span>`;
  }

  // The row has room for one thing. Attacks come before every count, and the
  // chip's tooltip has the rest.
  function chip(v, T) {
    return v.exploited ? `${v.exploited} ${T('vulnExplTag')}` : '';
  }

  return { counts, list, base, chip };
});
