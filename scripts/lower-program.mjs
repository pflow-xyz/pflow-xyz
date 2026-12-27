#!/usr/bin/env node
// Lower a program of another language to a catalog net, with that language's own tool, and write what made it down
// (docs/roadmap-rubric.md item 3.3). One language so far: BeatScript, whose `beatscript net` does the lowering.
//
//   node scripts/lower-program.mjs --beatscript CLI --checkout DIR [--check]
//
// CLI is a `beatscript` built from DIR, a clean checkout of github.com/stackdump/beatscript. For each program below it writes
//   public/catalog/nets/teach-NAME.jsonld   the net, as `beatscript net --bare` prints it, keys sorted as catalog files are
//   public/catalog/programs/NAME.beatscript the program, byte for byte
//   public/catalog/programs.json            which commit made the net, both content IDs, and what the net leaves out
// With --check nothing is written: the files must be what the tool makes. Then `make catalog` adds the net to the index.
// The net is never edited by hand: cmd/webserver/catalog_programs_test.go holds it to its content ID.
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const PROGRAMS = { 'lost-outro': 'crates/beatscript-api/tests/fixtures/pflow/lost-outro.beatscript' };
const REPO = 'https://github.com/stackdump/beatscript';
const ABOUT = 'Programs whose nets are in the catalog. A net here is what the language\'s own tool makes of the program (made_by, at commit): nobody drew it, and its labels are the program\'s own words. program_cid names the program by its canonical text, as its language does; cid names the net. left_out is the tool\'s own list of what the net does not say, so an answer about the net is about the structure of the program as written, not about how it sounds. Written by scripts/lower-program.mjs: do not edit by hand.';

const arg = (name) => { const i = process.argv.indexOf(name); return i < 0 ? '' : process.argv[i + 1]; };
const [cli, checkout, check] = [arg('--beatscript'), arg('--checkout'), process.argv.includes('--check')];
if (!cli || !checkout) { console.error('usage: lower-program.mjs --beatscript CLI --checkout DIR [--check]'); process.exit(2); }
const root = join(dirname(fileURLToPath(import.meta.url)), '..', 'public', 'catalog');
const git = (...a) => execFileSync('git', ['-C', checkout, ...a], { encoding: 'utf8' }).trim();
if (git('status', '--porcelain', '--untracked-files=no')) { console.error(`${checkout} has changes: the commit would not name what made the net`); process.exit(1); }
const commit = git('rev-parse', 'HEAD');

const sorted = (v) => Array.isArray(v) ? v.map(sorted) : v && typeof v === 'object' ? Object.fromEntries(Object.keys(v).sort().map((k) => [k, sorted(v[k])])) : v;
const text = (v) => JSON.stringify(sorted(v), null, 2) + '\n';
const net = (file, ...more) => JSON.parse(execFileSync(resolve(cli), ['net', ...more, '--file', file], { encoding: 'utf8' }));

let stale = 0;
const put = (name, body) => {
  const path = join(root, name);
  if (check) {
    let have = '';
    try { have = readFileSync(path, 'utf8'); } catch { /* reported below */ }
    if (have !== body) { stale++; console.error(`public/catalog/${name} is not what ${commit.slice(0, 7)} makes`); }
    return;
  }
  mkdirSync(dirname(path), { recursive: true });
  writeFileSync(path, body);
  console.log(`wrote public/catalog/${name}`);
};

const programs = Object.entries(PROGRAMS).map(([id, path]) => {
  const source = readFileSync(join(checkout, path), 'utf8');
  const made = net(join(checkout, path));
  put(`nets/teach-${id}.jsonld`, text(net(join(checkout, path), '--bare')));
  put(`programs/${id}.beatscript`, source);
  return {
    id, language: 'BeatScript', file: `catalog/programs/${id}.beatscript`, sha256: createHash('sha256').update(source).digest('hex'),
    source: `${REPO}/blob/${commit}/${path}`, commit, made_by: 'beatscript net --bare',
    program_cid: made.program, cid: made.cid, seal_version: made.sealing, net: `catalog/nets/teach-${id}.jsonld`,
    left_out: made.left_out.map(({ what, why }) => ({ what, why })),
  };
});
put('programs.json', text({ about: ABOUT, programs }));
if (check && !stale) console.log(`${programs.length} program(s): the files are what beatscript ${commit.slice(0, 7)} makes`);
process.exit(stale ? 1 : 0);
