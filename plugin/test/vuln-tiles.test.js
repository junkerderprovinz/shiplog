'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const fs = require('node:fs');

const PLUGIN = path.join(__dirname, '..', 'src', 'shiplog', 'usr', 'local', 'emhttp', 'plugins', 'shiplog');
const tiles = require(path.join(PLUGIN, 'scripts', 'vuln-tiles.js'));
const en = JSON.parse(fs.readFileSync(path.join(PLUGIN, 'lang', 'en.json'), 'utf8'));
const T = (k) => en['d_' + k];

const counts = (html) => [...html.matchAll(/<span class="sl-vn sl-vn-(\w+)"><b>(\d+)<\/b>([^<]+)<\/span>/g)].map((m) => m.slice(1).join(' '));
const list = (html) => html.split('<li ').slice(1);

test('the counts split like the chip in the row, with exploited ones in front', () => {
  const v = { critical: 7, high: 74, no_fix_critical: 5, no_fix_high: 73, exploited: 1, newest_known: true, fixed_critical: 2 };
  assert.deepEqual(counts(tiles.counts(v, T, true)),
    ['expl 1 already exploited', 'crit 2 critical', 'high 1 high', 'nofix 78 no fix yet', 'closed 2 closed by the update']);
});

test('a count of zero has no tile', () => {
  assert.deepEqual(counts(tiles.counts({ critical: 0, high: 3 }, T, true)), ['high 3 high']);
});

test('without an update nothing counts as closed', () => {
  assert.deepEqual(counts(tiles.counts({ critical: 1, newest_known: true, fixed_critical: 1 }, T, false)), ['crit 1 critical']);
});

const G = { Warning: '<i>!</i>', Clock: '<i>wait</i>', Check: '<i>ok</i>', Update: '<i>up</i>' };

test('an exploited vulnerability says so and where that comes from', () => {
  const [li] = list(tiles.list([{ id: 'CVE-1', package: 'brotli', severity: 'high', exploited: true, no_fix: true }], T, false, G));
  assert.match(li, /^class="sl-vt sl-vt-expl"><span class="sl-vw" title="[^"]*CISA[^"]*"><i>!<\/i></);
  assert.match(li, /<code>CVE-1<\/code>/);
  assert.match(li, /brotli/);
  assert.match(li, /title="[^"]*CISA[^"]*">already exploited</);
  assert.match(li, />high<.*>no fix yet</s);
});

test('a tile wears the colour of its rating and the sign of its fix', () => {
  const items = [
    { id: 'CVE-1', package: 'a', severity: 'critical', fixed: true },
    { id: 'CVE-2', package: 'b', severity: 'high', no_fix: true },
    { id: 'CVE-3', package: 'c', severity: 'high' },
  ];
  const [closed, open, fixable] = list(tiles.list(items, T, true, G));
  assert.match(closed, /^class="sl-vt sl-vt-crit"><span class="sl-vw" title="closed by the update"><i>ok<\/i>/);
  assert.match(closed, />critical<.*>closed by the update</s);
  assert.match(open, /^class="sl-vt sl-vt-high"><span class="sl-vw" title="no fix yet"><i>wait<\/i>/);
  assert.match(open, />high<.*>no fix yet</s);
  assert.match(fixable, /^class="sl-vt sl-vt-high"><span class="sl-vw" title="fix available"><i>up<\/i>/);
  assert.doesNotMatch(list(tiles.list(items, T, false, G))[0], /closed by the update|<i>ok/);
});

test('names from the database are escaped', () => {
  assert.doesNotMatch(tiles.list([{ id: '<img>', package: '<b>', severity: 'high' }], T, false, G), /<img>|<b>/);
});

test('the chip in the row leads with exploited ones alone', () => {
  assert.equal(tiles.chip({ critical: 2, high: 14, exploited: 1 }, T), '1 already exploited');
  assert.equal(tiles.chip({ critical: 2 }, T), '');
});

test('an ended base system is named with the day its updates stopped', () => {
  assert.equal(tiles.base({ base: 'Debian 11', base_ended: '2026-08-31' }, T),
    '<span class="sl-vbase">Debian 11 has had no security updates since 31.08.2026. Only an image on a newer base gets its fixes.</span>');
  assert.equal(tiles.base({ critical: 1 }, T), '');
});
