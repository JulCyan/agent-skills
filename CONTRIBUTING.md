# Contributing

This repository uses an OpenSpec change under `openspec/changes/` for behavior
or architecture updates. Product Skills belong under `skills/<skill-name>`.

For external writes, review how an interrupted operation can be reconciled
without repeating a successful delivery. The [recovery guide (中文)](docs/delivery-recovery.md)
includes a decision table and examples with fake adapters.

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

Performance fixtures use synthetic `example.test` targets. Real target URLs,
raw browser reports, and collected evidence bundles stay outside Git.

Code contributions intentionally submitted for inclusion are licensed under
the Apache License 2.0 as described in Section 5 of [LICENSE](LICENSE). Issues
and design discussion remain welcome. Commit messages use
`type(scope): 中文描述`.
