import { spawnSync } from 'node:child_process';
import { parseArgs } from 'node:util';

const usage = 'node git-delivery-review.mjs --repo DIR --base ID --reviewed ID --target ID';
class Incomplete extends Error {}

function inputs(args) {
  const names = ['repo', 'base', 'reviewed', 'target'];
  const options = Object.fromEntries(names.map((name) => [name, { type: 'string' }]));
  try {
    const { values, tokens } = parseArgs({ args, options, tokens: true });
    if (tokens.length === names.length && values.repo &&
        [values.base, values.reviewed, values.target].every((id) => /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/.test(id))) {
      return values;
    }
  } catch {
    // Argument diagnostics can contain private values.
  }
  throw new Incomplete('invalid-input');
}

function review({ repo, base, reviewed, target }) {
  function git(args, reason = 'git-failed', accepted = [0]) {
    const result = spawnSync('git', ['--no-lazy-fetch', '--no-replace-objects', '--no-optional-locks', ...args], {
      cwd: repo, timeout: 30_000, maxBuffer: 16 * 1024 * 1024,
      env: { PATH: process.env.PATH, GIT_ALLOW_PROTOCOL: '', GIT_TERMINAL_PROMPT: '0', LC_ALL: 'C' },
    });
    if (result.error || !accepted.includes(result.status)) throw new Incomplete(reason);
    return result;
  }

  const [inside, shallow, prefix] = git([
    'rev-parse', '--is-inside-work-tree', '--is-shallow-repository', '--show-prefix',
  ]).stdout.toString().split('\n');
  if (inside !== 'true' || prefix !== '') throw new Incomplete('need-worktree-root');
  if (shallow !== 'false') throw new Incomplete('shallow-history');
  for (const id of new Set([base, reviewed, target])) {
    const commit = git(['rev-parse', '--verify', '--end-of-options', id + '^{commit}'], 'commit-unavailable');
    if (commit.stdout.toString().trim() !== id) throw new Incomplete('commit-unavailable');
  }

  function ancestor(from, to) {
    return git(['merge-base', '--is-ancestor', from, to], 'history-unavailable', [0, 1]).status === 0;
  }
  if (!ancestor(base, reviewed) || !ancestor(base, target)) throw new Incomplete('invalid-base');

  function changed(from, to) {
    const { stdout } = git([
      'diff-tree', '-r', '-z', '--name-only', '--no-commit-id', '--no-relative', '--no-renames',
      '--no-ext-diff', '--no-textconv', '--ignore-submodules=none', from, to, '--',
    ]);
    // Latin-1 preserves each path byte, even for names that are not valid UTF-8.
    return new Set(stdout.toString('latin1').split('\0').filter(Boolean));
  }

  const scope = changed(base, reviewed);
  if (!scope.size) throw new Incomplete('empty-scope');
  const delta = changed(reviewed, target);
  let differingPaths = 0;
  for (const name of delta) if (scope.has(name)) differingPaths++;
  const extraPaths = delta.size - differingPaths;
  return {
    status: differingPaths ? 'DIFFERENCES' : extraPaths ? 'EXTRA_PATHS' : 'MATCH',
    reviewedIsAncestor: ancestor(reviewed, target),
    reviewedPaths: scope.size, matchingPaths: scope.size - differingPaths, differingPaths, extraPaths,
  };
}

const args = process.argv.slice(2);
if (args.length === 1 && ['-h', '--help'].includes(args[0])) {
  console.log(usage + '\nUse a local worktree root and three full commit IDs. No fetch or checkout.' +
    '\nCompare a reviewed change from a common base with the target snapshot.' +
    '\nExit 0 for MATCH, 1 for DIFFERENCES or EXTRA_PATHS, 2 for INCOMPLETE.');
} else {
  try {
    const result = review(inputs(args));
    console.log(JSON.stringify(result));
    process.exitCode = result.status === 'MATCH' ? 0 : 1;
  } catch (error) {
    const reason = error instanceof Incomplete ? error.message : 'check-failed';
    console.log(JSON.stringify({ status: 'INCOMPLETE', reason }));
    process.exitCode = 2;
  }
}
