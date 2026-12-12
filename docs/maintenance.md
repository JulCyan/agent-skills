# Maintenance

`agent-skills` is the canonical repository for the Skills it publishes.
Changes enter through OpenSpec, tests, review, and a versioned Git reference.

An installed Skill is a consumer-owned copy. The consumer's `skills-lock.json`
records its origin, ref, path, and computed folder hash. A provider repository
does not need its own root lockfile unless it also consumes another Skill.

To check an installed copy from a clone of this repository:

```bash
node scripts/verify-installed-skill.mjs \
  --project <consumer-project> \
  --skill <skill-name>
```

| Result | Exit | What to do |
| --- | --- | --- |
| `MATCH` | 0 | The checked content agrees with the project lock. Verify the source and permissions separately. |
| `DRIFT` | 1 | Review local changes before replacing or updating the copy. |
| `NEEDS_SETUP` | 2 | Check the reported reason, lock format, Skill name and copy layout. A missing hash cannot establish drift. |

The checker reads project lock versions 1 and 2 without rewriting either.
Version 2 normalizes CRLF in files without a NUL byte. It ignores
`metadata.json`, `.git`, `__pycache__` and `__pypackages__`. Version 1 keeps
line endings and ignores `.git` and `node_modules` directories. The checker
does not try a different algorithm after a mismatch.

Fixes are made here,
validated from a fresh tracked snapshot, and then installed into consumers at
an explicit reviewed ref. Installed copies are not edited as a substitute for
provider changes.

The current verifier checks the Skills CLI universal copy at
`.agents/skills/<skill-name>`. Use a project copy install with
`--copy`. The verifier rejects linked lock files, linked installation
directories and links within the checked copy. Agent-specific projections
are managed separately by the Skills CLI.

## Keeping Skill guides usable after installation

Use relative links from the document that contains them. Include the target
in the same Skill and match the case of the installed name. For example,
the [input guide](../skills/shopify-media-sync/references/input-guide.md)
uses `../SKILL.md` to link back to its entry document.
Use simple headings such as `## First run` for fragments like `#first-run`.
Encode spaces and parentheses in filenames as `%20`, `%28` and `%29`.

Stage the intended files and run `node --test scripts/tests/sandbox-install.test.mjs`.
The test checks a fresh copy of the staged tree. It reports the source
document, line and reason for each broken local link. For `missing-target`,
check the spelling and staged files. For `missing-heading`, check the title.
Keep paths within the Skill for `outside-skill` and fix malformed percent
escapes for `invalid-link`.

The check covers single-line inline links and images in visible Markdown
files, local directories, and fragments on plain headings that start with
`#`. It skips fenced examples, inline code and external websites. Check
reference-style links, HTML and custom anchors separately.
