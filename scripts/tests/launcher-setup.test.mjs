import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { chmod, mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';

const exec = promisify(execFile);
const skills = fileURLToPath(new URL('../../skills/', import.meta.url));
const media = path.join(skills, 'shopify-media-sync/scripts/shopify-media-sync.sh');
const webperf = path.join(skills, 'web-performance-lab/scripts/webperf');
const syncTools = [
  [media, 'SHOPIFY_MEDIA_SYNC_BINARY'],
  [path.join(skills, 'shopify-custom-data-sync/scripts/custom-data-sync.sh'), 'CUSTOM_DATA_SYNC_BINARY'],
  [path.join(skills, 'theme-template-sync/scripts/theme-template-sync.sh'), 'THEME_TEMPLATE_SYNC_BINARY'],
];

async function caller(t) {
  const cwd = await mkdtemp(path.join(os.tmpdir(), 'caller with spaces-'));
  t.after(() => rm(cwd, { recursive: true, force: true }));
  return cwd;
}

async function expectSetup(wrapper, cwd, env, hint) {
  await assert.rejects(exec(wrapper, ['--help'], { cwd, env }), (error) => {
    assert.equal(error.code, 2);
    assert.equal(error.stderr, '');
    assert.equal(JSON.parse(error.stdout).status, 'NEEDS_SETUP');
    assert.match(error.stdout, hint);
    assert.ok(!error.stdout.includes(cwd));
    return true;
  });
}

test('missing Node returns JSON and the minimum version even with an empty PATH', async (t) => {
  const cwd = await caller(t);
  await expectSetup(media, cwd, { PATH: cwd }, /20\.19/);
  await expectSetup(webperf, cwd, { PATH: cwd }, /22\.19/);
});

test('sync launchers reject a directory as a trusted executable', async (t) => {
  const cwd = await caller(t);
  for (const [wrapper, key] of syncTools) {
    await expectSetup(wrapper, cwd, { ...process.env, [key]: cwd }, /trusted-binary-not-executable/);
  }
});

test('a bare trusted path runs the file in the caller directory and preserves exit status', async (t) => {
  const cwd = await caller(t);
  const binary = path.join(cwd, 'trusted');
  await writeFile(binary, '#!/bin/sh\nprintf "executor\\n"\nexit 7\n');
  await chmod(binary, 0o700);
  for (const [wrapper, key] of syncTools) {
    await assert.rejects(exec(wrapper, ['--help'], { cwd, env: { ...process.env, [key]: 'trusted' } }),
      (error) => error.code === 7 && error.stdout === 'executor\n' && error.stderr === '');
  }
});

test('media build errors carry a stable reason without relaying compiler output', async (t) => {
  const cwd = await caller(t);
  const bin = path.join(cwd, 'bin');
  await mkdir(bin);
  const go = path.join(bin, 'go');
  await writeFile(go, '#!/bin/sh\nif [ "$1" = version ]; then exit 0; fi\necho "$PWD" >&2\nexit 1\n');
  await chmod(go, 0o700);
  await expectSetup(media, cwd, {
    ...process.env, PATH: bin + path.delimiter + process.env.PATH,
    SHOPIFY_MEDIA_SYNC_CACHE_DIR: cwd, SHOPIFY_MEDIA_SYNC_BINARY: '',
  }, /bundled-go-build-failed/);
});
