#!/usr/bin/env node

import { createHash } from 'node:crypto';
import { lstat, readFile, readdir, realpath } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

import { isLocalRunPath, isSensitivePath } from './restricted-path.mjs';

class RestrictedCopyError extends Error {}

const ignoredDirectories = {
  1: new Set(['.git', 'node_modules']),
  2: new Set(['.git', '__pycache__', '__pypackages__']),
};

async function collectFiles(base, current, version, files) {
  for (const entry of await readdir(current, { withFileTypes: true })) {
    if (entry.isSymbolicLink()) throw new Error('unexpected link in copied Skill');
    if (version === 2 && entry.name === 'metadata.json') continue;
    if (isSensitivePath(entry.name) || isLocalRunPath(entry.name)) {
      // Skipping this entry could yield MATCH for an incomplete copy.
      throw new RestrictedCopyError('restricted entry in copied Skill');
    }

    const absolute = path.join(current, entry.name);
    if (entry.isDirectory()) {
      if (!ignoredDirectories[version].has(entry.name)) {
        await collectFiles(base, absolute, version, files);
      }
    } else if (entry.isFile()) {
      const name = path.relative(base, absolute).replaceAll('\\', '/');
      files.push({ name, absolute, bytes: Buffer.from(name) });
    } else {
      throw new Error('unsupported file in copied Skill');
    }
  }
}

export async function computeSkillFolderHash(skillDir, version = 1) {
  if (version !== 1 && version !== 2) throw new Error('unsupported lock version');
  const files = [];
  await collectFiles(skillDir, skillDir, version, files);
  files.sort(version === 1
    ? (a, b) => a.name.localeCompare(b.name)
    : (a, b) => a.bytes.compare(b.bytes));

  const hash = createHash('sha256');
  for (const file of files) {
    let content = await readFile(file.absolute);
    hash.update(file.bytes);
    if (version === 2) {
      // Preserve arbitrary bytes. Only non-binary CRLF contributes as LF.
      if (!content.includes(0) && content.includes('\r\n')) {
        content = Buffer.from(content.toString('latin1').replaceAll('\r\n', '\n'), 'latin1');
      }
      hash.update('\0' + content.length + '\0');
    }
    hash.update(content);
  }
  return hash.digest('hex');
}

function needsSetup(skillName, reason) {
  return { status: 'NEEDS_SETUP', skillName, reason };
}

export async function verifyInstalledSkill({ projectRoot, skillName }) {
  if (typeof projectRoot !== 'string' || !projectRoot ||
      typeof skillName !== 'string' || !/^[a-z0-9][a-z0-9-]*$/.test(skillName)) {
    return needsSetup('', 'invalid-arguments');
  }

  let lockBody;
  try {
    const lockPath = path.join(projectRoot, 'skills-lock.json');
    if (!(await lstat(lockPath)).isFile()) {
      return needsSetup(skillName, 'lockfile-not-regular');
    }
    lockBody = await readFile(lockPath, 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') {
      return needsSetup(skillName, 'lockfile-missing');
    }
    return needsSetup(skillName, 'lockfile-unreadable');
  }

  let lock;
  try {
    lock = JSON.parse(lockBody);
  } catch {
    return needsSetup(skillName, 'lockfile-invalid');
  }
  if (
    !lock ||
    !Number.isInteger(lock.version) ||
    !lock.skills ||
    Array.isArray(lock.skills) ||
    typeof lock.skills !== 'object'
  ) {
    return needsSetup(skillName, 'lockfile-invalid');
  }

  if (lock.version !== 1 && lock.version !== 2) {
    return needsSetup(skillName, 'lock-version-unsupported');
  }
  if (!Object.hasOwn(lock.skills, skillName)) {
    return needsSetup(skillName, 'lock-entry-missing');
  }
  const entry = lock.skills[skillName];
  if (typeof entry?.computedHash !== 'string' || !/^[a-f0-9]{64}$/.test(entry.computedHash)) {
    return needsSetup(skillName, 'lock-entry-invalid');
  }

  let actualHash;
  try {
    let dir = projectRoot;
    for (const component of ['.agents', 'skills', skillName]) {
      dir = path.join(dir, component);
      const info = await lstat(dir);
      if (info.isSymbolicLink()) return needsSetup(skillName, 'installed-copy-linked');
      if (!info.isDirectory()) return needsSetup(skillName, 'installed-copy-missing');
    }
    actualHash = await computeSkillFolderHash(dir, lock.version);
  } catch (error) {
    if (error instanceof RestrictedCopyError) {
      return needsSetup(skillName, 'installed-copy-restricted');
    }
    if (error.code === 'ENOENT' || error.code === 'ENOTDIR') {
      return needsSetup(skillName, 'installed-copy-missing');
    }
    return needsSetup(skillName, 'installed-copy-unreadable');
  }

  if (actualHash !== entry.computedHash) {
    return {
      status: 'DRIFT',
      skillName,
      reason: 'installed-copy-hash-mismatch',
      expectedHash: entry.computedHash,
      actualHash,
    };
  }
  return {
    status: 'MATCH',
    skillName,
    expectedHash: entry.computedHash,
    actualHash,
  };
}

function parseArguments(argv) {
  let projectRoot = '';
  let skillName = '';
  for (let index = 0; index < argv.length; index += 1) {
    const argument = argv[index];
    if (argument === '--project' && argv[index + 1]) {
      projectRoot = argv[index + 1];
      index += 1;
    } else if (argument === '--skill' && argv[index + 1]) {
      skillName = argv[index + 1];
      index += 1;
    } else {
      return { projectRoot: '', skillName: '' };
    }
  }
  return { projectRoot, skillName };
}

async function main() {
  const result = await verifyInstalledSkill(parseArguments(process.argv.slice(2)));
  process.stdout.write(`${JSON.stringify(result)}\n`);
  process.exitCode = result.status === 'MATCH' ? 0 : result.status === 'DRIFT' ? 1 : 2;
}

async function isMainModule() {
  if (!process.argv[1]) {
    return false;
  }
  try {
    return (
      (await realpath(fileURLToPath(import.meta.url))) === (await realpath(process.argv[1]))
    );
  } catch {
    return false;
  }
}

if (await isMainModule()) {
  await main();
}
