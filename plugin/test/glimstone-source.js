// GlimStone's own files at a release, for the checks that hold a copy or a catalog to them. A
// release is read at its tag, or on its rel/ branch until it is tagged. Once its tag is gone,
// because its patches were folded into the next minor, it is read at the commit npm keeps as the
// one the version was published from.
async function glimstoneFile(version, file) {
  const raw = (ref) => `https://raw.githubusercontent.com/junkerderprovinz/glimstone/${ref}/${file}`;
  for (const ref of [`v${version}`, `rel/${version}`]) {
    const res = await fetch(raw(ref));
    if (res.ok) return { ref, body: Buffer.from(await res.arrayBuffer()) };
    if (res.status !== 404) throw new Error(`${raw(ref)} answered ${res.status}`);
  }
  const meta = await fetch(`https://registry.npmjs.org/@glimstone/core/${version}`);
  const head = meta.ok ? (await meta.json()).gitHead : '';
  if (head) {
    const res = await fetch(raw(head));
    if (res.ok) return { ref: head, body: Buffer.from(await res.arrayBuffer()) };
  }
  throw new Error(`GlimStone ${version} has no ${file} at its tag, on its rel/ branch or at the commit npm names`);
}

module.exports = { glimstoneFile };
