'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');

const PLUGIN = path.join(__dirname, '..', 'src', 'shiplog', 'usr', 'local', 'emhttp', 'plugins', 'shiplog');
const drift = require(path.join(PLUGIN, 'scripts', 'template-drift.js'));
const words = { tplTitle: 'Newer template', tplLead: 'Your settings stay.', tplAdded: 'New in the template', tplGone: 'Only in your copy',
  tpl: 'Template', tplView: 'View', tplHistory: 'History' };
const T = (k) => words[k];

test('the note lists what the newer template adds and what only the installed one has', () => {
  const html = drift.html({
    added: [{ name: 'Redis host', type: 'Variable', target: 'REDIS_HOST' }],
    gone: [{ name: 'Old cache', type: 'Path', target: '/cache' }],
  }, T);
  assert.match(html, /<h4>.*Newer template<\/h4>/s);
  assert.match(html, /Your settings stay\./);
  assert.match(html, /New in the template.*Redis host.*<code>REDIS_HOST<\/code>.*Only in your copy.*Old cache.*<code>\/cache<\/code>/s);
});

test('a side without options leaves its list out', () => {
  const html = drift.html({ added: [{ name: 'GPU', type: 'Device', target: '/dev/dri' }], gone: null }, T);
  assert.match(html, /New in the template/);
  assert.doesNotMatch(html, /Only in your copy/);
});

test('an option without a label shows its target alone', () => {
  const html = drift.html({ gone: [{ name: '', type: 'Variable', target: 'PUID' }] }, T);
  assert.match(html, /<li><code>PUID<\/code><\/li>/);
});

test('words from a template reach the page as text', () => {
  const html = drift.html({ added: [{ name: '<img src=x onerror=alert(1)>', type: 'Variable', target: '"><b>' }] }, T);
  assert.doesNotMatch(html, /<img|<b>/);
  assert.match(html, /&lt;img src=x onerror=alert\(1\)&gt;/);
});

test('nothing to tell gives no note', () => {
  assert.equal(drift.html(null, T), '');
  assert.equal(drift.html({ added: [], gone: [] }, T), '');
});

test('an option named after its target shows the target once', () => {
  const html = drift.html({ added: [{ name: 'POSTGRES_DB', type: 'Variable', target: 'POSTGRES_DB' }] }, T);
  assert.match(html, /<li><code>POSTGRES_DB<\/code><\/li>/);
});

const button = (url, words, title) => `<a href="${url}" title="${title}">${words}</a>`;

test('the template row links the file and its history', () => {
  const html = drift.links({ view: 'https://github.com/a/b/blob/main/c.xml', history: 'https://github.com/a/b/commits/main/c.xml' }, T, button);
  assert.match(html, /Template<.*blob\/main\/c\.xml" title="Template: View">View<.*commits\/main\/c\.xml" title="Template: History">History</s);
});

test('a template without a known history links the file alone', () => {
  const html = drift.links({ view: 'https://example.org/c.xml' }, T, button);
  assert.match(html, />View</);
  assert.doesNotMatch(html, /History/);
});

test('a template without an address gives no row', () => {
  assert.equal(drift.links(null, T, button), '');
  assert.equal(drift.links({ added: [] }, T, button), '');
});
