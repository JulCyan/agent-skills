import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import {
  access,
  copyFile,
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
  'tracked snapshot installs three self-contained Skills into a disposable sandbox',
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
    assert.match(installOutput, /Found 3 skills\b/);
    assert.match(installOutput, /Installed 3 skills\b/);
    assert.match(installOutput, /\bshopify-media-sync\b/);
    assert.match(installOutput, /\btheme-template-sync\b/);
    assert.match(installOutput, /\bweb-performance-lab\b/);

    const lock = JSON.parse(await readFile(path.join(consumer, 'skills-lock.json'), 'utf8'));
    const entry = lock.skills['shopify-media-sync'];
    assert.equal(lock.version, 1);
    assert.equal(entry.sourceType, 'local');
    assert.match(entry.computedHash, /^[a-f0-9]{64}$/);
    assert.equal(
      (await verifyInstalledSkill({
        projectRoot: consumer,
        skillName: 'shopify-media-sync',
      })).status,
      'MATCH',
    );
    const templateEntry = lock.skills['theme-template-sync'];
    assert.match(templateEntry.computedHash, /^[a-f0-9]{64}$/);
    assert.equal(
      (await verifyInstalledSkill({
        projectRoot: consumer,
        skillName: 'theme-template-sync',
      })).status,
      'MATCH',
    );
    const webPerformanceEntry = lock.skills['web-performance-lab'];
    assert.match(webPerformanceEntry.computedHash, /^[a-f0-9]{64}$/);
    assert.equal(
      (await verifyInstalledSkill({
        projectRoot: consumer,
        skillName: 'web-performance-lab',
      })).status,
      'MATCH',
    );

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
    const scenarios = [
      { name: 'upload', filename: 'rectangle.svg', image: true, locales: 'en',
        actions: ['file_upload_same_filename', 'alt_update'], alt: 'Blue rectangle on a white background' },
      { name: 'rename', source: 'circle-old.svg', filename: 'circle.svg', image: true, locales: 'en',
        actions: ['file_upload_new_filename', 'alt_update'], alt: 'Orange circle on a white background' },
      { name: 'replace', filename: 'replacement.svg', image: true, evidence: true, locales: 'en',
        actions: ['file_replace_same_filename', 'alt_update'], alt: 'Updated green rectangle on a white background' },
      { name: 'alt-en', filename: 'existing-en.svg', evidence: true, locales: 'en',
        actions: ['alt_update'], alt: 'Updated description of geometric shapes' },
      { name: 'alt-de', filename: 'existing-de.svg', evidence: true, primaryLocale: 'de', locales: 'de',
        actions: ['alt_update'], alt: 'Aktualisierte Beschreibung geometrischer Formen' },
      { name: 'alt-ja', filename: 'existing-ja.svg', evidence: true, primaryLocale: 'ja', locales: 'jp',
        actions: ['alt_update'], alt: '幾何学模様の更新された説明' },
      { name: 'translation-fr', filename: 'existing-fr.svg', evidence: true, locales: 'fr',
        actions: ['translation_update'], translations: { fr: 'Formes géométriques sur fond blanc' } },
      { name: 'full-update', source: 'composition-old.svg', filename: 'composition.svg', image: true, locales: 'en,de,jp,fr',
        actions: ['file_upload_new_filename', 'alt_update', 'translation_update'], alt: 'Colored shapes on a white background',
        translations: { de: 'Bunte Formen auf weißem Hintergrund', ja: '白い背景に色とりどりの図形', fr: 'Formes colorées sur fond blanc' } },
      { name: 'image-only', filename: 'image-only.svg', image: true, locales: 'none',
        actions: ['file_upload_same_filename'] },
    ];
    const header = await readFile(path.join(mediaSkill, 'assets', 'media-template.csv'), 'utf8');
    const catalogRows = [];
    for (const [index, scenario] of scenarios.entries()) {
      await t.test(`installed CSV scenario: ${scenario.name}`, async () => {
        const scenarioRoot = path.join(caller, scenario.name);
        await mkdir(scenarioRoot);
        const csv = await readFile(path.join(mediaSkill, 'assets', 'scenarios', `${scenario.name}.csv`), 'utf8');
        assert.ok(csv.startsWith(header));
        catalogRows.push(csv.slice(header.length));
        await writeFile(path.join(scenarioRoot, 'media.csv'), csv);
        await writeFile(path.join(scenarioRoot, 'stores.config.json'), JSON.stringify({ stores: [{
          id: 'store-demo', shopifyStore: 'store-demo', primaryLocale: scenario.primaryLocale ?? 'en', enabled: true,
        }] }));
        const run = (args) => execFileAsync(wrapper, args, {
          cwd: scenarioRoot, env: runtimeEnvironment, maxBuffer: 1024 * 1024,
        });
        const args = ['plan', '--input', 'media.csv', '--stores', 'store-demo', '--locales', scenario.locales];
        if (scenario.image) {
          await mkdir(path.join(scenarioRoot, 'images'));
          await copyFile(path.join(mediaSkill, 'assets', 'example-images', scenario.filename), path.join(scenarioRoot, 'images', scenario.filename));
          args.push('--source-root', 'images');
        } else {
          // A filename alone must not silently turn an ALT request into an upload.
          await run([...args, '--out-dir', 'missing-evidence']);
          const rejected = JSON.parse(await readFile(path.join(scenarioRoot, 'missing-evidence', 'plan.json'), 'utf8'));
          assert.equal(rejected.summary.errors, 1);
          assert.deepEqual(rejected.changes[0].actions, ['error']);
        }
        if (scenario.evidence) {
          // Synthetic identities exist only in this disposable test, never as user assets.
          await writeFile(path.join(scenarioRoot, 'previous-evidence.json'), JSON.stringify({ results: [{
            store: 'store-demo', row_no: String(index + 1), target_filename: scenario.filename,
            file_id: `gid://shopify/MediaImage/demo-${scenario.name}`, sha256: '0'.repeat(64),
            status: 'READY', file_status: 'READY', upload: { status: 'SUCCEEDED' },
          }] }));
          args.push('--state', 'previous-evidence.json');
        }
        await run([...args, '--out-dir', 'run']);
        const plan = JSON.parse(await readFile(path.join(scenarioRoot, 'run', 'plan.json'), 'utf8'));
        assert.equal(plan.summary.errors, 0);
        assert.equal(plan.summary.rows, 1);
        assert.equal(plan.changes.length, 1);
        const change = plan.changes[0];
        assert.equal(change.source_filename, scenario.source ?? scenario.filename);
        assert.equal(change.target_filename, scenario.filename);
        assert.equal(change.resource?.filename, scenario.image ? scenario.filename : undefined);
        assert.deepEqual(change.actions, scenario.actions);
        assert.equal(change.alt, scenario.alt);
        assert.deepEqual(change.translations, scenario.translations);
        await run(['apply', '--plan', 'run/plan.json', '--format', 'json']);
        const summary = JSON.parse(await readFile(path.join(scenarioRoot, 'run', 'apply-summary.json'), 'utf8'));
        assert.equal(summary.dry_run, true);
        const { stdout } = await run(['inspect', '--plan', 'run/plan.json', '--format', 'json']);
        const inspection = JSON.parse(stdout);
        assert.match(inspection.plan_path, /run\/plan\.json$/);
        assert.match(inspection.plan_sha256, /^[a-f0-9]{64}$/);
      });
    }
    assert.equal(await readFile(path.join(mediaSkill, 'assets', 'media-example.csv'), 'utf8'), header + catalogRows.join(''));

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
