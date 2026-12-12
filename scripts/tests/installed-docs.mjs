import { lstat, readdir, readFile } from 'node:fs/promises';
import { posix as path } from 'node:path';

// Keep Markdown paths case-sensitive even on a case-insensitive host.
// Only directory entries supply filesystem paths. Never open a link destination.
async function indexCopy(root, dir, entries, docs) {
  for (const item of await readdir(path.join(root, dir), { withFileTypes: true })) {
    if (item.name.startsWith('.') || item.isSymbolicLink()) continue;
    const name = path.join(dir, item.name);
    if (item.isDirectory()) {
      entries.set(name, 'directory');
      await indexCopy(root, name, entries, docs);
    } else if (item.isFile()) {
      entries.set(name, 'file');
      if (/\.md$/i.test(name)) {
        const body = await readFile(path.join(root, name), 'utf8');
        docs.set(name, parseDocument(body));
      }
    }
  }
}

// Cover the repository's single-line inline links and plain ATX headings.
function parseDocument(body) {
  const links = [];
  const headings = new Set();
  let fence;
  for (const [index, line] of body.split(/\r?\n/).entries()) {
    if (fence) {
      if (fence.test(line)) fence = undefined;
      continue;
    }
    const opening = line.match(/^ {0,3}(`{3,}|~{3,})/);
    if (opening) {
      const marker = opening[1];
      fence = new RegExp('^ {0,3}' + marker[0] + '{' + marker.length + ',}\\s*$');
      continue;
    }
    const title = line.match(/^ {0,3}#{1,6}[ \t]+(.+)/);
    if (title) {
      const slug = title[1].replace(/\s+#+\s*$/, '').trim().toLowerCase()
        .replace(/[^\p{L}\p{N}\p{M}_ -]/gu, '').replaceAll(' ', '-');
      let id = slug;
      for (let i = 1; headings.has(id); i++) id = slug + '-' + i;
      headings.add(id);
    }
    const prose = line.replace(/(`+).*?\1/g, '');
    const inline = /\[[^\]]*\]\(\s*(?:<([^>]+)>|([^\s)]+))(?:\s+["'][^"']*["'])?\s*\)/g;
    for (const match of prose.matchAll(inline)) {
      links.push({ line: index + 1, href: match[1] ?? match[2] });
    }
  }
  return { headings, links };
}

function diagnose(file, href, entries, docs) {
  if (/^(?:https?:\/\/|mailto:)/i.test(href)) return;
  let relative, fragment;
  try {
    const [raw, ...hash] = href.split('#');
    relative = decodeURIComponent(raw.split('?')[0]);
    fragment = decodeURIComponent(hash.join('#'));
  } catch {
    return 'invalid-link';
  }
  if (path.isAbsolute(relative) || relative.includes('\\') || /^[a-z][\w+.-]*:/i.test(relative)) {
    return 'outside-skill';
  }
  const target = relative ? path.join(path.dirname(file), relative).replace(/\/$/, '') : file;
  if (target === '..' || target.startsWith('../')) return 'outside-skill';
  const kind = entries.get(target);
  if (!kind || (relative.endsWith('/') && kind !== 'directory')) return 'missing-target';
  if (fragment && docs.has(target) && !docs.get(target).headings.has(fragment)) {
    return 'missing-heading';
  }
}

export async function checkInstalledDocs(root) {
  if (!(await lstat(root)).isDirectory()) return [{ file: 'SKILL.md', reason: 'outside-skill' }];
  const entries = new Map([['.', 'directory']]);
  const docs = new Map();
  await indexCopy(root, '.', entries, docs);
  const issues = [];
  if (!docs.has('SKILL.md')) issues.push({ file: 'SKILL.md', reason: 'missing-target' });
  for (const file of [...docs.keys()].sort()) {
    for (const { line, href } of docs.get(file).links) {
      const reason = diagnose(file, href, entries, docs);
      if (reason) issues.push({ file, line, reason });
    }
  }
  return issues;
}
