import assert from 'node:assert/strict';
import { mkdir, mkdtemp, rm, symlink, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import { checkInstalledDocs } from './installed-docs.mjs';

async function fixture(t, lines) {
  const root = await mkdtemp(path.join(os.tmpdir(), 'installed docs '));
  t.after(() => rm(root, { recursive: true, force: true }));
  const skill = path.join(root, 'sample');
  await mkdir(path.join(skill, 'references'), { recursive: true });
  await mkdir(path.join(skill, 'assets'));
  await writeFile(path.join(skill, 'SKILL.md'), lines.join('\n'));
  await writeFile(path.join(skill, 'assets', 'example form.csv'), 'name\n');
  await writeFile(path.join(skill, 'references', 'guide.md'), [
    '## 使用指南 Demo',
    '[模板](../assets/example%20form.csv)',
    '[返回](../SKILL.md)',
    '## 使用指南 Demo',
    '[重复标题](#使用指南-demo-1)',
  ].join('\n'));
  return skill;
}

test('installed links use the document directory, exact file names, and decoded heading fragments', async (t) => {
  const skill = await fixture(t, [
    '# Demo',
    '[本页](#demo) [指南](references/guide.md#使用指南-demo)',
    '[Encoded](references%2Fguide.md#%E4%BD%BF%E7%94%A8%E6%8C%87%E5%8D%97-demo)',
    '[目录](assets/) [文件](<assets/example form.csv>)',
  ]);
  assert.deepEqual(await checkInstalledDocs(skill), []);
});

test('report all missing local files and headings by source position, including nested docs', async (t) => {
  const skill = await fixture(t, [
    '[不存在](missing.md) ![图片](assets/absent.png)',
    '[大小写](references/Guide.md)',
    '[标题](references/guide.md#removed)',
    '[错误编码](assets/bad%2)',
  ]);
  await writeFile(path.join(skill, 'assets', 'instructions.md'), '[示例](example.csv)');
  assert.deepEqual(await checkInstalledDocs(skill), [
    { file: 'SKILL.md', line: 1, reason: 'missing-target' },
    { file: 'SKILL.md', line: 1, reason: 'missing-target' },
    { file: 'SKILL.md', line: 2, reason: 'missing-target' },
    { file: 'SKILL.md', line: 3, reason: 'missing-heading' },
    { file: 'SKILL.md', line: 4, reason: 'invalid-link' },
    { file: 'assets/instructions.md', line: 1, reason: 'missing-target' },
  ]);
});

test('reject absolute paths, traversal and linked directories even when their files exist', async (t) => {
  const skill = await fixture(t, [
    '[outside](../neighbor/readme.md)',
    '[outside](%2e%2e%2fneighbor/readme.md)',
    '[absolute](/neighbor/readme.md)',
    '[local](file:neighbor/readme.md)',
    '[drive](D:/neighbor/readme.md)',
    '[link](linked/readme.md)',
  ]);
  await mkdir(path.join(skill, '..', 'neighbor'));
  await writeFile(path.join(skill, '..', 'neighbor', 'readme.md'), '[broken](missing.md)');
  await symlink('../neighbor', path.join(skill, 'linked'), 'dir');
  const issues = await checkInstalledDocs(skill);
  assert.deepEqual(issues.map(i => i.reason), [
    'outside-skill', 'outside-skill', 'outside-skill', 'outside-skill', 'outside-skill', 'missing-target',
  ]);
  assert.doesNotMatch(JSON.stringify(issues), /neighbor|readme|linked|broken/);
});

test('ignore code and external addresses while checking the rest of a line', async (t) => {
  const skill = await fixture(t, [
    '```md', '[demo](absent.md)', '## Inside code', '```',
    '~~~sh', '[demo](absent.md)', '~~~',
    '`[inline](absent.md)` [官网](https://example.org/docs#page) [本地](#inside-code)',
    '![external](https://example.org/image.png)',
  ]);
  assert.deepEqual(await checkInstalledDocs(skill), [
    { file: 'SKILL.md', line: 8, reason: 'missing-heading' },
  ]);
});

test('an absent entry document or a linked Skill root does not count as a checked copy', async (t) => {
  const root = await fixture(t, ['# Sample']);
  const alias = path.join(root, '..', 'alias');
  await symlink('sample', alias, 'dir');
  assert.deepEqual(await checkInstalledDocs(alias), [
    { file: 'SKILL.md', reason: 'outside-skill' },
  ]);
  const empty = path.join(root, '..', 'empty');
  await mkdir(empty);
  assert.deepEqual(await checkInstalledDocs(empty), [
    { file: 'SKILL.md', reason: 'missing-target' },
  ]);
});
