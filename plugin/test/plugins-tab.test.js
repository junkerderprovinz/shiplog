'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const fs = require('node:fs');
const vm = require('node:vm');

const PLUGIN = path.join(__dirname, '..', 'src', 'shiplog', 'usr', 'local', 'emhttp', 'plugins', 'shiplog');
const SRC = fs.readFileSync(path.join(PLUGIN, 'scripts', 'plugins.js'), 'utf8');

// Just enough of Unraid's Plugins tab: rows with the remove checkbox, the
// version cell and, while an update waits, Unraid's update button. Markup set
// through innerHTML becomes one flat child per class attribute, so the
// window's buttons can be found and clicked.
function tab() {
  const matches = (n, sel) => sel.split(',').some((one) => {
    const m = /^([a-z]*)((?:\.[\w-]+)*)(?:\[([\w-]+)="([^"]*)"\])?$/.exec(one.trim());
    if (!m) throw new Error('selector ' + one);
    const [, tag, classes, attr, value] = m;
    if (tag && n.tagName !== tag.toUpperCase()) return false;
    if (classes && !classes.slice(1).split('.').every((c) => n.classList.contains(c))) return false;
    return !attr || n.getAttribute(attr) === value;
  });
  class El {
    constructor(tag) { this.tagName = tag.toUpperCase(); this.children = []; this.parentNode = null; this.attrs = {}; this.listeners = {}; this.clicks = 0; this.style = {}; }
    get className() { return this.attrs.class || ''; }
    set className(v) { this.attrs.class = v; }
    get classList() { const n = this; const list = () => n.className.split(/\s+/).filter(Boolean); return { add: (c) => { n.className = [...list(), c].join(' '); }, contains: (c) => list().includes(c) }; }
    set innerHTML(v) {
      this.html = String(v);
      this.children = [];
      for (const m of this.html.matchAll(/class="([^"]*)"/g)) this.appendChild(new El('span')).className = m[1];
    }
    get innerHTML() { return this.html || ''; }
    getAttribute(k) { return k in this.attrs ? this.attrs[k] : null; }
    setAttribute(k, v) { this.attrs[k] = String(v); }
    appendChild(c) { c.parentNode = this; this.children.push(c); return c; }
    remove() { if (this.parentNode) this.parentNode.children = this.parentNode.children.filter((x) => x !== this); this.parentNode = null; }
    addEventListener(type, fn) { (this.listeners[type] = this.listeners[type] || []).push(fn); }
    click() { this.clicks++; const e = { target: this, preventDefault() {}, stopPropagation() {} }; for (const fn of this.listeners.click || []) fn(e); }
    closest(sel) { for (let n = this; n && n.tagName; n = n.parentNode) if (matches(n, sel)) return n; return null; }
    all() { return this.children.flatMap((c) => [c, ...c.all()]); }
    querySelectorAll(sel) {
      if (sel.startsWith(':scope >')) return this.children.filter((c) => matches(c, sel.slice(8)));
      return this.all().filter((n) => matches(n, sel));
    }
    querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
  }
  const body = new El('body');
  const doc = {
    body, createElement: (t) => new El(t), addEventListener() {},
    querySelector: (s) => body.querySelector(s), querySelectorAll: (s) => body.querySelectorAll(s)
  };
  const list = body.appendChild(new El('tbody'));
  const input = (cls, file) => {
    const n = new El('input');
    n.className = cls;
    n.setAttribute('data', file);
    return n;
  };
  // Unraid's make_link: the update button while an update waits, the
  // pending note while one runs.
  doc.row = (file, { update }) => {
    const tr = list.appendChild(new El('tr'));
    for (let i = 0; i < 6; i++) tr.appendChild(new El('td'));
    tr.children[3].html = '2026.01.01';
    if (update) {
      const b = tr.children[4].appendChild(input('update', file));
      b.setAttribute('onclick', `openInstall("plugin update ${file}","Update Plugin","${file}:update","loadlist");`);
    } else {
      tr.children[4].appendChild(new El('span')).className = 'orange-text';
    }
    tr.children[5].appendChild(input('remove', file));
    return tr;
  };
  doc.redraw = (rows) => {
    for (const tr of list.children.slice()) tr.remove();
    for (const [file, opts] of rows) doc.row(file, opts);
  };
  return doc;
}

const plugins = [
  { file: 'a.plg', name: 'a', installed: '2026.01.01', latest: '2026.03.01', state: 'available', changes: '###2026.03.01\n- New' },
  { file: 'b.plg', name: 'b', installed: '2026.01.01', latest: '2026.03.01', state: 'available', changes: '' },
];

async function opened(rows, list = plugins) {
  const doc = tab();
  for (const [file, opts] of rows) doc.row(file, opts);
  const win = { document: doc, console: { log() {} }, setTimeout, clearTimeout, setInterval, clearInterval,
    MutationObserver: class { observe() {} },
    getComputedStyle: () => ({ backgroundColor: 'rgb(0,0,0)' }),
    fetch: () => Promise.resolve({ ok: true, json: () => Promise.resolve(list) }) };
  win.window = win;
  vm.runInNewContext(SRC, win);
  for (let i = 0; i < 20; i++) await new Promise((r) => setImmediate(r));
  return { doc, win };
}
const updateButton = (doc, file) => doc.querySelectorAll('input.update').find((b) => b.getAttribute('data') === file);

test('Update now clicks the update button the row has at that moment', async () => {
  const { doc } = await opened([['a.plg', { update: true }], ['b.plg', { update: true }]]);
  const before = updateButton(doc, 'a.plg');
  doc.querySelector('a.sl-chip').click();
  doc.redraw([['a.plg', { update: true }], ['b.plg', { update: true }]]);
  doc.querySelector('.sl-bubble').querySelector('.sl-upd').click();
  assert.equal(updateButton(doc, 'a.plg').clicks, 1);
  assert.equal(updateButton(doc, 'b.plg').clicks, 0);
  assert.equal(before.clicks, 0, 'the button from before the redraw was clicked');
  assert.equal(doc.querySelector('.sl-bubble'), null);
});

test('Update now leaves a row alone once Unraid shows its update as pending', async () => {
  const { doc } = await opened([['a.plg', { update: true }]]);
  const before = updateButton(doc, 'a.plg');
  doc.querySelector('a.sl-chip').click();
  doc.redraw([['a.plg', { update: false }]]);
  doc.querySelector('.sl-bubble').querySelector('.sl-upd').click();
  assert.equal(before.clicks, 0, 'a second update started');
  assert.equal(doc.querySelector('.sl-bubble'), null);
});

test('the support thread is linked only when it is a web address', async () => {
  const { win } = await opened([]);
  const html = (support) => win.shiplogPlugins.windowHTML({ ...plugins[0], support });
  assert.match(html('https://forums.unraid.net/topic/92462-unassigned-devices/'), /class="sl-gh" href="https:\/\/forums\.unraid\.net\/topic\/92462-unassigned-devices\/"/);
  assert.match(html('HTTP://example.com/thread'), /href="HTTP:\/\/example\.com\/thread"/);
  for (const bad of ['javascript:alert(document.cookie)', ' javascript:alert(1)', 'data:text/html,<b>x</b>', '//evil.example/x', 'forums.unraid.net']) {
    const w = html(bad);
    assert.doesNotMatch(w, /sl-gh/, bad);
    assert.doesNotMatch(w, /href="(?!#)/, bad);
  }
});

test('a plugin installed from GitHub links its repository', async () => {
  const { win } = await opened([]);
  const html = (pluginURL) => win.shiplogPlugins.windowHTML({ ...plugins[0], support: '', pluginURL });
  for (const url of [
    'https://raw.githubusercontent.com/unraid/unassigned.devices/master/unassigned.devices.plg',
    'https://github.com/unraid/unassigned.devices/raw/master/unassigned.devices.plg',
    'https://github.com/unraid/unassigned.devices/releases/latest/download/unassigned.devices.plg'
  ]) {
    assert.match(html(url), /class="sl-gh" href="https:\/\/github\.com\/unraid\/unassigned\.devices"[^>]*>.*Repository/, url);
  }
  for (const other of [undefined, '', 'https://example.com/unraid/unassigned.devices/a.plg', 'https://github.com.evil.example/a/b/c.plg', 'https://github.com/a"onclick="x/b/c.plg']) {
    assert.doesNotMatch(html(other), /sl-gh/, String(other));
  }
});

test('a plugin CA deprecated wears the deprecated chip and gives the reason in its window', async () => {
  const dep = { ...plugins[0], state: 'current', ca: 'deprecated', caNote: 'Use the NG plugin' };
  const { doc, win } = await opened([['a.plg', { update: false }]], [dep]);
  const chip = doc.querySelector('a.sl-chip');
  assert.ok(chip.classList.contains('sl-dep'), chip.className);
  assert.match(chip.title, /Use the NG plugin/);
  const html = win.shiplogPlugins.windowHTML(dep);
  assert.match(html, /class="sl-pill sl-dep"/);
  assert.match(html, /class="sl-unmaint-note sl-dep-note"><h4>.*DEPRECATED<\/h4>Use the NG plugin/s);
});

test('a plugin CA removed wears the discontinued chip and says CA removed it', async () => {
  const gone = { ...plugins[0], state: 'current', ca: 'removed', caNote: 'Breaks the array start' };
  const { doc, win } = await opened([['a.plg', { update: false }]], [gone]);
  const chip = doc.querySelector('a.sl-chip');
  assert.ok(chip.classList.contains('sl-unmaint'), chip.className);
  assert.match(chip.title, /Removed from Community Applications: Breaks the array start/);
  const html = win.shiplogPlugins.windowHTML(gone);
  assert.match(html, /class="sl-pill sl-unmaint"/);
  assert.match(html, /Removed from Community Applications: Breaks the array start\. No more updates/);
  const bare = win.shiplogPlugins.windowHTML({ ...gone, caNote: '' });
  assert.match(bare, /Removed from Community Applications\. No more updates/);
});

test('a plugin CA says nothing more of keeps its changelog chip', async () => {
  const { doc } = await opened([['a.plg', { update: true }]], [plugins[0]]);
  const chip = doc.querySelector('a.sl-chip');
  assert.ok(!chip.classList.contains('sl-dep') && !chip.classList.contains('sl-unmaint'), chip.className);
});
