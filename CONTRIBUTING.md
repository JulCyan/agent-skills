# Contributing

This repository uses an OpenSpec change under `openspec/changes/` for behavior
or architecture updates. Product Skills belong under `skills/<skill-name>`.

Before submitting a change:

```bash
npm test
python3 <skill-creator-path>/scripts/quick_validate.py skills/<skill-name>
```

When adding a Skill, also:

- add exactly one `skills/<skill-name>/SKILL.md` product entry;
- keep its launcher, runtime contract, references, source, and fixtures inside
  that Skill directory;
- add discovery and tracked-snapshot copy-install coverage;
- run the installed copy from a caller cwd outside the provider repository;
- document optional dependencies, mutation authority, recovery, and lockfile
  ownership;
- for measurement Skills, document run count, protocol compatibility,
  dispersion, evidence handling, and the claims the tool cannot make;
- use only synthetic fixtures and run the public scanner with the maintainer's
  private prohibited-term environment configured.

Use synthetic fixtures. Do not include credentials, environment files, real
store data, customer data, personal absolute paths, operational artifacts, or
organization-specific identifiers.

When extracting a workflow, describe the user problem and observable behavior.
Build the smallest synthetic example that demonstrates it. Review staged paths,
the complete diff, commit metadata and PR text for source-project names, links,
transcripts and copied logs. Keep private material out of **every** commit.
Removing it in a later commit leaves it in history. Review binary assets
manually because the scanner checks their paths only.

Keep the feature under test when replacing a name. For example,
`product.example2_alt` exercises a numeric suffix and an underscore.
Use the same synthetic key in the CLI guide, test inputs, expected asset paths
and specifications. File stems and template suffixes deserve a separate check
even when no domain or numeric ID appears.

Before pushing, include distinctive resource names in the private
`AGENT_SKILLS_FORBIDDEN_TOKENS` environment value (comma or newline separated)
and run `npm run scan:public` after staging. Keep the list out of tracked files,
shell history and logs. A clean scan only covers the supplied terms and built-in
rules.

Performance fixtures use synthetic `example.test` targets. Real target URLs,
raw browser reports, and collected evidence bundles stay outside Git.

Code contributions intentionally submitted for inclusion are licensed under
the Apache License 2.0 as described in Section 5 of [LICENSE](LICENSE). Issues
and design discussion remain welcome. Commit messages use
`type(scope): 中文描述`.
