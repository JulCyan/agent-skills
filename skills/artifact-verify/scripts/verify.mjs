#!/usr/bin/env node

import { createHash } from 'node:crypto';
import { constants } from 'node:fs';
import { lstat, open, readdir, realpath } from 'node:fs/promises';
import path from 'node:path';

const help = [
  'Compare two independent local copies, or check a file against a trusted SHA-256.',
  '  node verify.mjs --expected FILE_OR_DIR --actual FILE_OR_DIR [--show-paths]',
  '  node verify.mjs --sha256 HEX_DIGEST --actual FILE',
  'Directory checks cover every regular file. No links, empty trees or protected names.',
  'Exit 0 MATCH, 1 DIFFERENT, 2 BLOCKED. No network, extraction or changes to inputs.',
].join('\n');

class Blocked extends Error {}

function parse(args) {
  const options = new Map();
  for (let index = 0; index < args.length; index++) {
    const flag = args[index];
    if (options.has(flag)) throw new Blocked('duplicate-argument');
    if (flag === '--show-paths') {
      options.set(flag, true);
    } else if (['--expected', '--actual', '--sha256'].includes(flag)) {
      const value = args[++index];
      if (!value || value.startsWith('--')) throw new Blocked('missing-value');
      options.set(flag, value);
    } else {
      throw new Blocked('unknown-argument');
    }
  }
  const actual = options.get('--actual');
  const expected = options.get('--expected');
  const digest = options.get('--sha256');
  if (!actual || Boolean(expected) === Boolean(digest)) throw new Blocked('invalid-inputs');
  if (digest && !/^[a-fA-F0-9]{64}$/.test(digest)) throw new Blocked('invalid-sha256');
  return { actual, expected, digest: digest?.toLowerCase(), showPaths: options.has('--show-paths') };
}

function checkName(name) {
  if (/^(?:\.env.*|\.git|\.ssh|\.aws|\.gnupg|\.netrc|\.npmrc|id_(?:rsa|dsa|ed25519|ecdsa))$/i.test(name) ||
      /(?:^|[._-])(?:credentials?|secrets?|private[-_]?key|cookies?|tokens?)(?:[._-]|$)/i.test(name) ||
      /\.(?:key|pem|pfx|p12|jks)$/i.test(name)) {
    throw new Blocked('protected-name');
  }
}

async function inspect(input) {
  const absolute = path.resolve(input);
  if (absolute === path.parse(absolute).root) throw new Blocked('root-not-allowed');
  const base = path.basename(absolute);
  for (const name of absolute.split(path.sep)) checkName(name);
  const location = path.join(await realpath(path.dirname(absolute)), base);
  for (const name of location.split(path.sep)) checkName(name);
  const info = await lstat(location, { bigint: true });
  if (info.isSymbolicLink()) throw new Blocked('link-not-allowed');
  if (!info.isFile() && !info.isDirectory()) throw new Blocked('special-file');
  return { location, info };
}

function sameObject(a, b) {
  return a.dev === b.dev && a.ino === b.ino;
}

function assertStable(initial, current) {
  if (!sameObject(initial, current) || initial.size !== current.size ||
      initial.mtimeNs !== current.mtimeNs || initial.ctimeNs !== current.ctimeNs) {
    throw new Blocked('input-changed');
  }
}

async function sha256({ location, info }) {
  const file = await open(location, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
  try {
    assertStable(info, await file.stat({ bigint: true }));
    const hash = createHash('sha256');
    for await (const chunk of file.createReadStream({ autoClose: false })) hash.update(chunk);
    assertStable(info, await file.stat({ bigint: true }));
    return hash.digest('hex');
  } finally {
    await file.close();
  }
}

// Complete the inventory on both sides before reading any content.
async function inventory(root) {
  const files = new Map();
  const entries = [root];
  async function visit(dir, prefix) {
    const names = await readdir(dir, { encoding: 'buffer' });
    for (const bytes of names) {
      const name = bytes.toString('utf8');
      if (!Buffer.from(name).equals(bytes)) throw new Blocked('invalid-filename');
      checkName(name);
      const location = path.join(dir, name);
      const info = await lstat(location, { bigint: true });
      entries.push({ location, info });
      if (info.isSymbolicLink()) throw new Blocked('link-not-allowed');
      if (info.isDirectory()) await visit(location, prefix + name + '/');
      else if (info.isFile()) files.set(prefix + name, { location, info });
      else throw new Blocked('special-file');
    }
  }
  await visit(root.location, '');
  if (files.size === 0) throw new Blocked('empty-tree');
  return { files, entries };
}

async function recheck(entries) {
  for (const { location, info } of entries) {
    assertStable(info, await lstat(location, { bigint: true }));
  }
}

function contains(parent, child) {
  const relative = path.relative(parent, child);
  return !path.isAbsolute(relative) && relative !== '..' && !relative.startsWith('..' + path.sep);
}

async function compareTrees(expected, actual, showPaths) {
  if (contains(expected.location, actual.location) || contains(actual.location, expected.location)) {
    throw new Blocked('nested-trees');
  }
  const left = await inventory(expected);
  const right = await inventory(actual);
  const identity = ({ info }) => String(info.dev) + ':' + info.ino;
  const reviewed = new Set(left.entries.map(identity));
  if (right.entries.some((item) => reviewed.has(identity(item)))) throw new Blocked('same-input');
  const names = new Set([...left.files.keys(), ...right.files.keys()]);
  const counts = { unchanged: 0, missing: 0, extra: 0, changed: 0 };
  const differences = [];
  for (const name of [...names].sort()) {
    const before = left.files.get(name);
    const after = right.files.get(name);
    let kind;
    if (!before) kind = 'extra';
    else if (!after) kind = 'missing';
    else kind = (await sha256(before)) === (await sha256(after)) ? 'unchanged' : 'changed';
    counts[kind]++;
    if (showPaths && kind !== 'unchanged' && differences.length < 100) {
      differences.push({ path: name, kind });
    }
  }
  await recheck(left.entries);
  await recheck(right.entries);
  const total = counts.missing + counts.extra + counts.changed;
  const result = { status: total ? 'DIFFERENT' : 'MATCH', mode: 'directory', counts };
  if (showPaths) Object.assign(result, { differences, truncated: total > differences.length });
  return result;
}

async function verify({ expected, actual, digest, showPaths }) {
  const target = await inspect(actual);
  const source = expected ? await inspect(expected) : null;
  if (source && sameObject(source.info, target.info)) throw new Blocked('same-input');
  if (source?.info.isDirectory() && target.info.isDirectory()) {
    return compareTrees(source, target, showPaths);
  }
  if (target.info.isDirectory() || source?.info.isDirectory()) throw new Blocked('type-mismatch');
  const expectedSHA256 = digest ?? await sha256(source);
  const actualSHA256 = await sha256(target);
  await recheck(source ? [source, target] : [target]);
  return {
    status: expectedSHA256 === actualSHA256 ? 'MATCH' : 'DIFFERENT',
    mode: digest ? 'sha256' : 'file',
    expectedSHA256,
    actualSHA256,
  };
}

const args = process.argv.slice(2);
if (args.length === 1 && ['--help', '-h'].includes(args[0])) {
  console.log(help);
} else {
  try {
    const result = await verify(parse(args));
    process.stdout.write(JSON.stringify(result) + '\n');
    process.exitCode = result.status === 'MATCH' ? 0 : 1;
  } catch (error) {
    const reason = error instanceof Blocked ? error.message : 'input-unavailable';
    process.stdout.write(JSON.stringify({ status: 'BLOCKED', reason }) + '\n');
    process.exitCode = 2;
  }
}
