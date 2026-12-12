# Agent Skills

`agent-skills` is a personal collection of reusable Agent Skills backed by
deterministic tools. Each installable unit lives at `skills/<skill-name>` and
contains its own instructions, references, launcher, implementation, and tests.

Status: **Public preview**

## Available Skills

- `locale-parity` — checks local translation JSON files for missing keys,
  blank text, and changes in named placeholder counts.
- `shopify-custom-data-sync` — plans, previews, executes and verifies scoped
  metafields and metaobjects, with reference dependencies, recipes and recovery.
- `shopify-media-sync` — plans, previews, executes, inspects, and safely
  recovers Shopify Files media synchronization.
- `theme-template-sync` — plans, previews, and executes scoped Shopify JSON
  template synchronization with canonical readback.
- `web-performance-lab` — collects, inspects, compares, and optionally renders
  verified offline HTML from repeatable Lighthouse measurements for public web
  pages without assuming a framework or commerce platform.

## Install

Install a Skill from the default branch once it appears in `npx skills add JulCyan/agent-skills --list`.

```bash
npx skills add JulCyan/agent-skills --skill locale-parity --copy
npx skills add JulCyan/agent-skills --skill shopify-custom-data-sync --copy
npx skills add JulCyan/agent-skills --skill shopify-media-sync --copy
npx skills add JulCyan/agent-skills --skill theme-template-sync --copy
npx skills add JulCyan/agent-skills --skill web-performance-lab --copy
```

This repository is licensed under the [Apache License 2.0](LICENSE). The
license grant, installation verification, binary release integrity, consumer
rollout, and Shopify production behavior remain separate decisions and
evidence layers.

The consumer project owns the generated `skills-lock.json`. This provider
repository intentionally does not commit a root lockfile because it publishes
Skills rather than consuming them.

## First run without a store or browser

After a project copy install, try the command for your Skill from the project
root. If your agent uses a different installation directory, adjust the path.
Locale parity needs only Node.js 22.20+. The other four checks use a POSIX
shell and their bundled source requires Go 1.25.1+.
The media launcher also needs Node.js 20.19+ and webperf needs Node.js 22.19+.

| What you want to check | Local command | Next step |
| --- | --- | --- |
| Translation keys and named variables | `node .agents/skills/locale-parity/scripts/check.mjs --help` | [Check two sample locales offline](skills/locale-parity/SKILL.md) |
| Product fields and reusable content | `.agents/skills/shopify-custom-data-sync/scripts/custom-data-sync.sh --help` | [Plan two sample changes offline](skills/shopify-custom-data-sync/SKILL.md) |
| Files and translated image text | `.agents/skills/shopify-media-sync/scripts/shopify-media-sync.sh --help` | [Preview the first two sample rows](skills/shopify-media-sync/references/input-guide.md#本地练习与正式交付) |
| A theme template, section or CSS field | `.agents/skills/theme-template-sync/scripts/theme-template-sync.sh --help` | [Identify the source and targets](skills/theme-template-sync/SKILL.md) before any remote reads |
| Repeatable web performance measurements | `.agents/skills/web-performance-lab/scripts/webperf --json profiles list` | [Choose a profile](skills/web-performance-lab/references/measurement-protocol.md) before engine setup |

If a launcher reports `NEEDS_SETUP`, check its reason and the
[local dependencies](docs/dependencies.md). A successful local check leaves
remote credentials, engine installation and publication unverified.

## Runtime

### `locale-parity`

Run the checker against one source and one or more local translations.
It uses built-in Node.js modules and leaves files untouched.

```sh
node .agents/skills/locale-parity/scripts/check.mjs --source locales/en.json --target locales/es.json --json
```

Use `--scope /library` to check one group. Exit codes distinguish a match
(0), differences (1), and an incomplete check (2). A match covers structure
and `{{name}}` counts. Review translation quality separately.

### `shopify-media-sync`

The installed Skill selects an executor in this order:

1. an explicit trusted `SHOPIFY_MEDIA_SYNC_BINARY`;
2. a fixed Release asset whose SHA-256 matches `runtime.json`;
3. the bundled Go implementation when Go is available;
4. a structured `NEEDS_SETUP` result.

The current preview has neither a binary Release nor an explicit trusted
binary, so systems without Go fail closed.
Optional Lark/Feishu inputs require `lark-cli`; local CSV, XLSX, JSON, zip, and
directory inputs do not.

### `shopify-custom-data-sync`

Try the [offline example](skills/shopify-custom-data-sync/SKILL.md) with a POSIX
shell and Go 1.25.1+ or a trusted `CUSTOM_DATA_SYNC_BINARY`. No store or token is
needed. Ask your agent to “Show me the proposed changes to the product care
instructions and shipping FAQ in the sample store. Do not write anything.”

For a real store, supply your own [store configuration and input](skills/shopify-custom-data-sync/references/input.md).
Review the plan, preview with `apply`, then explicitly authorize any writes and
verify them with `readback`. The executor uses Admin API 2026-10 and reads tokens
from the named environment variables. Metafields use `compareDigest`.
Metaobjects use a pre-write check and readback without atomic CAS.

### `theme-template-sync`

`theme-template-sync` uses an explicit trusted `THEME_TEMPLATE_SYNC_BINARY`
when configured; otherwise its POSIX launcher builds the bundled Go module with
the local toolchain. It never downloads an executor. Real remote operations
also require an authenticated Shopify CLI session; repository tests use only
fake/local adapters.

### `web-performance-lab`

The POSIX wrapper uses Node.js 22.19 or newer and builds the bundled source with
Go 1.25.1 or newer in an executor-owned temporary directory. The locked
Lighthouse runtime also requires npm and a supported local Chrome/Chromium.

`engine setup` is the only engine installation command. It requires explicit
authorization because it connects to the npm registry and writes a locked
engine to the user's cache. Formal measurement uses five sequential runs,
reports medians with dispersion, and compares only identical protocol
fingerprints. Raw evidence can contain target details and must remain outside
Git. HTML is opt-in after evidence verification; normal collection, inspection,
and comparison create no report artifact. Reports have deterministic built-in
English and Simplified Chinese presentation without changing evidence or JSON.

## Safety

- Planning and preview do not write to Shopify.
- Remote execution is exposed only through a reviewed `apply` preview followed
  by identity-matched `apply --execute`.
- Credentials are read only from explicit supported configuration and are
  never printed.
- Web performance collection is intended for public HTTP(S) targets, does not
  mutate them, and does not claim field, RUM, or CrUX behavior.
- The repository uses synthetic fixtures and scans for credentials, absolute
  personal paths, real-looking target IDs, and operator-supplied prohibited
  identifiers.

## Development

Requirements:

- Node.js 22.20 or newer (required by the pinned Skills CLI acceptance suite)
- Go 1.25.1 or newer, as declared by all four bundled modules

Run all checks:

```bash
npm test
```

OpenSpec artifacts under `openspec/` define repository changes. Product Skills
live only under `skills/`; local agent helpers are ignored and are not
installable products.

See [publication status](PUBLICATION_STATUS.md),
[installation verification](docs/verification.md), and
[maintenance rules](docs/maintenance.md).
