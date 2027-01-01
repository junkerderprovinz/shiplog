'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const fs = require('node:fs');

const PLUGIN = path.join(__dirname, '..', 'src', 'shiplog', 'usr', 'local', 'emhttp', 'plugins', 'shiplog');
const css = fs.readFileSync(path.join(PLUGIN, 'styles', 'settings.css'), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
const page = fs.readFileSync(path.join(PLUGIN, 'shiplog.page'), 'utf8');

const rule = (selector) => {
  const at = css.indexOf(selector + ' {');
  assert.ok(at >= 0, 'no rule for ' + selector);
  return css.slice(at, css.indexOf('}', at));
};

test('a coin is announced by its ticker first, the word on its tile', () => {
  assert.match(page, /aria-label="'\.\$slE\(\$c\['symbol'\]\.', '\.\$c\['name'\]\)\.'"/);
  assert.doesNotMatch(page, /\$c\['name'\]\.' \('\.\$c\['symbol'\]\.'\)'/);
});

test('the coins and networks rest as buttons, with the raised fill and the control edge', () => {
  for (const sel of ['.sl-win .sl-net', '.sl-win .sl-coin']) {
    const r = rule(sel);
    assert.match(r, /background: var\(--sl-w-raised\);/, sel);
    assert.match(r, /box-shadow: var\(--sl-w-elev\);/, sel);
  }
});

test('a chosen network wears the accent with its sheen and halo', () => {
  const r = rule('.sl-win .sl-net[aria-selected="true"]');
  assert.match(r, /background-color: var\(--sl-hue, var\(--sl-w-head\)\);/);
  assert.match(r, /background-image: var\(--sl-w-sheen\);/);
  assert.match(r, /box-shadow: var\(--sl-w-elev-accent\), var\(--sl-w-halo\);/);
});

test('a chosen coin keeps its own colour and lifts without the halo', () => {
  const r = rule('.sl-win .sl-coin[aria-selected="true"]');
  assert.match(r, /background-color: var\(--sl-tile\);/);
  assert.match(r, /box-shadow: var\(--sl-w-elev-accent\);/);
  assert.match(r, /color: var\(--sl-tile-ink\); --sl-mark-ink: var\(--sl-tile-ink\);/);
  assert.doesNotMatch(r, /--sl-w-halo|--sl-hue/);
});

test('the QR code gives up height on a short window but stays large enough for a camera', () => {
  assert.match(rule('.sl-qr'), /width: clamp\(128px, 100vh - var\(--sl-give-rest, 620px\), 240px\); max-width: 100%; height: auto; aspect-ratio: 1;/);
});

test('a giving window leads with its logo on a band in the brand colour, and its title is left to screen readers', () => {
  const make = /\$slWin = function \(\$id, \$title, \$logo, \$body\)[\s\S]*?\n\};/.exec(page)[0];
  assert.match(make, /<div class="sl-win-band sl-band-'\.\$id\.'" aria-hidden="true">'\.\$logo\.'<\/div>/);
  assert.match(make, /<h2 class="sl-win-drawn" id="sl-win-'\.\$id\.'-t">/);
  assert.doesNotMatch(make, /sl-win-text/);
  assert.match(rule('.sl-band-coffee'), /--sl-tile: #ffdd00; --sl-tile-ink: #0d0c22;/);
  assert.match(rule('.sl-band-paypal'), /--sl-tile: #fff;/);
  assert.match(rule('.sl-win-band'), /background: var\(--sl-tile\); color: var\(--sl-tile-ink\);/);
});

test('no text stands between the band and the giving', () => {
  for (const key of ['s_give_appeal', 's_give_appeal_crypto', 's_give_coffee_intro', 's_give_paypal_intro', 's_give_crypto_intro']) {
    assert.doesNotMatch(page, new RegExp("'" + key + "'"));
    for (const f of fs.readdirSync(path.join(PLUGIN, 'lang'))) {
      assert.ok(!(key in JSON.parse(fs.readFileSync(path.join(PLUGIN, 'lang', f), 'utf8'))), f + ' still has ' + key);
    }
  }
});

test('the free amount is the last segment and turns into the field', () => {
  assert.match(page, /'50' => '50 €', 'other' => \$L\['s_give_other'\]\)/);
  assert.match(rule('.sl-free'), /position: absolute;/);
});

test('a strip ends where its segments do', () => {
  const r = rule('.sl-seg');
  assert.match(r, /display: inline-grid; grid-auto-flow: column; grid-auto-columns: minmax\(max-content, 1fr\);/);
  assert.match(r, /max-width: 100%;/);
  assert.doesNotMatch(r, /[^-]width: 100%/);
});

test('a network under the pointer steps up to the raised hover', () => {
  assert.match(rule('.sl-win .sl-net:not([aria-selected="true"]):hover'), /background: var\(--sl-w-hover-raised\);/);
  assert.doesNotMatch(css, /\.sl-net:not\(\[aria-selected="true"\]\)\):hover \{ background: var\(--sl-w-hover, var\(--sl-w-chip\)\); \}/);
});

test('the window takes the edge, sheen, halo and raised hover from TowerTorch, and none without it', () => {
  const base = /#sl-wins \{([^}]*)\}/.exec(css)[1];
  assert.match(base, /--sl-w-raised: color-mix\(in srgb, currentColor 12%, transparent\);/);
  assert.match(base, /--sl-w-hover-raised: color-mix\(in srgb, currentColor 20%, transparent\);/);
  assert.match(base, /--sl-w-elev: none;/);
  assert.match(base, /--sl-w-elev-accent: 0 0 0 0 transparent;/);
  assert.match(base, /--sl-w-sheen: none;/);
  assert.match(base, /--sl-w-halo: 0 0 0 0 transparent;/);
  const tt = /html\.tt-popups-on #sl-wins \{([^}]*)\}/.exec(css)[1];
  assert.match(tt, /--sl-w-hover-raised: var\(--tt-hover-raised-dark, #383838\);/);
  assert.match(tt, /--sl-w-elev: var\(--tt-elev-control, none\);/);
  assert.match(tt, /--sl-w-elev-accent: var\(--tt-elev-accent, 0 0 0 0 transparent\);/);
  assert.match(tt, /--sl-w-sheen: var\(--tt-light-sheen, none\);/);
  assert.match(tt, /--sl-w-halo: var\(--tt-light-halo, 0 0 0 0 transparent\);/);
});

const give = fs.readFileSync(path.join(PLUGIN, 'include', 'give.php'), 'utf8');
const wallet = (name) => (new RegExp('^\\$' + name + " = '([^']*)';", 'm').exec(give) || [])[1];
const networksOf = (coin) => {
  const start = give.indexOf("\n    array('id' => '" + coin + "'");
  const block = give.slice(start, give.indexOf("\n    array('id' => ", start + 1));
  return [...block.matchAll(/array\('id' => '([^']+)', 'name' => '[^']*', 'address' => \$(\w+)/g)].map((m) => ({ id: m[1], wallet: m[2] }));
};

test('Lightning sits under Bitcoin with a name@domain address', () => {
  const nets = networksOf('btc');
  assert.deepEqual(nets.map((n) => n.id), ['bitcoin', 'lightning']);
  assert.match(wallet(nets[1].wallet), /^[a-z0-9._-]+@[a-z0-9-]+(\.[a-z0-9-]+)+$/);
});

test('every wallet a network names has its code drawn', () => {
  const named = new Set([...give.matchAll(/'address' => \$(\w+)/g)].map((m) => m[1]));
  for (const w of named) assert.match(give, new RegExp('^    \\$' + w + " => array\\(\\d+, 'M", 'm'), w);
});
