'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const fs = require('node:fs');

const PLUGIN = path.join(__dirname, '..', 'src', 'shiplog', 'usr', 'local', 'emhttp', 'plugins', 'shiplog');
const tokens = require(path.join(PLUGIN, 'scripts', 'token-state.js'));
const words = (lang) => JSON.parse(fs.readFileSync(path.join(PLUGIN, 'lang', lang + '.json'), 'utf8'));
const now = new Date(2026, 11, 23, 12);
const line = (state, lang = 'en') => tokens.line(state, words(lang), lang, now);

test('a token without an expiration date is only called accepted', () => {
  assert.deepEqual(line({ id: 'dockerhub', state: 'valid' }), { tone: 'ok', text: 'Accepted' });
});

test('a distant expiration names the date', () => {
  assert.deepEqual(line({ id: 'github', state: 'valid', expires: new Date(2027, 5, 1, 9).toISOString() }),
    { tone: 'ok', text: 'Valid until June 1, 2027' });
});

test('the last thirty days count down', () => {
  const at = (d, h) => ({ id: 'github', state: 'valid', expires: new Date(2026, 11, d, h).toISOString() });
  assert.deepEqual(line(at(35, 9)), { tone: 'warn', text: 'Expires in 12 days (January 4, 2027)' });
  assert.deepEqual(line(at(35, 9), 'de'), { tone: 'warn', text: 'Läuft in 12 Tagen ab (4. Januar 2027)' });
  assert.equal(line(at(24, 1)).text, 'Expires tomorrow (December 24, 2026)');
});

test('a rejected token and a check without an answer read apart', () => {
  assert.equal(line({ id: 'github', state: 'rejected' }).tone, 'err');
  assert.equal(line({ id: 'github', state: 'unknown' }).tone, 'run');
});
