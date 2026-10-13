#!/usr/bin/env bash
# Source from integration tests and init-standalone.sh
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../standalone" && pwd)"
export COFISWARM_TEST_ROOT="$ROOT"
export COFISWARM_OPT_ROOT="${ROOT}/opt/cofiswarm"
export COFISWARM_RUN_ROOT="${ROOT}/run/cofiswarm"
# Services resolve config/state/log from the XDG base dirs (appending "cofiswarm"),
# so pointing these at the sandbox is what keeps a test out of the real
# ~/.config, ~/.local/share and ~/.local/state.
export XDG_CONFIG_HOME="${ROOT}/config"   # -> config/cofiswarm
export XDG_DATA_HOME="${ROOT}/share"      # -> share/cofiswarm
export XDG_STATE_HOME="${ROOT}/state"     # -> state/cofiswarm
