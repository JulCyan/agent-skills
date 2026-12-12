# Dependencies

## Required for repository validation

- Node.js 22.20 or newer for full repository validation
- Go 1.25.1 or newer, as declared by the bundled Go modules
- `npx skills@1.5.21` for reproducible discovery and copy-install checks
- `@fission-ai/openspec@1.7.0` for strict OpenSpec validation

All bundled Go modules currently use only the Go standard library.

The `shopify-media-sync` portable launcher supports Node.js 20.19 or newer.
The installed `theme-template-sync` and `shopify-custom-data-sync` launchers
use POSIX `sh` and either an explicit trusted binary or the local Go toolchain.
The `web-performance-lab` wrapper and its locked Lighthouse engine require
Node.js 22.19 or newer. The higher repository requirement comes from the
pinned Skills CLI used by the acceptance suite.

## Troubleshooting a local launch

- If Node is missing or too old, use the minimum version for that launcher.
- For `trusted-binary-not-executable`, check the selected file and execute
  permission. Use an absolute path for a binary shared across projects.
  Relative paths resolve from the caller directory. A bare name selects a
  local file and never searches PATH.
- For `bundled-go-build-failed` or `go_build_failed`, check `go version` and
  local temporary/cache directory access. Bundled builds target the host and
  use the local toolchain with workspace mode disabled.
- Retry a local check after setup. For an interrupted remote operation, use
  the Skill's recovery instructions and the original plan.

## Product runtime dependencies

`locale-parity` runs directly with Node.js 22.20 or newer using only built-in
modules. No Go toolchain, package installation or account is needed to check
local translations.

`lark-cli` is required only for Lark/Feishu Sheet and Drive inputs. Local CSV,
XLSX, JSON, zip, and directory inputs remain available without it.

`shopify-custom-data-sync` can plan from the bundled snapshot offline. Remote
requests require the token environment variable named in each store's
configuration. See the [input contract](../skills/shopify-custom-data-sync/references/input.md).

An authenticated Shopify CLI is required only for real `theme-template-sync`
remote reads or writes. Validation and tests do not require Shopify access.

`web-performance-lab` builds its bundled Go source for each invocation and
therefore requires Go 1.25.1 or newer. Measurement requires a supported local
Chrome/Chromium. Its locked engine requires npm; `engine setup` explicitly
connects to the npm registry and writes to the user's cache, so it must be
authorized before use.

Formal web performance acceptance uses five sequential attempts, compares only
matching protocol fingerprints, and stores evidence outside Git.

## Binary distribution

`skills/shopify-media-sync/runtime.json` is the integrity contract for a future
Release. Until it declares a published fixed version and platform SHA-256
values, the launcher never downloads an asset.
