import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import {
  access,
  copyFile,
  cp,
  mkdir,
  mkdtemp,
  readFile,
  rm,
  writeFile,
} from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';

import { assertProducts, products } from './product-catalog.mjs';
import { verifyInstalledSkill } from '../verify-installed-skill.mjs';

const execFileAsync = promisify(execFile);
const testDir = path.dirname(fileURLToPath(import.meta.url));
const repositoryRoot = path.resolve(testDir, '..', '..');

async function doesNotExist(target) {
  try {
    await access(target);
    return false;
  } catch (error) {
    if (error.code === 'ENOENT') {
      return true;
    }
    throw error;
  }
}

function scrubShopifyCredentials(environment) {
  const scrubbed = { ...environment };
  for (const key of [
    'SHOPIFY_ACCESS_TOKEN',
    'SHOPIFY_ADMIN_ACCESS_TOKEN',
    'SHOPIFY_API_KEY',
    'SHOPIFY_API_SECRET',
    'SHOPIFY_CLIENT_ID',
    'SHOPIFY_CLIENT_SECRET',
    'SHOPIFY_STORE',
    'THEME_TEMPLATE_SYNC_BINARY',
    'THEME_TEMPLATE_SYNC_CALLER_CWD',
  ]) {
    delete scrubbed[key];
  }
  return scrubbed;
}

test(
  'tracked snapshot installs self-contained Skills into a disposable sandbox',
  { timeout: 120_000 },
  async (t) => {
    const root = await mkdtemp(path.join(os.tmpdir(), 'agent-skills-sandbox-install-'));
    t.after(() => rm(root, { recursive: true, force: true }));
    const archivePath = path.join(root, 'provider.tar');
    const providerExport = path.join(root, 'provider-export');
    const consumer = path.join(root, 'consumer');
    const caller = path.join(root, 'caller');
    const cache = path.join(root, 'cache');
    await mkdir(providerExport);
    await mkdir(consumer);
    await mkdir(caller);

    const { stdout: indexPathOutput } = await execFileAsync(
      'git',
      ['rev-parse', '--git-path', 'index'],
      { cwd: repositoryRoot },
    );
    const isolatedIndex = path.join(root, 'tracked.index');
    await copyFile(path.resolve(repositoryRoot, indexPathOutput.trim()), isolatedIndex);
    const { stdout: stagedTree } = await execFileAsync('git', ['write-tree'], {
      cwd: repositoryRoot,
      env: { ...process.env, GIT_INDEX_FILE: isolatedIndex },
    });
    await execFileAsync(
      'git',
      ['archive', '--format=tar', '--output', archivePath, stagedTree.trim()],
      { cwd: repositoryRoot },
    );
    await execFileAsync('tar', ['-xf', archivePath, '-C', providerExport]);
    assert.equal(await doesNotExist(path.join(providerExport, '.git')), true);
    assert.equal(await doesNotExist(path.join(providerExport, 'skills-lock.json')), true);

    await execFileAsync('git', ['init', '--quiet'], { cwd: consumer });
    const installEnvironment = {
      ...process.env,
      NO_COLOR: '1',
      FORCE_COLOR: '0',
    };
    const { stdout: installStdout, stderr: installStderr } = await execFileAsync(
      'npx',
      ['--yes', 'skills@1.5.21', 'add', providerExport, '--all', '--copy'],
      {
        cwd: consumer,
        env: installEnvironment,
        maxBuffer: 4 * 1024 * 1024,
      },
    );
    const installOutput = `${installStdout}\n${installStderr}`;
    assertProducts(installOutput, true);
    const lock = JSON.parse(await readFile(path.join(consumer, 'skills-lock.json'), 'utf8'));
    assert.equal(lock.version, 1);
    assert.deepEqual(Object.keys(lock.skills).sort(), products);
    for (const skillName of products) {
      const entry = lock.skills[skillName];
      assert.equal(entry.sourceType, 'local');
      assert.match(entry.computedHash, /^[a-f0-9]{64}$/);
      const check = await verifyInstalledSkill({ projectRoot: consumer, skillName });
      assert.equal(check.status, 'MATCH', skillName);
    }

    const artifact = path.join(consumer, '.agents/skills/artifact-verify');
    const verifier = path.join(artifact, 'scripts/verify.mjs');
    const example = await execFileAsync(process.execPath, [
      verifier, '--actual', path.join(artifact, 'assets/sample.txt'),
      '--sha256', '2660ff3847ca976956f3a020c3f5dfe1dfd9eed77a005c746d4927c8cb5d4b24',
    ], { cwd: caller });
    assert.equal(JSON.parse(example.stdout).status, 'MATCH');
    await writeFile(path.join(caller, 'reviewed.txt'), 'sample');
    await writeFile(path.join(caller, 'received.txt'), 'sample');
    const args = [verifier, '--expected', 'reviewed.txt', '--actual', 'received.txt'];
    const check = await execFileAsync(process.execPath, args, { cwd: caller });
    assert.equal(JSON.parse(check.stdout).status, 'MATCH');
    await writeFile(path.join(caller, 'received.txt'), 'changed');
    await assert.rejects(execFileAsync(process.execPath, args, { cwd: caller }),
      (error) => error.code === 1 && JSON.parse(error.stdout).status === 'DIFFERENT');
    assert.equal(await readFile(path.join(caller, 'received.txt'), 'utf8'), 'changed');

    const customWrapper = path.join(consumer, '.agents/skills/shopify-custom-data-sync/scripts/custom-data-sync.sh');
    const { stdout: customHelp } = await execFileAsync(customWrapper, ['--help'], { cwd: caller, env: { ...process.env, CUSTOM_DATA_SYNC_BINARY: '' } });
    assert.match(customHelp, /Shopify Custom Data/);

    const wrapper = path.join(
      consumer,
      '.agents',
      'skills',
      'shopify-media-sync',
      'scripts',
      'shopify-media-sync.sh',
    );
    const runtimeEnvironment = scrubShopifyCredentials({
      ...process.env,
      SHOPIFY_MEDIA_SYNC_CACHE_DIR: cache,
    });
    const { stdout: helpOutput } = await execFileAsync(wrapper, ['--help'], {
      cwd: caller,
      env: runtimeEnvironment,
      maxBuffer: 1024 * 1024,
    });
    assert.match(helpOutput, /shopify-media-sync plans Shopify Files/);

    const { stdout: doctorOutput } = await execFileAsync(wrapper, ['--json', 'doctor'], {
      cwd: caller,
      env: runtimeEnvironment,
      maxBuffer: 1024 * 1024,
    });
    const report = JSON.parse(doctorOutput);
    assert.equal(report.command, 'doctor');
    assert.equal(report.capabilities.local_input.available, true);

    const mediaSkill = path.resolve(path.dirname(wrapper), '..');
    await cp(path.join(mediaSkill, 'assets', 'example-images'), path.join(caller, 'images'), {
      recursive: true,
    });
    await writeFile(
      path.join(caller, 'stores.config.json'),
      `${JSON.stringify({
        stores: [
          {
            id: 'store-demo',
            label: 'Demo',
            shopifyStore: 'store-demo',
            primaryLocale: 'en',
            enabled: true,
          },
        ],
      })}\n`,
    );
    const template = await readFile(path.join(mediaSkill, 'assets', 'media-template.csv'), 'utf8');
    // Follow the guide: retain the header and the first two upload examples.
    await writeFile(path.join(caller, 'media.csv'), template.split('\n').slice(0, 3).join('\n') + '\n');

    await execFileAsync(
      wrapper,
      [
        'plan',
        '--input',
        'media.csv',
        '--source-root',
        'images',
        '--stores',
        'all',
        '--out-dir',
        'run',
      ],
      { cwd: caller, env: runtimeEnvironment, maxBuffer: 1024 * 1024 },
    );
    const mediaPlan = JSON.parse(await readFile(path.join(caller, 'run', 'plan.json'), 'utf8'));
    assert.equal(mediaPlan.summary.errors, 0);
    assert.equal(mediaPlan.summary.rows, 2);
    assert.equal(mediaPlan.changes[0].target_filename, 'rectangle.svg');
    assert.equal(mediaPlan.changes[0].alt, 'Blue rectangle on a white background');
    assert.equal(mediaPlan.changes[1].source_filename, 'circle-old.svg');
    assert.equal(mediaPlan.changes[1].target_filename, 'circle.svg');
    assert.equal(mediaPlan.changes[1].resource.filename, 'circle.svg');
    assert.ok(mediaPlan.changes[1].actions.includes('file_upload_new_filename'));
    assert.equal(mediaPlan.changes[1].translations, undefined);
    await execFileAsync(wrapper, ['apply', '--plan', 'run/plan.json', '--format', 'json'], {
      cwd: caller,
      env: runtimeEnvironment,
      maxBuffer: 1024 * 1024,
    });
    const { stdout: inspectOutput } = await execFileAsync(
      wrapper,
      ['inspect', '--plan', 'run/plan.json', '--format', 'json'],
      { cwd: caller, env: runtimeEnvironment, maxBuffer: 1024 * 1024 },
    );
    const inspection = JSON.parse(inspectOutput);
    assert.equal(inspection.run_id.length > 0, true);
    assert.match(inspection.plan_path, /run\/plan\.json$/);
    assert.match(inspection.plan_sha256, /^[a-f0-9]{64}$/);

    const templateWrapper = path.join(
      consumer,
      '.agents',
      'skills',
      'theme-template-sync',
      'scripts',
      'theme-template-sync.sh',
    );
    const { stdout: templateHelp } = await execFileAsync(templateWrapper, ['--help'], {
      cwd: caller,
      env: runtimeEnvironment,
      maxBuffer: 1024 * 1024,
    });
    assert.match(templateHelp, /theme-template-sync safely synchronizes Shopify JSON templates/);
    assert.equal(
      await doesNotExist(
        path.join(consumer, '.agents', 'skills', 'theme-template-sync', '.runtime'),
      ),
      true,
    );
  },
);
