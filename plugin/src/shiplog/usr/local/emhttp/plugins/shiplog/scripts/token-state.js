/* What a token's line under its field says, from the state the engine reports. */
(function (root, factory) {
  if (typeof module === 'object' && module.exports) module.exports = factory();
  else root.ShipLogTokens = factory();
})(this, function () {
  'use strict';

  var SOON = 30;

  // Whole calendar days, so an expiration early tomorrow is not "today".
  function daysUntil(at, now) {
    return Math.round((new Date(at).setHours(0, 0, 0, 0) - new Date(now).setHours(0, 0, 0, 0)) / 864e5);
  }

  function line(t, T, lang, now) {
    if (t.state === 'rejected') return { tone: 'err', text: T.s_tok_rejected };
    if (t.state !== 'valid') return { tone: 'run', text: T.s_tok_unknown };
    if (!t.expires) return { tone: 'ok', text: T.s_tok_valid };
    var at = new Date(t.expires);
    var date = new Intl.DateTimeFormat(lang, { dateStyle: 'long' }).format(at);
    var days = daysUntil(at, now);
    if (days > SOON) return { tone: 'ok', text: T.s_tok_until.replace('%s', date) };
    var when = new Intl.RelativeTimeFormat(lang, { numeric: 'auto' }).format(days, 'day');
    return { tone: 'warn', text: T.s_tok_soon.replace('%s', when) + ' (' + date + ')' };
  }

  return { line: line };
});
