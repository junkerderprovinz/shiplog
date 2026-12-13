// GlimStone's files are read at the release a plugin names, even after that release's tag was
// folded into the next minor.
const test = require('node:test');
const assert = require('node:assert/strict');
const { glimstoneFile } = require('./glimstone-source');

test('a tagged release is read at its tag', async () => {
  const got = await glimstoneFile('5.0.5', 'packages/core/src/notifyProviders.ts');
  assert.equal(got.ref, 'v5.0.5');
  assert.match(got.body.toString(), /NOTIFY_PROVIDERS/);
});

test('a release whose tag was folded away is read at the commit npm keeps for it', async () => {
  const got = await glimstoneFile('5.0.6', 'packages/core/src/notifyProviders.ts');
  assert.equal(got.ref, '3027dc89cab744555f6011dbe78f40fb2e53dc04');
  assert.match(got.body.toString(), /NOTIFY_PROVIDERS/);
});

test('a release that never was says so', async () => {
  await assert.rejects(glimstoneFile('0.0.1', 'packages/core/src/notifyProviders.ts'), /GlimStone 0\.0\.1 has no packages\/core\/src\/notifyProviders\.ts/);
});
