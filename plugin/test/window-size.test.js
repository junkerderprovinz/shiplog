'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');

const PLUGIN = path.join(__dirname, '..', 'src', 'shiplog', 'usr', 'local', 'emhttp', 'plugins', 'shiplog');
const size = require(path.join(PLUGIN, 'scripts', 'window-size.js'));

// Observer runs the callback once on observe, as a browser does.
class Observer {
  constructor(cb) { this.cb = cb; }
  observe() { this.cb(); }
}
function store(items = {}) {
  return { items, getItem: (k) => items[k] ?? null, setItem(k, v) { items[k] = v; } };
}
const box = (h) => ({ style: { width: '', height: '' }, offsetWidth: 720, offsetHeight: h });

test('a window that takes its size from its content leaves the next one free', () => {
  const s = store(), short = box(232), long = box(600);
  size.hold(short, s, Observer);
  size.hold(long, s, Observer);
  assert.deepEqual(long.style, { width: '', height: '' });
});

test('a size the window was dragged to holds for the next one', () => {
  const s = store(), first = box(232), next = box(600);
  const ro = size.hold(first, s, Observer);
  first.style.width = '800px';
  first.style.height = '500px';
  ro.cb();
  size.hold(next, s, Observer);
  assert.deepEqual(next.style, { width: '800px', height: '500px' });
});

test('a size kept under the old key is left alone, it may never have been dragged', () => {
  const b = box(600);
  size.hold(b, store({ 'shiplog.bubbleSize': '{"w":720,"h":232}' }), Observer);
  assert.deepEqual(b.style, { width: '', height: '' });
});
