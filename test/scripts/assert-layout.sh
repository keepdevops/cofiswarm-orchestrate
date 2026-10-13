#!/usr/bin/env bash
set -euo pipefail
ROLE="${1:?usage: assert-layout.sh <role>}"
ROOT="$(cd "$(dirname "$0")/../standalone" && pwd)"
# XDG-shaped. Services resolve config/state/log from XDG_CONFIG_HOME / XDG_DATA_HOME /
# XDG_STATE_HOME (each with "cofiswarm" appended), not from a system-wide FHS tree.
# opt/ and run/ stay as they are: binaries and pidfiles are placed by the deploy
# scripts, not resolved by the service itself.
for dir in \
  "${ROOT}/opt/cofiswarm/${ROLE}" \
  "${ROOT}/config/cofiswarm/${ROLE}" \
  "${ROOT}/share/cofiswarm/${ROLE}" \
  "${ROOT}/state/cofiswarm/${ROLE}" \
  "${ROOT}/run/cofiswarm"; do
  [[ -d "$dir" ]] || { echo "missing: $dir"; exit 1; }
done
echo "ok: standalone layout for ${ROLE}"
