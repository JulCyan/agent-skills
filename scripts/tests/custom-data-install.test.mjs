import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { cp, mkdtemp, rm, readFile, mkdir, writeFile, chmod } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';

const exec = promisify(execFile);
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
test('custom data copied Skill plans mixed resources outside provider and cannot execute snapshot', async (t) => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), 'custom-data-install-'));
  t.after(() => rm(tmp, { recursive: true, force: true }));
  const skill = path.join(tmp, 'installed');
  await cp(path.join(root, 'skills/shopify-custom-data-sync'), skill, { recursive: true });
  const wrapper = path.join(skill, 'scripts/custom-data-sync.sh');
  const examples = path.join(skill, 'assets/examples');
  const env = { ...process.env, CUSTOM_DATA_SYNC_BINARY: '', GOFLAGS: '-invalid-inherited', GOWORK: '/invalid/workspace', GOOS: 'invalid-target' };
  const options = { cwd: tmp, env };
  await assert.rejects(exec(wrapper, ['plan', '--snapshot', '', '--out', 'invalid', '--format', 'text'], options),
    (e) => e.code === 2 && e.stdout.includes('USAGE_ERROR') && e.stdout.includes('--snapshot'));
  const { stdout } = await exec(wrapper, ['plan', '--input', path.join(examples, 'desired.json'),
    '--snapshot', path.join(examples, 'snapshot.json'), '--stores-config', path.join(examples, 'stores.json'),
    '--stores', 'store-a', '--out', 'run', '--format', 'json'], options);
  const plan = JSON.parse(stdout);
  assert.equal(plan.status, 'PLANNED');
  assert.doesNotMatch(plan.nextAction, /apply|execute/i);
  const text = await exec(wrapper, ['inspect', '--plan', 'run/plan.json', '--format', 'text'], options);
  for (const value of ['store-a', 'custom.care', 'Old care', 'Hand wash', 'faq', 'shipping', 'answer', 'Ships in two days.']) {
    assert.ok(text.stdout.includes(value), text.stdout);
  }
  assert.doesNotMatch(text.stdout, /Preserve this field/);
  const saved = JSON.parse(await readFile(path.join(tmp, 'run/plan.json'), 'utf8'));
  assert.equal(saved.executable, false);
  assert.deepEqual(new Set(saved.operations.map((x) => x.resource.kind)), new Set(['metafield', 'metaobject']));
  const inspection = await exec(wrapper, ['inspect', '--plan', 'run/plan.json', '--format', 'json'], options);
  assert.equal(JSON.parse(inspection.stdout).planSHA, plan.planSHA);
  await assert.rejects(exec(wrapper, ['readback', '--plan', 'run/plan.json', '--snapshot='], options),
    (e) => e.code === 2 && JSON.parse(e.stdout).status === 'USAGE_ERROR');
  await assert.rejects(exec(wrapper, ['readback', '--plan', 'run/plan.json',
    '--snapshot', path.join(examples, 'snapshot.json')], options),
    (e) => e.code === 1 && JSON.parse(e.stdout).status === 'MISMATCH');
  await assert.rejects(exec(wrapper, ['apply', '--plan', 'run/plan.json', '--execute', '--expect-plan', plan.planSHA, '--format', 'json'], options),
    (e) => e.code === 3 && JSON.parse(e.stdout).status === 'BLOCKED' && !JSON.parse(e.stdout).nextAction.includes('apply preview'));
  await assert.rejects(exec(wrapper, ['plan', '--input', path.join(examples, 'desired.json'),
    '--stores-config', path.join(examples, 'stores.json'), '--stores', 'store-a', '--out', 'missing'],
    { ...options, env: { ...env, CUSTOM_DATA_TOKEN_A: '' } }),
    (e) => e.code === 2 && JSON.parse(e.stdout).status === 'NEEDS_SETUP' && e.stdout.includes('CUSTOM_DATA_TOKEN_A'));
});

test('custom data launcher preserves argv and exit, and fails closed without a toolchain', async (t) => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), 'custom-data-launcher-'));
  t.after(() => rm(tmp, { recursive: true, force: true }));
  const wrapper = path.join(root, 'skills/shopify-custom-data-sync/scripts/custom-data-sync.sh');
  const empty = path.join(tmp, 'empty-path');
  await mkdir(empty);
  const env = { ...process.env, PATH: empty, CUSTOM_DATA_SYNC_BINARY: '' };
  await assert.rejects(exec(wrapper, ['--help'], { cwd: tmp, env }),
    (e) => e.code === 2 && JSON.parse(e.stdout).status === 'NEEDS_SETUP');
  await assert.rejects(exec(wrapper, ['--help'], { cwd: tmp, env: { ...env, CUSTOM_DATA_SYNC_BINARY: path.join(tmp, 'missing') } }),
    (e) => e.code === 2 && JSON.parse(e.stdout).reason === 'trusted-binary-not-executable');
  const trusted = path.join(tmp, 'trusted executor');
  await writeFile(trusted, '#!/bin/sh\nprintf "%s\\n" "$CUSTOM_DATA_SYNC_CALLER_CWD" "$@"\nexit 7\n');
  await chmod(trusted, 0o700);
  await assert.rejects(exec(wrapper, ['inspect', 'a b', 'literal$argument'], { cwd: tmp, env: { ...env, CUSTOM_DATA_SYNC_BINARY: trusted } }),
    (e) => e.code === 7 && e.stdout.endsWith('inspect\na b\nliteral$argument\n'));
});
