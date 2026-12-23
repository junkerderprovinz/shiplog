'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');

const PLUGIN = path.join(__dirname, '..', 'src', 'shiplog', 'usr', 'local', 'emhttp', 'plugins', 'shiplog');
const drift = require(path.join(PLUGIN, 'scripts', 'template-drift.js'));
const words = { tplTitle: 'Newer template', tplLead: 'Your settings stay.', tplMine: 'Your copy', tplCa: 'Template in CA', tplMissing: 'missing', tplEqual: 'The same on both sides:',
  tplSame: 'Same options.', tplNone: 'Nothing to compare.',
  tpl: 'Template', tplView: 'View', tplHistory: 'History' };
const T = (k) => words[k];

const redis = { name: 'Redis host', type: 'Variable', target: 'REDIS_HOST' };
const cache = { name: 'Old cache', type: 'Path', target: '/cache' };
const port = { name: 'WebUI', type: 'Port', target: '443' };

test('the note sets the installed copy beside the template in CA', () => {
  const html = drift.html({ added: [redis], gone: [cache] }, T);
  assert.match(html, /<h4>.*Newer template<\/h4>/s);
  assert.match(html, /Your settings stay\./);
  assert.match(html, /<tr><th[^>]*>Your copy<\/th><th[^>]*>Template in CA<\/th><\/tr>/);
  assert.match(html, /<tr><td class="sl-tpl-miss">missing<\/td><td>Redis host <code>REDIS_HOST<\/code><\/td><\/tr>/);
  assert.match(html, /<tr><td>Old cache <code>\/cache<\/code><\/td><td class="sl-tpl-miss">missing<\/td><\/tr>/);
});

test('the options both sides have fold away under their number', () => {
  const html = drift.html({ added: [redis], same: [port, cache] }, T);
  assert.match(html, /<details class="sl-tpl-same"><summary>The same on both sides: 2<\/summary>/);
  assert.match(html, /<tr><td>WebUI <code>443<\/code><\/td><td>WebUI <code>443<\/code><\/td><\/tr>/);
  assert.doesNotMatch(drift.html({ added: [redis] }, T), /<details/);
});

test('a marked container can lose its hint, and one without it gets it back', () => {
  assert.deepEqual(drift.hint({ template_new: true }), { method: 'PUT', words: 'tplHide', title: 'tplHideHint', glyph: 'EyeOff' });
  assert.deepEqual(drift.hint({ template_hidden: true }), { method: 'DELETE', words: 'tplShow', title: 'tplShowHint', glyph: 'Eye' });
  assert.equal(drift.hint({ template: { result: 'changed', gone: [cache] } }), null);
});

test('the note keeps the button for the hint beside its first sentence', () => {
  const html = drift.html({ added: [redis] }, T, '<a>Hide hint</a>');
  assert.match(html, /<div class="sl-tpl-lead"><span>Your settings stay\.<\/span><a>Hide hint<\/a><\/div><table/);
});

test('an option without a label shows its target alone', () => {
  const html = drift.html({ gone: [{ name: '', type: 'Variable', target: 'PUID' }] }, T);
  assert.match(html, /<td><code>PUID<\/code><\/td>/);
});

test('words from a template reach the page as text', () => {
  const html = drift.html({ added: [{ name: '<img src=x onerror=alert(1)>', type: 'Variable', target: '"><b>' }] }, T);
  assert.doesNotMatch(html, /<img|<b>/);
  assert.match(html, /&lt;img src=x onerror=alert\(1\)&gt;/);
});

test('a template like the one in CA, or without one there, says so in a line', () => {
  assert.equal(drift.html({ result: 'same' }, T), '<div class="sl-tpl-line">Same options.</div>');
  assert.equal(drift.html({ result: 'none' }, T), '<div class="sl-tpl-line">Nothing to compare.</div>');
});

test('nothing to tell gives no note', () => {
  assert.equal(drift.html(undefined, T), '');
  assert.equal(drift.html({ same: [port] }, T), '');
});

test('an option named after its target shows the target once', () => {
  const html = drift.html({ added: [{ name: 'POSTGRES_DB', type: 'Variable', target: 'POSTGRES_DB' }] }, T);
  assert.match(html, /<td><code>POSTGRES_DB<\/code><\/td>/);
});

const button = (url, words, title, glyph) => `<a href="${url}" title="${title}" data-glyph="${glyph}">${words}</a>`;

test('the template buttons open the file and its history, each with a glyph of its own', () => {
  const html = drift.buttons({ view: 'https://github.com/a/b/blob/main/c.xml', history: 'https://github.com/a/b/commits/main/c.xml' }, T, button);
  assert.equal(html, '<a href="https://github.com/a/b/blob/main/c.xml" title="Template: View" data-glyph="FileText">Template</a>' +
    '<a href="https://github.com/a/b/commits/main/c.xml" title="Template: History" data-glyph="Clock">History</a>');
});

test('a template without a known history keeps the button for the file alone', () => {
  const html = drift.buttons({ view: 'https://example.org/c.xml' }, T, button);
  assert.equal(html, '<a href="https://example.org/c.xml" title="Template: View" data-glyph="FileText">Template</a>');
});

test('a container without a linked template has no template buttons', () => {
  assert.equal(drift.buttons(undefined, T, button), '');
  assert.equal(drift.buttons({ result: 'none' }, T, button), '');
});
