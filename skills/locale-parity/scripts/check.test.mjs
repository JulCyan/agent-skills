import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { linkSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const script = fileURLToPath(new URL('check.mjs', import.meta.url));

function setup(t, source = { title: 'A book' }, target = { title: 'Un libro' }) {
  const cwd = mkdtempSync(path.join(tmpdir(), 'locale check '));
  t.after(() => rmSync(cwd, { recursive: true, force: true }));
  function write(file, data) {
    const raw = typeof data === 'string' || Buffer.isBuffer(data);
    writeFileSync(path.join(cwd, file), raw ? data : JSON.stringify(data));
  }
  write('base text.json', source);
  write('one.json', target);

  function run(code, ...args) {
    const result = spawnSync(process.execPath, [script, ...args], { cwd, encoding: 'utf8' });
    assert.equal(result.status, code, result.stderr || result.stdout);
    assert.equal(result.stderr, '');
    return result.stdout;
  }
  const base = ['--source', 'base text.json', '--target', 'one.json'];
  function check(code, ...args) {
    const data = JSON.parse(run(code, '--json', ...base, ...args));
    assert.equal(data.status, ['MATCH', 'DIFFERENCES', 'BLOCKED'][code]);
    return data;
  }
  return { cwd, write, run, base, check };
}

test('help, local paths, generated header, reordered variables and read-only operation', (t) => {
  const { cwd, check, run, base } = setup(t,
    '\uFEFF /* Generated\n file */\n{"greet":"{{ first }} {{ last }}","code":"OK"}',
    { code: 'OK', greet: '{{last}}, {{first}}' },
  );
  const snapshot = () => readdirSync(cwd).sort().map(name => [name, readFileSync(path.join(cwd, name))]);
  const before = snapshot();
  assert.match(run(0, '--help'), /--source.*--target/);
  assert.match(run(0, ...base), /MATCH.*2/);
  assert.deepEqual(check(0), {
    status: 'MATCH', scope: '', sourceKeys: 2, targets: 1, issueCount: 0, issues: [],
  });
  assert.deepEqual(snapshot(), before);
});

test('compare each target and count repeated, renamed and unexpected variables', (t) => {
  const { write, check } = setup(t,
    { a: '{{x}} {{ x }} {{ y }}', b: '{{a}}', c: 'Text' },
    { a: '{{y}} {{x}} {{x}}', b: '{{ a }}', c: 'Texto' },
  );
  write('two.json', { c: '{{z}}', a: '{{x}} {{y}}', b: '{{A}}' });
  const report = check(1, '--target', 'two.json');
  assert.equal(report.targets, 2);
  assert.equal(report.issueCount, 3);
  assert.deepEqual(report.issues.map(i => [i.file, i.pointer, i.code]), [
    ['target[2]', '/a', 'PLACEHOLDERS'],
    ['target[2]', '/b', 'PLACEHOLDERS'],
    ['target[2]', '/c', 'PLACEHOLDERS'],
  ]);
  assert.deepEqual(report.issues[0].missing, ['x']);
  assert.deepEqual(report.issues[1].extra, ['A']);
});

test('preserve literal keys and distinguish missing subtrees, extra keys and wrong types', (t) => {
  const { check, run, base } = setup(t,
    '{"a.b":"fine","a":{"b":"hidden"},"x/y~z":"hidden","__proto__":"ok","branch":{"child":"value"}}',
    '{"a.b":"fine","a":{},"x/y~z":[],"extra":"hidden","branch":1}',
  );
  const report = check(1);
  assert.deepEqual(report.issues.map(i => [i.pointer, i.code]), [
    ['/__proto__', 'MISSING'], ['/a/b', 'MISSING'], ['/branch', 'TYPE'],
    ['/extra', 'EXTRA'], ['/x~1y~0z', 'TYPE'],
  ]);
  assert.doesNotMatch(JSON.stringify(report) + run(1, ...base), /hidden|base text|one\.json/);
});

test('scope is exact, escaped, and cannot match inherited or nonexistent keys', (t) => {
  const { check, write } = setup(t,
    { 'a/b': { '~': 'Read' }, 'a/bb': 'More', unused: 1 },
    { 'a/b': { '~': 'Leer' } },
  );
  const scope = '/a~1b/~0';
  assert.equal(check(0, '--scope', scope).scope, scope);
  for (const bad of ['a', '/a~3b', '/constructor', '/absent', '']) {
    check(2, '--scope', bad);
  }
  write('one.json', { 'a/b': {} });
  assert.equal(check(1, '--scope', scope).issues[0].code, 'MISSING');
});

test('check source once, catch empty text, unfinished markers and invalid templates', (t) => {
  const { write, check } = setup(t,
    { a: '  ', b: 'Read', c: 'Title', d: 'Author', e: 'Code', f: 'Name', g: 'Code' },
    { a: 'A', b: '\t', c: 'TODO', d: 'Translation missing: author', e: '待翻译', f: '{{ a', g: '{qty}' },
  );
  write('two.json', { a: 'A', b: 'B', c: 'C', d: 'D', e: 'E', f: 'F', g: 'G' });
  const report = check(1, '--target', 'two.json');
  assert.deepEqual(report.issues.map(i => i.code), [
    'EMPTY', 'EMPTY', 'MARKER', 'MARKER', 'MARKER', 'TEMPLATE', 'TEMPLATE',
  ]);
  assert.equal(report.issues[0].file, 'source');
});

test('block ambiguous, invalid or unreadable inputs without printing raw content or paths', (t) => {
  const { cwd, write, check, run, base } = setup(t);
  for (const [raw, reason] of [
    ['{"x":"hidden","\\u0078":"other"}', 'DUPLICATE_KEY'],
    ['{"a":{"x":"a","x":"x"}}', 'DUPLICATE_KEY'],
    ['/* header */ /* extra */ {}', 'INVALID_JSON'],
    ['{"x":"hidden",}', 'INVALID_JSON'], ['[]', 'ROOT_OBJECT'],
    [Buffer.from([123, 34, 255, 34, 58, 49, 125]), 'INVALID_UTF8'],
  ]) {
    write('invalid.json', raw);
    const result = check(2, '--target', 'invalid.json');
    assert.equal(result.reason, reason);
    assert.equal(result.file, 'target[2]');
    assert.doesNotMatch(JSON.stringify(result), /invalid\.json|hidden/);
  }
  linkSync(path.join(cwd, 'base text.json'), path.join(cwd, 'alias.json'));
  symlinkSync('one.json', path.join(cwd, 'link.json'));
  for (const alias of ['base text.json', 'alias.json', 'one.json', 'link.json', 'absent.json']) {
    check(2, '--target', alias);
  }
  for (const args of [[], ['--source', 'base text.json'], [...base, '--source', 'other.json'],
    [...base, '--scope', '/x', '--scope', '/y'], [...base, '--execute'], [...base, '--help']]) {
    assert.equal(JSON.parse(run(2, '--json', ...args)).status, 'BLOCKED');
  }
});

test('reject restricted names before looking up a source or another target', (t) => {
  const { run, check } = setup(t, { title: 'Book' }, { other: 'Libro' });
  // No such files exist. Checking file metadata first would return UNREADABLE.
  for (const name of ['credentials.json', '.env.local.json', 'ＣoOkIeS.json', 'access_token.json',
    'app.private-key.json', 'auth.json', '.auth/user.json', '.ssh/en.json', 'SECRETS/en.json',
    '.runtime/locales/es.json']) {
    const result = JSON.parse(run(2, '--json', '--source', name, '--target', 'one.json'));
    assert.deepEqual(result, { status: 'BLOCKED', reason: 'RESTRICTED_PATH', file: 'source' });
  }
  assert.deepEqual(check(2, '--target', 'token.json'), {
    status: 'BLOCKED', reason: 'RESTRICTED_PATH', file: 'target[2]',
  });
});

test('check both sides of directory links and keep ordinary translation paths usable', (t) => {
  const { cwd, run, write } = setup(t);
  for (const dir of ['.runtime', 'secretary']) {
    mkdirSync(path.join(cwd, dir));
    write(dir + '/es.json', { title: 'Libro' });
  }
  symlinkSync('.runtime', path.join(cwd, 'locales'), 'dir');
  symlinkSync('secretary', path.join(cwd, 'secrets'), 'dir');
  symlinkSync('secretary', path.join(cwd, 'translations'), 'dir');
  const args = ['--source', 'base text.json', '--target'];
  for (const name of ['locales/es.json', 'locales/absent.json', 'secrets/es.json']) {
    assert.equal(run(2, ...args, name), 'BLOCKED RESTRICTED_PATH target[1]\n');
  }
  assert.match(run(0, ...args, 'translations/es.json'), /^MATCH /);
  mkdirSync(path.join(cwd, 'auth'));
  write('auth/es.json', { title: 'Acceder' });
  assert.match(run(0, ...args, 'auth/es.json'), /^MATCH /);
});

test('reject empty or unsupported source structures and bound the report size', (t) => {
  const { write, check } = setup(t);
  for (const invalid of [{}, { a: [] }, { a: null }, { b: {} }, { b: 1 }]) {
    write('base text.json', invalid);
    check(2);
  }
  write('base text.json', Object.fromEntries(Array.from({ length: 106 }, (_, i) => [String(i), 'x'])));
  write('one.json', {});
  const report = check(1);
  assert.equal(report.issueCount, 106);
  assert.equal(report.issues.length, 100);
});

test('ordinary Spanish words and escaped punctuation do not signal unfinished work or duplicate keys', (t) => {
  const { check } = setup(t,
    { label: 'All', footer: { label: 'all' }, 'key"[]': 'A "note": ok' },
    { label: 'Todo', footer: { label: 'todo' }, 'key"[]': 'Una "nota": sí' },
  );
  check(0);
});

test('report input limits and distinguish an unsupported base from a missing target', (t) => {
  const { check, write } = setup(t);
  write('one.json', Buffer.alloc(4 * 1024 * 1024 + 1));
  assert.equal(check(2).reason, 'TOO_LARGE');
  write('one.json', '{"a":'.repeat(129) + '"x"' + '}'.repeat(129));
  assert.equal(check(2).reason, 'TOO_DEEP');
  write('one.json', {});
  assert.equal(check(2, '--scope', '/absent').reason, 'SCOPE_MISSING');
  assert.equal(check(2, '--target', 'missing.json').reason, 'UNREADABLE');
  assert.equal(check(2, '--target', 'notes.txt').reason, 'JSON_FILE_REQUIRED');
});
