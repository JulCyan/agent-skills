import { closeSync, constants, fstatSync, lstatSync, openSync, readFileSync, realpathSync } from 'node:fs';
import { basename, dirname, join } from 'node:path';
import { parseArgs } from 'node:util';

const help = [
  'Usage: node check.mjs --source base.json --target other.json [--target more.json] [--scope /key] [--json]',
  'Check local JSON translation keys, text and {{name}} counts. Paths resolve from the caller.',
  'Use translation files only. Known credential and runtime paths are blocked before opening.',
  'Use a JSON Pointer to limit the check. Targets are numbered from 1 in argument order.',
  'Exit 0 MATCH, 1 DIFFERENCES, 2 BLOCKED. No files are changed.',
].join('\n');

class Blocked extends Error {
  constructor(reason, file, pointer) {
    super(reason);
    this.report = { status: 'BLOCKED', reason, file, pointer };
  }
}

function options(args) {
  let values;
  try {
    ({ values } = parseArgs({ args, options: {
      source: { type: 'string', multiple: true },
      target: { type: 'string', multiple: true },
      scope: { type: 'string', multiple: true },
      json: { type: 'boolean' },
    } }));
  } catch {
    throw new Blocked('ARGUMENTS');
  }
  const { source, target, scope } = values;
  if (source?.length !== 1 || !target?.length || scope?.length > 1) throw new Blocked('ARGUMENTS');
  if (scope && (!scope[0].startsWith('/') || /~(?![01])/.test(scope[0]))) {
    throw new Blocked('INVALID_SCOPE');
  }
  return { source: source[0], targets: target, scope: scope?.[0] ?? '' };
}

// JSON.parse validates the grammar but collapses duplicate keys. Inspect the
// original tokens too, keeping separate decoded key sets for nested objects.
function checkKeys(text, file) {
  const stack = [];
  for (const match of text.matchAll(/"(?:[^"\\]|\\.)*"\s*(:)?|[{}[\]]/g)) {
    const token = match[0];
    if (token === '{' || token === '[') {
      if (stack.length >= 128) throw new Blocked('TOO_DEEP', file);
      stack.push(new Set());
    } else if (token === '}' || token === ']') {
      stack.pop();
    } else if (match[1]) {
      const key = JSON.parse(token.slice(0, -1));
      const keys = stack.at(-1);
      if (keys.has(key)) throw new Blocked('DUPLICATE_KEY', file);
      keys.add(key);
    }
  }
}

function isObject(value) {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

function restricted(filename) {
  return filename.normalize('NFKC').toLowerCase().split(/[/\\]/u).some(name =>
    name.startsWith('.env') ||
    ['.ssh', '.aws', '.auth', 'auth.json', '.auth.json', '.runtime', '.agent-runtime', '.superpowers'].includes(name) ||
    /^\.?(?:cookies?|(?:(?:access|refresh|id|auth)[-_]?)?tokens?)(?:\.json)?$/.test(name) ||
    /(?:^|[._ -])(?:credentials?|secrets?|private[-_ ]?key)(?:[._ -]|$)/.test(name)
  );
}

function load(filename, file, seen) {
  if (!filename.endsWith('.json')) throw new Blocked('JSON_FILE_REQUIRED', file);
  if (restricted(filename)) throw new Blocked('RESTRICTED_PATH', file);
  let bytes;
  let fd;
  try {
    // Resolve only the parent. The final component must still pass the no-link checks.
    const input = join(realpathSync.native(dirname(filename)), basename(filename));
    if (restricted(input)) throw new Blocked('RESTRICTED_PATH', file);
    if (!lstatSync(input).isFile()) throw new Blocked('NOT_FILE', file);
    fd = openSync(input, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
    const stats = fstatSync(fd, { bigint: true });
    if (!stats.isFile()) throw new Blocked('NOT_FILE', file);
    if (stats.size > 4n * 1024n * 1024n) throw new Blocked('TOO_LARGE', file);
    const id = String(stats.dev) + ':' + stats.ino;
    if (seen.has(id)) throw new Blocked('DUPLICATE_FILE', file);
    seen.add(id);
    bytes = readFileSync(fd);
  } catch (error) {
    if (error instanceof Blocked) throw error;
    throw new Blocked('UNREADABLE', file);
  } finally {
    if (fd !== undefined) closeSync(fd);
  }
  let text;
  try {
    text = new TextDecoder('utf-8', { fatal: true }).decode(bytes);
  } catch {
    throw new Blocked('INVALID_UTF8', file);
  }
  text = text.replace(/^\s*\/\*[\s\S]*?\*\//, '');
  let root;
  try {
    root = JSON.parse(text);
  } catch {
    throw new Blocked('INVALID_JSON', file);
  }
  if (!isObject(root)) throw new Blocked('ROOT_OBJECT', file);
  checkKeys(text, file);
  return root;
}

function select(root, scope) {
  let current = root;
  for (const part of scope.split('/').slice(1)) {
    const key = part.replaceAll('~1', '/').replaceAll('~0', '~');
    if (!isObject(current) || !Object.hasOwn(current, key)) return undefined;
    current = current[key];
  }
  return current;
}

function child(pointer, key) {
  return pointer + '/' + key.replaceAll('~', '~0').replaceAll('/', '~1');
}

function placeholders(text, report) {
  const trimmed = text.trim();
  if (!trimmed) return report('EMPTY');
  // "Todo" and "todo" are ordinary words in Spanish.
  if (trimmed === 'TODO' || trimmed === '待翻译' || /^translation missing(?:\s*:|$)/iu.test(trimmed)) {
    return report('MARKER');
  }
  const counts = new Map();
  const rest = text.replace(/\{\{\s*([a-zA-Z_][\w.-]*)\s*\}\}/g, (_, name) => {
    counts.set(name, (counts.get(name) ?? 0) + 1);
    return '';
  });
  if (/[{}]/.test(rest)) return report('TEMPLATE');
  return counts;
}

function difference(left, right) {
  const names = [];
  for (const [name, count] of left) {
    const delta = count - (right.get(name) ?? 0);
    for (let i = 0; i < delta; i++) names.push(name);
  }
  return names.sort();
}

function check({ source, targets, scope }) {
  const seen = new Set();
  const base = select(load(source, 'source', seen), scope);
  if (base === undefined) throw new Blocked('SCOPE_MISSING', 'source', scope);
  const expected = new Map();
  const issues = [];
  let issueCount = 0;
  function issue(file, pointer, code, details) {
    issueCount++;
    if (issues.length < 100) issues.push({ file, pointer, code, ...details });
  }

  function prepare(value, pointer) {
    if (typeof value === 'string') {
      expected.set(pointer, placeholders(value, code => issue('source', pointer, code)));
      return;
    }
    if (!isObject(value) || !Object.keys(value).length) {
      throw new Blocked('SOURCE_SHAPE', 'source', pointer);
    }
    for (const key of Object.keys(value).sort()) prepare(value[key], child(pointer, key));
  }

  function compare(original, value, pointer, file) {
    if (original === undefined) return issue(file, pointer, 'EXTRA');
    if (value === undefined) return issue(file, pointer, 'MISSING');
    if (typeof original === 'string') {
      if (typeof value !== 'string') return issue(file, pointer, 'TYPE');
      const actual = placeholders(value, code => issue(file, pointer, code));
      const wanted = expected.get(pointer);
      if (!actual || !wanted) return;
      const missing = difference(wanted, actual);
      const extra = difference(actual, wanted);
      if (missing.length || extra.length) issue(file, pointer, 'PLACEHOLDERS', { missing, extra });
      return;
    }
    if (!isObject(value)) return issue(file, pointer, 'TYPE');
    const keys = new Set([...Object.keys(original), ...Object.keys(value)]);
    for (const key of [...keys].sort()) {
      compare(Object.hasOwn(original, key) ? original[key] : undefined,
        Object.hasOwn(value, key) ? value[key] : undefined, child(pointer, key), file);
    }
  }

  prepare(base, scope);
  for (const [index, filename] of targets.entries()) {
    const file = 'target[' + (index + 1) + ']';
    compare(base, select(load(filename, file, seen), scope), scope, file);
  }
  return {
    status: issueCount ? 'DIFFERENCES' : 'MATCH', scope,
    sourceKeys: expected.size, targets: targets.length, issueCount, issues,
  };
}

function print(report, json) {
  if (json) return console.log(JSON.stringify(report));
  if (report.status === 'BLOCKED') {
    console.log(['BLOCKED', report.reason, report.file, JSON.stringify(report.pointer)].filter(Boolean).join(' '));
    if (!report.file) console.log(help);
    return;
  }
  const { status, scope, sourceKeys, targets, issueCount, issues } = report;
  console.log(status, 'scope=' + JSON.stringify(scope), 'keys=' + sourceKeys, 'targets=' + targets, 'issues=' + issueCount);
  for (const { file, pointer, code, ...details } of issues) {
    const suffix = code === 'PLACEHOLDERS' ? ' ' + JSON.stringify(details) : '';
    console.log(file, JSON.stringify(pointer), code + suffix);
  }
  if (issueCount > issues.length) console.log('Showing first', issues.length, 'issues.');
}

const args = process.argv.slice(2);
if (args.length === 1 && args[0] === '--help') {
  console.log(help);
} else {
  try {
    const report = check(options(args));
    print(report, args.includes('--json'));
    process.exitCode = report.issueCount ? 1 : 0;
  } catch (error) {
    const failure = error instanceof Blocked ? error : new Blocked('INTERNAL_ERROR');
    print(failure.report, args.includes('--json'));
    process.exitCode = 2;
  }
}
