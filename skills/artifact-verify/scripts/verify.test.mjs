import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { createHash } from 'node:crypto';
import { link, mkdir, mkdtemp, readFile, readdir, rm, symlink, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';

const exec = promisify(execFile);
const script = fileURLToPath(new URL('./verify.mjs', import.meta.url));
const pair = ['--expected', 'reviewed', '--actual', 'received'];

async function workspace(t) {
  const cwd = await mkdtemp(path.join(os.tmpdir(), 'sample build-'));
  t.after(() => rm(cwd, { recursive: true, force: true }));
  return cwd;
}

async function run(cwd, args, exitCode) {
  const result = await exec(process.execPath, [script, ...args], { cwd }).catch((error) => error);
  assert.equal(result.stderr, '');
  assert.equal(result.code ?? 0, exitCode);
  assert.ok(!result.stdout.includes(cwd));
  const output = JSON.parse(result.stdout);
  assert.equal(output.status, ['MATCH', 'DIFFERENT', 'BLOCKED'][exitCode]);
  return output;
}

async function tree(cwd, files) {
  for (const [name, content] of Object.entries(files)) {
    const target = path.join(cwd, name);
    await mkdir(path.dirname(target), { recursive: true });
    await writeFile(target, content);
  }
}

test('checks binary files by bytes, including a supplied uppercase digest, without writing', async (t) => {
  const cwd = await workspace(t);
  const bytes = Buffer.from([255, 13, 10, 0]);
  const hash = createHash('sha256').update(bytes).digest('hex');
  await tree(cwd, { reviewed: bytes, received: bytes });
  assert.equal((await run(cwd, pair, 0)).actualSHA256, hash);
  await run(cwd, ['--actual', 'received', '--sha256', hash.toUpperCase()], 0);
  await run(cwd, ['--actual', 'received', '--sha256', 'a'.repeat(64)], 1);
  await writeFile(path.join(cwd, 'received'), Buffer.from([255, 10, 0]));
  await run(cwd, pair, 1);
  assert.deepEqual(await readFile(path.join(cwd, 'reviewed')), bytes);
  assert.deepEqual((await readdir(cwd)).sort(), ['received', 'reviewed']);
});

test('reports exact file set differences and only discloses relative names on request', async (t) => {
  const cwd = await workspace(t);
  await tree(cwd, {
    'reviewed/folder/示例.txt': 'original', 'received/folder/示例.txt': 'original',
    'reviewed/space here': 'content', 'received/space here': 'content',
  });
  await run(cwd, pair, 0);
  await tree(cwd, {
    'reviewed/old.txt': 'old', 'received/new.txt': 'new',
    'received/folder/示例.txt': 'modified', 'received/space here': 'content\r\n',
  });
  const summary = await run(cwd, pair, 1);
  assert.deepEqual(summary.counts, { unchanged: 0, missing: 1, extra: 1, changed: 2 });
  assert.doesNotMatch(JSON.stringify(summary), /示例|space here|old.txt|new.txt|modified/);
  const details = await run(cwd, [...pair, '--show-paths'], 1);
  assert.deepEqual(details.differences, [
    { path: 'folder/示例.txt', kind: 'changed' },
    { path: 'new.txt', kind: 'extra' },
    { path: 'old.txt', kind: 'missing' },
    { path: 'space here', kind: 'changed' },
  ]);
  assert.equal(details.truncated, false);
});

test('truncation preserves totals and ordering', async (t) => {
  const cwd = await workspace(t);
  await tree(cwd, { 'reviewed/keep': 'ok', 'received/keep': 'ok' });
  for (let i = 100; i >= 0; i--) await writeFile(path.join(cwd, 'received', String(i)), '');
  const result = await run(cwd, [...pair, '--show-paths'], 1);
  assert.equal(result.counts.extra, 101);
  assert.equal(result.counts.unchanged, 1);
  assert.equal(result.truncated, true);
  assert.equal(result.differences.length, 100);
  assert.equal(result.differences[0].path, '0');
});

test('invalid, missing, empty, nested and aliased inputs do not establish equality', async (t) => {
  const cwd = await workspace(t);
  await tree(cwd, { 'reviewed/file': 'a' });
  await mkdir(path.join(cwd, 'received'));
  await link(path.join(cwd, 'reviewed/file'), path.join(cwd, 'alias'));
  for (const args of [
    [], [...pair, '--actual', 'other'], [...pair, '--sha256', 'b'.repeat(64)],
    ['--actual', 'reviewed/file', '--sha256', 'not-a-hash'],
    ['--actual', 'reviewed', '--sha256', 'a'.repeat(64)],
    ['--expected', 'reviewed/file', '--actual', 'alias'],
    ['--expected', 'reviewed/file', '--actual', 'absent'],
    ['--expected', 'reviewed/file', '--actual', 'received'],
    ['--expected', 'reviewed', '--actual', './reviewed'],
    ['--expected', '.', '--actual', 'reviewed'],
    [...pair, '--unknown'], pair,
  ]) assert.ok((await run(cwd, args, 2)).reason);
});

test('links and protected names stop the whole comparison without exposing their paths', async (t) => {
  const cwd = await workspace(t);
  await tree(cwd, { 'reviewed/file': 'ok', 'received/file': 'ok' });
  await symlink('file', path.join(cwd, 'received', 'test-link'));
  assert.equal((await run(cwd, pair, 2)).reason, 'link-not-allowed');
  await rm(path.join(cwd, 'received', 'test-link'));
  await symlink('reviewed', path.join(cwd, 'alias'), 'dir');
  await run(cwd, ['--expected', 'alias', '--actual', 'received'], 2);
  await mkdir(path.join(cwd, 'received', '.ssh'));
  const result = await run(cwd, [...pair, '--show-paths'], 2);
  assert.equal(result.reason, 'protected-name');
  assert.doesNotMatch(JSON.stringify(result), /\.ssh|file/);
});

test('explicit paths cannot select protected parent directories or shared files under a new name', async (t) => {
  const cwd = await workspace(t);
  await tree(cwd, { 'reviewed/file': 'a', 'received/file': 'a', '.git/example': 'a' });
  const result = await run(cwd, ['--expected', 'reviewed/file', '--actual', '.git/example'], 2);
  assert.equal(result.reason, 'protected-name');
  await link(path.join(cwd, 'reviewed/file'), path.join(cwd, 'received/renamed'));
  assert.equal((await run(cwd, pair, 2)).reason, 'same-input');
});
