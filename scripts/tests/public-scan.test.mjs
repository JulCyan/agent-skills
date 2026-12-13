import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { mkdtemp, mkdir, readFile, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';

import { loadPolicy, scanGitIndex, scanMetadataText, scanPaths } from '../scan-public.mjs';

const execFileAsync = promisify(execFile);

const policyPath = new URL('../../config/public-scan-policy.json', import.meta.url);

async function fixture(files) {
  const root = await mkdtemp(path.join(os.tmpdir(), 'agent-skills-public-scan-'));
  for (const [relativePath, body] of Object.entries(files)) {
    const target = path.join(root, relativePath);
    await mkdir(path.dirname(target), { recursive: true });
    await writeFile(target, body);
  }
  return root;
}

test('clean generic public content passes', async () => {
  const root = await fixture({
    'skills/example/SKILL.md': 'Generic Shopify media workflow\n',
    'config/stores.config.json': '{"stores":[{"id":"store-us"}]}\n',
  });

  const findings = await scanPaths(root, await loadPolicy(policyPath));
  assert.deepEqual(findings, []);
});

test('operator-supplied forbidden token is matched without storing it in policy', async () => {
  const forbidden = 'example-sensitive-brand';
  const root = await fixture({ 'README.md': `owner=${forbidden}\n` });
  const policyBody = await readFile(policyPath, 'utf8');

  const findings = await scanPaths(root, await loadPolicy(policyPath), {
    forbiddenTokens: [forbidden],
  });
  assert.equal(findings.length, 1);
  assert.equal(findings[0].rule, 'operator-forbidden-token');
  assert.equal(findings[0].path, 'README.md');
  assert.ok(!JSON.stringify(findings).includes(forbidden));
  assert.ok(!policyBody.includes(forbidden));
});

test('operator forbidden values match multi-word content and tracked path names', async () => {
  const forbidden = 'private project name';
  const root = await fixture({
    'notes/content.md': `owned by ${forbidden}\n`,
    'notes/private project name/placeholder.md': 'generic\n',
  });
  const findings = await scanPaths(root, await loadPolicy(policyPath), {
    forbiddenTokens: [forbidden],
  });
  assert.deepEqual(findings, [
    { path: '<redacted>', rule: 'operator-forbidden-token' },
    { path: 'notes/content.md', rule: 'operator-forbidden-token' },
  ]);
});

test('Git index scan includes tracked files under filesystem-ignored directories', async () => {
  const forbidden = 'private-project';
  const root = await fixture({ '.cache/tracked.txt': `${forbidden}\n` });
  await execFileAsync('git', ['init', '--quiet'], { cwd: root });
  await execFileAsync('git', ['add', '-f', '.cache/tracked.txt'], { cwd: root });

  const findings = await scanGitIndex(root, await loadPolicy(policyPath), {
    forbiddenTokens: [forbidden],
  });
  assert.deepEqual(findings, [
    { path: '.cache/tracked.txt', rule: 'operator-forbidden-token' },
  ]);
});

test('filesystem scan ignores local review artifacts', async () => {
  const syntheticEmail = ['reviewer', 'example.test'].join('@');
  const root = await fixture({
    '.superpowers/sdd/review.diff': `synthetic fixture ${syntheticEmail}\n`,
  });

  const findings = await scanPaths(root, await loadPolicy(policyPath));
  assert.deepEqual(findings, []);
});

test('external PR metadata is scanned without treating SSH remotes as email', async () => {
  const forbidden = 'private-project';
  const findings = scanMetadataText(
    '<github-event>',
    JSON.stringify({
      title: `review ${forbidden}`,
      ssh_url: ['git', 'github.com:Example/repo.git'].join('@'),
    }),
    await loadPolicy(policyPath),
    [forbidden],
  );
  assert.deepEqual(findings, [
    { path: '<github-event>', rule: 'operator-forbidden-token' },
  ]);
});

test('credential-shaped values are rejected without echoing the value', async () => {
  const shaped = ['sh', 'pat', '_do-not-store-provider-shaped-fixture'].join('');
  // Use an ordinary name so the scanner exercises the content rule.
  const root = await fixture({ 'testdata/sample.txt': `${shaped}\n` });

  const findings = await scanPaths(root, await loadPolicy(policyPath));
  assert.equal(findings[0].rule, 'credential-pattern');
  assert.ok(!JSON.stringify(findings).includes(shaped));
});

test('personal absolute paths, real-looking target ids, and internal evidence roots are rejected', async () => {
  const personalPath = ['/Us', 'ers/example/work/project'].join('');
  const internalRoot = ['.tre', 'llis/tasks/change/evidence.json'].join('');
  const targetID = ['preview_theme_id=', '1829', '00000001'].join('');
  const root = await fixture({
    'notes/path.txt': personalPath,
    'notes/target.txt': targetID,
    'notes/evidence.txt': internalRoot,
  });

  const findings = await scanPaths(root, await loadPolicy(policyPath));
  assert.deepEqual(
    findings.map((finding) => finding.rule).sort(),
    ['internal-evidence-path', 'personal-absolute-path', 'real-target-id'],
  );
});

test('provider rejects a local-source skills lock', async () => {
  const root = await fixture({
    'skills-lock.json': JSON.stringify({
      version: 1,
      skills: {
        example: {
          source: '/private/tmp/provider-export',
          sourceType: 'local',
          computedHash: 'a'.repeat(64),
        },
      },
    }),
  });

  const findings = await scanPaths(root, await loadPolicy(policyPath));
  assert.deepEqual(findings, [
    { path: 'skills-lock.json', rule: 'provider-local-skill-lock' },
  ]);
});

test('provider accepts a reconstructable GitHub skills lock', async () => {
  const root = await fixture({
    'skills-lock.json': JSON.stringify({
      version: 1,
      skills: {
        example: {
          source: 'ExampleOrg/example-skills',
          sourceType: 'github',
          sourceUrl: 'https://github.com/ExampleOrg/example-skills.git',
          ref: 'v1.2.3',
          skillPath: 'skills/example',
          computedHash: 'b'.repeat(64),
        },
      },
    }),
  });

  assert.deepEqual(await scanPaths(root, await loadPolicy(policyPath)), []);
});

test('provider rejects a malformed skills lock', async () => {
  const root = await fixture({ 'skills-lock.json': '{"version":1}' });

  const findings = await scanPaths(root, await loadPolicy(policyPath));
  assert.deepEqual(findings, [
    { path: 'skills-lock.json', rule: 'invalid-project-skill-lock' },
  ]);
});

test('path checks cover binary files and avoid exposing identifiers in any finding', async () => {
  const email = ['author', 'example.test'].join('@');
  const root = await fixture({
    ['alpha/' + email + '.bin']: Buffer.from([0, 1]),
    'beta/ＤＥＭＯ-SCOPE/data.bin': Buffer.from([0, 2]),
    'gamma/demo-scope/readme.md': 'ordinary content',
  });
  await execFileAsync('git', ['init', '--quiet'], { cwd: root });
  await execFileAsync('git', ['add', '.'], { cwd: root });
  for (const scan of [scanPaths, scanGitIndex]) {
    const findings = await scan(root, await loadPolicy(policyPath), { forbiddenTokens: ['demo-scope'] });
    assert.deepEqual(new Set(findings.map((item) => item.rule)), new Set(['personal-email', 'operator-forbidden-token']));
    assert.ok(findings.every((item) => item.path === '<redacted>'));
  }
});

test('sensitive parent names block worktree reads and hide the path', async () => {
  const root = await fixture({ 'samples/ＳＥＣＲＥＴＳ/guide.md': 'synthetic-marker' });
  const findings = await scanPaths(root, await loadPolicy(policyPath), {
    forbiddenTokens: ['synthetic-marker'],
  });
  assert.deepEqual(findings, [{ path: '<redacted>', rule: 'forbidden-sensitive-file' }]);
});

test('sensitive names and tracked run artifacts are blocked before requesting their blobs', async () => {
  const root = await fixture({});
  await execFileAsync('git', ['init', '--quiet'], { cwd: root });
  // Register unavailable objects. Reading any of them would fail the test.
  for (const file of [
    '.runtime/run/result.json', '.codex/sessions/example.jsonl', 'example/credentials.json',
    'example/secrets/data.json', 'nested/.env.local/readme', 'cookies.txt', 'testdata/token.txt',
  ]) {
    await execFileAsync('git', ['update-index', '--add', '--info-only', '--cacheinfo',
      '100644', 'd'.repeat(40), file], { cwd: root });
  }
  const findings = await scanGitIndex(root, await loadPolicy(policyPath));
  assert.deepEqual(new Set(findings.map((item) => item.rule)), new Set(['internal-evidence-path', 'forbidden-sensitive-file']));
  assert.ok(findings.every((item) => item.path === '<redacted>'));
});

test('metadata recognizes Linux paths, JSON IDs, custom data IDs and emails followed by punctuation', async () => {
  const policy = await loadPolicy(policyPath);
  for (const [value, rule] of [
    [['/ho', 'me/demo/project'].join(''), 'personal-absolute-path'],
    [JSON.stringify({ themeId: '4'.repeat(12) }), 'real-target-id'],
    ['gid://shopify/Metaobject/' + '4'.repeat(10), 'real-target-id'],
    [['author', 'example.test: review'].join('@'), 'personal-email'],
  ]) {
    assert.deepEqual(scanMetadataText('<pr>', value, policy), [{ path: '<pr>', rule }]);
  }
});

test('incomplete CLI scans return a failure without disclosing the input path', async () => {
  const root = await fixture({});
  await assert.rejects(
    execFileAsync(process.execPath, [
      fileURLToPath(new URL('../scan-public.mjs', import.meta.url)), '--root', path.join(root, 'missing'),
    ]),
    (error) => {
      assert.equal(error.code, 1);
      assert.equal(error.stdout, '');
      assert.deepEqual(JSON.parse(error.stderr), { status: 'BLOCKED', reason: 'scan-incomplete' });
      return true;
    },
  );
});
