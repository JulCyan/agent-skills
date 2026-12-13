import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import fs, { mkdtemp, mkdir, readFile, rm, symlink, writeFile } from 'node:fs/promises';
import { syncBuiltinESMExports } from 'node:module';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';

import {
  computeSkillFolderHash,
  verifyInstalledSkill,
} from '../verify-installed-skill.mjs';

const execFileAsync = promisify(execFile);
const scriptPath = fileURLToPath(new URL('../verify-installed-skill.mjs', import.meta.url));

async function temporaryDirectory(t, prefix = 'agent-skills-verifier-') {
  const directory = await mkdtemp(path.join(os.tmpdir(), prefix));
  t.after(() => rm(directory, { recursive: true, force: true }));
  return directory;
}

async function writeTree(root, files) {
  for (const [relativePath, body] of Object.entries(files)) {
    const target = path.join(root, relativePath);
    await mkdir(path.dirname(target), { recursive: true });
    await writeFile(target, body);
  }
}

async function writeLock(projectRoot, skillName, computedHash) {
  await writeFile(
    path.join(projectRoot, 'skills-lock.json'),
    `${JSON.stringify({
      version: 1,
      skills: {
        [skillName]: {
          source: '/private/tmp/provider-export',
          sourceType: 'local',
          computedHash,
        },
      },
    })}\n`,
  );
}

async function runCLI(projectRoot, skillName) {
  try {
    const result = await execFileAsync(
      process.execPath,
      [scriptPath, '--project', projectRoot, '--skill', skillName],
      { maxBuffer: 1024 * 1024 },
    );
    return { code: 0, stdout: result.stdout, stderr: result.stderr };
  } catch (error) {
    return {
      code: error.code,
      stdout: error.stdout ?? '',
      stderr: error.stderr ?? '',
    };
  }
}

test('folder hash matches the pinned Skills CLI algorithm', async (t) => {
  const skillDir = await temporaryDirectory(t);
  await writeTree(skillDir, {
    'references/guide.md': 'beta\n',
    'SKILL.md': 'alpha\n',
  });

  assert.equal(
    await computeSkillFolderHash(skillDir),
    'a7e80930ba90c51c20ea38f912d35720af195b2fa3191ba9e1dd5ab129d27fee',
  );
});

test('folder hash ignores creation order, .git, and node_modules', async (t) => {
  const first = await temporaryDirectory(t, 'agent-skills-hash-first-');
  const second = await temporaryDirectory(t, 'agent-skills-hash-second-');
  await writeTree(first, {
    'SKILL.md': 'alpha\n',
    'references/guide.md': 'beta\n',
    '.git/config': 'ignored first\n',
    'node_modules/example/index.js': 'ignored first\n',
  });
  await writeTree(second, {
    'node_modules/example/index.js': 'ignored second\n',
    '.git/config': 'ignored second\n',
    'references/guide.md': 'beta\n',
    'SKILL.md': 'alpha\n',
  });

  assert.equal(await computeSkillFolderHash(first), await computeSkillFolderHash(second));
});

test('installed copy reports MATCH when its hash equals the lock', async (t) => {
  const projectRoot = await temporaryDirectory(t);
  const skillDir = path.join(projectRoot, '.agents', 'skills', 'example');
  await writeTree(skillDir, { 'SKILL.md': 'match\n' });
  const hash = await computeSkillFolderHash(skillDir);
  await writeLock(projectRoot, 'example', hash);

  assert.deepEqual(await verifyInstalledSkill({ projectRoot, skillName: 'example' }), {
    status: 'MATCH',
    skillName: 'example',
    expectedHash: hash,
    actualHash: hash,
  });
});

test('both lock versions reject restricted entries before reading the copy', async (t) => {
  const projectRoot = await temporaryDirectory(t);
  const copy = path.join(projectRoot, '.agents/skills/example');
  const lock = path.join(projectRoot, 'skills-lock.json');
  const original = fs.readFile;
  let attempts = 0;
  const spy = t.mock.method(fs, 'readFile', async (file, ...args) => {
    if (String(file).startsWith(copy + path.sep)) {
      attempts += 1;
      throw new Error('unexpected copy read');
    }
    return original(file, ...args);
  });
  syncBuiltinESMExports();
  t.after(() => {
    spy.mock.restore();
    syncBuiltinESMExports();
  });

  for (const version of [1, 2]) {
    const body = JSON.stringify({ version, skills: { example: { computedHash: 'a'.repeat(64) } } });
    await writeFile(lock, body);
    for (const name of ['.env.local', 'data/example.pem', 'ＣＲＥＤＥＮＴＩＡＬＳ/file', '.runtime/run.json', 'cookies.txt']) {
      await writeTree(copy, { 'SKILL.md': 'sample', [name]: '' });
      const result = await verifyInstalledSkill({ projectRoot, skillName: 'example' });
      assert.equal(attempts, 0);
      assert.deepEqual(result, {
        status: 'NEEDS_SETUP', skillName: 'example', reason: 'installed-copy-restricted',
      });
      await rm(copy, { recursive: true });
    }
    assert.equal(await readFile(lock, 'utf8'), body);
  }
});

test('the CLI distinguishes restricted copies from ordinary changes without printing paths', async (t) => {
  const project = await temporaryDirectory(t);
  const copy = path.join(project, '.agents/skills/example');
  await writeTree(copy, { 'SKILL.md': 'sample', '.env.example': 'sample', 'assets/design-tokens.json': '{}' });
  await writeLock(project, 'example', await computeSkillFolderHash(copy));
  assert.equal((await runCLI(project, 'example')).code, 0);
  await writeTree(copy, { 'secrets/extra.md': 'example' });
  const result = await runCLI(project, 'example');
  assert.equal(result.code, 2);
  assert.equal(result.stderr, '');
  assert.deepEqual(JSON.parse(result.stdout), {
    status: 'NEEDS_SETUP', skillName: 'example', reason: 'installed-copy-restricted',
  });
});

test('installed copy reports DRIFT after a tracked file is edited', async (t) => {
  const projectRoot = await temporaryDirectory(t);
  const skillDir = path.join(projectRoot, '.agents', 'skills', 'example');
  await writeTree(skillDir, { 'SKILL.md': 'before\n' });
  const expectedHash = await computeSkillFolderHash(skillDir);
  await writeLock(projectRoot, 'example', expectedHash);
  await writeFile(path.join(skillDir, 'SKILL.md'), 'after\n');
  const actualHash = await computeSkillFolderHash(skillDir);

  assert.deepEqual(await verifyInstalledSkill({ projectRoot, skillName: 'example' }), {
    status: 'DRIFT',
    skillName: 'example',
    reason: 'installed-copy-hash-mismatch',
    expectedHash,
    actualHash,
  });
});

test('missing installation prerequisites report specific NEEDS_SETUP reasons', async (t) => {
  const projectRoot = await temporaryDirectory(t);
  assert.deepEqual(await verifyInstalledSkill({ projectRoot, skillName: 'example' }), {
    status: 'NEEDS_SETUP',
    skillName: 'example',
    reason: 'lockfile-missing',
  });

  await writeFile(path.join(projectRoot, 'skills-lock.json'), '{bad json\n');
  assert.deepEqual(await verifyInstalledSkill({ projectRoot, skillName: 'example' }), {
    status: 'NEEDS_SETUP',
    skillName: 'example',
    reason: 'lockfile-invalid',
  });

  await writeFile(
    path.join(projectRoot, 'skills-lock.json'),
    '{"version":1,"skills":{}}\n',
  );
  assert.deepEqual(await verifyInstalledSkill({ projectRoot, skillName: 'example' }), {
    status: 'NEEDS_SETUP',
    skillName: 'example',
    reason: 'lock-entry-missing',
  });

  await writeLock(projectRoot, 'example', 'a'.repeat(64));
  assert.deepEqual(await verifyInstalledSkill({ projectRoot, skillName: 'example' }), {
    status: 'NEEDS_SETUP',
    skillName: 'example',
    reason: 'installed-copy-missing',
  });
});

test('CLI emits JSON with MATCH, DRIFT, and NEEDS_SETUP exit codes', async (t) => {
  const projectRoot = await temporaryDirectory(t);
  const missing = await runCLI(projectRoot, 'example');
  assert.equal(missing.code, 2);
  assert.equal(JSON.parse(missing.stdout).status, 'NEEDS_SETUP');
  assert.equal(missing.stderr, '');

  const skillDir = path.join(projectRoot, '.agents', 'skills', 'example');
  await writeTree(skillDir, { 'SKILL.md': 'before\n' });
  const expectedHash = await computeSkillFolderHash(skillDir);
  await writeLock(projectRoot, 'example', expectedHash);
  const match = await runCLI(projectRoot, 'example');
  assert.equal(match.code, 0);
  assert.equal(JSON.parse(match.stdout).status, 'MATCH');
  assert.equal(match.stderr, '');

  await writeFile(path.join(skillDir, 'SKILL.md'), 'after\n');
  const drift = await runCLI(projectRoot, 'example');
  assert.equal(drift.code, 1);
  assert.equal(JSON.parse(drift.stdout).status, 'DRIFT');
  assert.equal(drift.stderr, '');
});

test('CLI fails closed when required arguments are missing', async () => {
  let result;
  try {
    await execFileAsync(process.execPath, [scriptPath], { maxBuffer: 1024 * 1024 });
    assert.fail('CLI unexpectedly accepted missing arguments');
  } catch (error) {
    result = error;
  }

  assert.equal(result.code, 2);
  assert.deepEqual(JSON.parse(result.stdout), {
    status: 'NEEDS_SETUP',
    skillName: '',
    reason: 'invalid-arguments',
  });
  assert.equal(result.stderr, '');
});

test('Skills CLI 1.10.1 copy verifies with its original v2 lock, including binary and UTF-8 files',
  { timeout: 90_000 }, async (t) => {
    const root = await temporaryDirectory(t);
    const source = path.join(root, 'provider', 'skills', 'example');
    const project = path.join(root, 'consumer');
    await mkdir(project);
    await writeTree(source, {
      'SKILL.md': '---\nname: example\ndescription: Test a synthetic copy.\n---\nExample\n',
      'references/é.txt': 'one\r\ntwo\r\n',
      'assets/sample.bin': Buffer.from([0, 13, 10]),
      'Z.txt': '示例\n',
    });
    await execFileAsync('git', ['init', '--quiet'], { cwd: project });
    await execFileAsync('npx', [
      '--yes', 'skills@1.10.1', 'add', path.join(root, 'provider'),
      '--agent', 'codex', '--skill', 'example', '--copy', '--yes',
    ], { cwd: project, env: { ...process.env, DISABLE_TELEMETRY: '1' } });
    const lockPath = path.join(project, 'skills-lock.json');
    const original = await readFile(lockPath, 'utf8');
    assert.equal(JSON.parse(original).version, 2);
    const check = async (expected) => {
      const result = await runCLI(project, 'example');
      assert.equal(JSON.parse(result.stdout).status, expected);
      assert.equal(result.code, expected === 'MATCH' ? 0 : 1);
      assert.equal(await readFile(lockPath, 'utf8'), original);
    };
    await check('MATCH');
    const copy = path.join(project, '.agents', 'skills', 'example');
    await writeTree(copy, {
      'references/é.txt': 'one\ntwo\n',
      'metadata.json': '{}',
      '__pycache__/generated': 'cache',
      '__pypackages__/generated': 'cache',
    });
    await check('MATCH');
    await writeTree(copy, { 'assets/sample.bin': Buffer.from([0, 10]) });
    await check('DRIFT');
    await writeTree(copy, { 'assets/sample.bin': Buffer.from([0, 13, 10]), 'node_modules/extra': 'extra' });
    await check('DRIFT');
  });

test('verifier never guesses an algorithm or trusts malformed digests', async (t) => {
  const project = await temporaryDirectory(t);
  const copy = path.join(project, '.agents/skills/example');
  await writeTree(copy, { 'SKILL.md': 'alpha\r\n' });
  const v1 = await computeSkillFolderHash(copy);
  const verify = async (version, computedHash) => {
    await writeFile(path.join(project, 'skills-lock.json'), JSON.stringify({
      version, skills: { example: { computedHash } },
    }));
    return verifyInstalledSkill({ projectRoot: project, skillName: 'example' });
  };
  assert.equal((await verify(2, v1)).status, 'DRIFT');
  assert.equal((await verify(3, v1)).reason, 'lock-version-unsupported');
  assert.equal((await verify(1, 'invalid')).reason, 'lock-entry-invalid');
  assert.equal((await verify(2, '')).status, 'NEEDS_SETUP');
});

test('only plain project copies and safe Skill names can match', async (t) => {
  const project = await temporaryDirectory(t);
  const dir = path.join(project, '.agents/skills');
  const copy = path.join(dir, 'example');
  await writeTree(copy, { 'SKILL.md': 'example\n' });
  const hash = await computeSkillFolderHash(copy);
  const check = (skillName) => verifyInstalledSkill({ projectRoot: project, skillName });
  for (const name of ['../example', '.', 'sub/example', 'sub\\example']) {
    assert.equal((await check(name)).reason, 'invalid-arguments');
  }
  await writeLock(project, 'linked', hash);
  await symlink(copy, path.join(dir, 'linked'), 'dir');
  assert.equal((await check('linked')).status, 'NEEDS_SETUP');
  await writeLock(project, 'example', hash);
  await symlink('SKILL.md', path.join(copy, 'link'));
  assert.equal((await check('example')).status, 'NEEDS_SETUP');
  await rm(path.join(project, 'skills-lock.json'));
  await symlink(path.join(copy, 'SKILL.md'), path.join(project, 'skills-lock.json'));
  assert.equal((await check('example')).reason, 'lockfile-not-regular');
});
