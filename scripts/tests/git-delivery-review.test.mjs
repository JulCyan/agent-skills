import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import test from 'node:test';

const example = new URL('../../docs/examples/git-delivery-review.mjs', import.meta.url);

function fixture(t, format = 'sha1') {
  const root = mkdtempSync(path.join(tmpdir(), 'git review-'));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const repo = path.join(root, 'sample repo');
  mkdirSync(repo);
  const script = path.join(root, 'copy.mjs');
  copyFileSync(example, script);
  const git = (args, input) => execFileSync('git', [
    '-c', 'user.name=Example', '-c', 'user.email=example.invalid', ...args,
  ], { cwd: repo, input, encoding: 'utf8', env: { PATH: process.env.PATH } }).trim();
  git(['init', '--quiet', '--object-format=' + format]);
  function commit(files, message, parent) {
    const entries = files.map(([name, value, mode = '100644']) => {
      const id = git(['hash-object', '-w', '--stdin'], value);
      return mode + ' blob ' + id + '\t' + name + '\0';
    });
    const tree = git(['mktree', '-z'], entries.join(''));
    return git(['commit-tree', tree, ...(parent ? ['-p', parent] : []), '-m', message]);
  }

  function run(base, reviewed, target, code, extra = []) {
    const result = spawnSync(process.execPath, [
      script, '--repo', repo, '--base', base, '--reviewed', reviewed, '--target', target, ...extra,
    ], { cwd: root, encoding: 'utf8' });
    assert.equal(result.stderr, '');
    assert.equal(result.status, code, result.stdout);
    for (const value of [root, base, reviewed, target, 'sample-name', 'sample-message']) {
      assert.ok(!result.stdout.includes(value));
    }
    return JSON.parse(result.stdout);
  }
  return { repo, git, commit, run };
}

test('an independently copied command separates rewritten history, exact matches and extra paths', (t) => {
  const { repo, git, commit, run } = fixture(t);
  const base = commit([['old', 'one']], 'start');
  const files = [['renamed\nfile', 'one'], ['sample-name\t字', 'two']];
  const reviewed = commit(files, 'sample-message', base);
  const replay = commit(files, 'replayed', base);
  const later = commit([...files, ['extra', 'other']], 'more', replay);
  writeFileSync(path.join(repo, 'local'), 'keep');
  git(['add', 'local']);
  const index = path.join(repo, '.git/index');
  const before = readFileSync(index);
  const expected = {
    status: 'MATCH', reviewedIsAncestor: false, reviewedPaths: 3,
    matchingPaths: 3, differingPaths: 0, extraPaths: 0,
  };
  assert.deepEqual(run(base, reviewed, replay, 0), expected);
  assert.deepEqual(run(base, reviewed, reviewed, 0), { ...expected, reviewedIsAncestor: true });
  assert.deepEqual(run(base, reviewed, later, 1), { ...expected, status: 'EXTRA_PATHS', extraPaths: 1 });
  assert.deepEqual(readFileSync(index), before);
  assert.deepEqual(readdirSync(repo).sort(), ['.git', 'local']);
  assert.equal(readFileSync(path.join(repo, 'local'), 'utf8'), 'keep');
});

test('a reachable change may be reverted or have only its mode changed', (t) => {
  const { commit, run } = fixture(t, 'sha256');
  const base = commit([['sample-name', 'old']], 'start');
  const reviewed = commit([['sample-name', 'new'], ['tool', 'script'], ['kept', 'text']], 'review', base);
  const target = commit([
    ['sample-name', 'old'], ['tool', 'script', '100755'], ['kept', 'text'], ['other', 'extra'],
  ], 'later', reviewed);
  assert.deepEqual(run(base, reviewed, target, 1), {
    status: 'DIFFERENCES', reviewedIsAncestor: true, reviewedPaths: 3,
    matchingPaths: 1, differingPaths: 2, extraPaths: 1,
  });
});

test('path comparison needs no blobs and keeps non-UTF-8 path bytes distinct', (t) => {
  const { git, commit, run } = fixture(t);
  const base = commit([], 'base');
  const entry = (byte) => Buffer.concat([
    Buffer.from('100644 blob ' + 'b'.repeat(40) + '\t'), Buffer.from([byte, 0]),
  ]);
  const tree = git(['mktree', '-z', '--missing'], Buffer.concat([entry(0xfe), entry(0xff)]));
  const reviewed = git(['commit-tree', tree, '-p', base, '-m', 'two names']);
  const result = run(base, reviewed, base, 1);
  assert.equal(result.status, 'DIFFERENCES');
  assert.equal(result.differingPaths, 2);
});

test('invalid IDs, unrelated commits, empty changes and shallow history cannot pass', (t) => {
  const { repo, commit, run } = fixture(t);
  const base = commit([], 'start');
  const reviewed = commit([['sample-name', 'value']], 'review', base);
  const unrelated = commit([], 'different root');
  for (const [target, reason] of [
    ['--help', 'invalid-input'], ['f'.repeat(40), 'commit-unavailable'], [unrelated, 'invalid-base'],
  ]) {
    assert.deepEqual(run(base, reviewed, target, 2), { status: 'INCOMPLETE', reason });
  }
  assert.equal(run(base, reviewed, reviewed, 2, ['--base', base]).reason, 'invalid-input');
  assert.equal(run(base, base, reviewed, 2).reason, 'empty-scope');
  writeFileSync(path.join(repo, '.git/shallow'), base + '\n');
  assert.equal(run(base, reviewed, reviewed, 2).reason, 'shallow-history');
});
