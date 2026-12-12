#!/bin/sh
set -eu

if ! node -e '
  var parts = process.versions.node.split(".").map(Number);
  process.exit(parts[0] > 20 || (parts[0] === 20 && parts[1] >= 19) ? 0 : 1);
' >/dev/null 2>&1; then
  printf '%s\n' '{"schema_version":1,"command":"launcher","status":"NEEDS_SETUP","reason":"node-required","next_action":"Node.js 20.19 or newer is required."}'
  exit 2
fi

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
exec node "$SCRIPT_DIR/launcher.mjs" "$@"
